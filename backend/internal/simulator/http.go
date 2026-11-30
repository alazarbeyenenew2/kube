package simulator

import (
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// HTTP traffic is computed, never sent: curl and wget (inside a Pod or from
// the learner's "laptop") resolve names with cluster DNS or the lab's public
// DNS, pass through Services, Ingress and NetworkPolicies, and get an answer
// from the simulated application in the target Pod.

type httpRequest struct {
	Method  string
	Host    string // Host header (without port)
	Path    string
	Query   string
	Headers map[string]string
	From    *Pod // nil when the client is outside the cluster
	TLS     bool
}

type httpResponse struct {
	Status  int
	Body    string
	Headers map[string]string
}

var statusText = map[int]string{200: "OK", 301: "Moved Permanently", 308: "Permanent Redirect", 403: "Forbidden", 404: "Not Found", 500: "Internal Server Error", 502: "Bad Gateway", 503: "Service Unavailable", 504: "Gateway Timeout"}

type curlOpts struct {
	prog     string
	url      string
	headers  map[string]string
	include  bool
	head     bool
	verbose  bool
	fail     bool
	insecure bool
	quiet    bool
	method   string
}

func parseCurl(prog string, args []string) (curlOpts, error) {
	o := curlOpts{prog: prog, headers: map[string]string{}, method: "GET"}
	addHeader := func(h string) error {
		k, v, ok := strings.Cut(h, ":")
		if !ok {
			return errf("%s: invalid header %q (expected \"Name: value\")", prog, h)
		}
		o.headers[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		return nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", errf("%s: option %s: requires parameter", prog, a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "-H" || a == "--header":
			v, err := next()
			if err != nil {
				return o, err
			}
			if err := addHeader(v); err != nil {
				return o, err
			}
		case strings.HasPrefix(a, "--header="):
			if err := addHeader(strings.TrimPrefix(a, "--header=")); err != nil {
				return o, err
			}
		case a == "-X" || a == "--request":
			v, err := next()
			if err != nil {
				return o, err
			}
			o.method = strings.ToUpper(v)
		case a == "-o" || a == "-O" || a == "-m" || a == "--max-time" || a == "-T" || a == "--connect-timeout" || a == "-w":
			v, err := next()
			if err != nil {
				return o, err
			}
			if (a == "-O" || a == "-o") && v != "-" && v != "/dev/null" {
				return o, errf("%s: writing to files is not supported in the simulator; use -O- (wget) or omit -o (curl)", prog)
			}
		case a == "-k" || a == "--insecure" || a == "--no-check-certificate":
			o.insecure = true
		case a == "-i" || a == "--include" || a == "-S" || a == "--server-response":
			o.include = true
		case a == "-I" || a == "--head" || a == "--spider":
			o.head = true
			o.method = "HEAD"
		case a == "-v" || a == "--verbose":
			o.verbose = true
		case a == "-f" || a == "--fail":
			o.fail = true
		case strings.HasPrefix(a, "-") && strings.Trim(a, "-sSLqOfikv") == "" && len(a) > 1:
			// Combined short flags such as -sS, -qO-, -sSL, -fsSL, -kv.
			if strings.Contains(a, "q") || strings.Contains(a, "s") {
				o.quiet = true
			}
			o.fail = o.fail || strings.Contains(a, "f")
			o.insecure = o.insecure || strings.Contains(a, "k")
			o.include = o.include || strings.Contains(a, "i")
			o.verbose = o.verbose || strings.Contains(a, "v")
		case a == "-qO-" || a == "-O-":
			o.quiet = true
		case strings.HasPrefix(a, "-"):
			// Other flags (timeouts, retries) don't change the simulated result.
		default:
			o.url = a
		}
	}
	if o.url == "" {
		return o, errf("%s: no URL specified", prog)
	}
	return o, nil
}

// execHTTP runs curl or wget inside a Pod.
func (c *Cluster) execHTTP(from *Pod, prog string, args []string) (string, error) {
	o, err := parseCurl(prog, args)
	if err != nil {
		return "", err
	}
	return c.httpCall(from, o)
}

// cmdCurl is curl run on the learner's own machine, outside the cluster.
func (c *Cluster) cmdCurl(tokens []string) (string, error) {
	o, err := parseCurl(tokens[0], tokens[1:])
	if err != nil {
		return "", err
	}
	return c.httpCall(nil, o)
}

func (c *Cluster) httpCall(from *Pod, o curlOpts) (string, error) {
	raw := o.url
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", c.curlFail(o, 3, "URL using bad/illegal format or missing URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", c.curlFail(o, 1, fmt.Sprintf("Protocol %q not supported", u.Scheme))
	}
	host := u.Hostname()
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if u.Port() != "" {
		port, _ = strconv.Atoi(u.Port())
	}
	req := httpRequest{Method: o.method, Host: host, Path: orDefault(u.Path, "/"), Query: u.RawQuery, Headers: o.headers, From: from, TLS: u.Scheme == "https"}
	if h, ok := o.headers["host"]; ok {
		req.Host, _, _ = strings.Cut(h, ":")
	}

	target, connectIP, why := c.route(from, host, port)
	if why != "" {
		code := 7
		if strings.HasPrefix(why, "Could not resolve") {
			code = 6
		} else if strings.Contains(why, "Timeout") || strings.Contains(why, "timed out") {
			code = 28
		}
		return "", c.curlFail(o, code, why)
	}
	verbose := []string{}
	if o.verbose {
		verbose = append(verbose, fmt.Sprintf("*   Trying %s:%d...", connectIP, port), fmt.Sprintf("* Connected to %s (%s) port %d", host, connectIP, port))
	}
	if req.TLS {
		cert, ok := c.tlsCertificate(target.pod, req.Host)
		if !ok {
			return "", c.curlFail(o, 35, fmt.Sprintf("OpenSSL/3.0: error:0A00010B:SSL routines::wrong version number (nothing on %s:%d speaks TLS)", connectIP, port))
		}
		if o.verbose {
			verbose = append(verbose, "* SSL connection using TLSv1.3 / TLS_AES_256_GCM_SHA384", "* Server certificate:", "*  subject: CN="+cert.CN,
				"*  subjectAltName: "+strings.Join(cert.Hosts, ", "), "*  issuer: "+cert.Issuer)
		}
		if !o.insecure {
			if !cert.Trusted {
				return strings.Join(verbose, "\n"), c.curlFail(o, 60, "SSL certificate problem: self-signed certificate ("+cert.CN+")\nMore details here: https://curl.se/docs/sslcerts.html")
			}
			if !certMatches(cert.Hosts, req.Host) {
				return strings.Join(verbose, "\n"), c.curlFail(o, 60, fmt.Sprintf("SSL: no alternative certificate subject name matches target host name '%s'", req.Host))
			}
		}
	}
	resp, why := c.deliver(target, req)
	if why != "" {
		return strings.Join(verbose, "\n"), c.curlFail(o, 7, why)
	}
	return c.formatResponse(o, req, resp, verbose)
}

// endpointTarget is the Pod and port a connection finally reaches.
type endpointTarget struct {
	pod  *Pod
	port int
}

// route resolves a host and port as the client sees them to the Pod that
// accepts the connection (after Service load balancing).
func (c *Cluster) route(from *Pod, host string, port int) (endpointTarget, string, string) {
	pick := func(s *Service, svcPort int) (endpointTarget, string, string) {
		var sp *ServicePort
		for i := range s.Spec.Ports {
			p := &s.Spec.Ports[i]
			if p.Port == svcPort || (from == nil && p.NodePort == svcPort && p.NodePort != 0) {
				sp = p
			}
		}
		ip := orDefault(s.Spec.ClusterIP, host)
		if s.Spec.ClusterIP == "None" {
			sp = &ServicePort{Port: svcPort, TargetPort: svcPort}
		}
		if sp == nil {
			return endpointTarget{}, ip, fmt.Sprintf("Failed to connect to %s port %d after 10001 ms: Timeout was reached (Service %q does not expose port %d)", host, svcPort, s.Metadata.Name, svcPort)
		}
		eps := c.Endpoints(s)
		if len(eps) == 0 {
			return endpointTarget{}, ip, fmt.Sprintf("Failed to connect to %s port %d after 2 ms: Couldn't connect to server (Service %q has no ready endpoints)", host, svcPort, s.Metadata.Name)
		}
		// Deterministic round-robin across ready endpoints.
		ep := eps[int(c.Tick)%len(eps)]
		t := c.Pod(s.Metadata.Namespace, ep.PodName)
		if s.Spec.ClusterIP == "None" {
			ip = t.Status.PodIP
		}
		return endpointTarget{t, orInt(sp.TargetPort, sp.Port)}, ip, ""
	}
	if from == nil {
		// Outside the cluster: public DNS, node IPs and load balancer IPs only.
		ip := host
		if !isIPv4(host) {
			ip = c.publicDNS(host)
			if ip == "" {
				hint := ""
				if strings.HasSuffix(host, ".svc.cluster.local") || !strings.Contains(host, ".") {
					hint = " (cluster DNS names only resolve inside the cluster: use kubectl exec, or expose the app with a NodePort, LoadBalancer or Ingress)"
				}
				return endpointTarget{}, "", "Could not resolve host: " + host + hint
			}
		}
		for _, s := range c.ServicesIn("") {
			if s.Spec.Type == "LoadBalancer" && s.ExternalIP == ip {
				return pick(s, port)
			}
		}
		for _, n := range c.Nodes {
			if n.InternalIP != ip {
				continue
			}
			for _, s := range c.ServicesIn("") {
				for _, sp := range s.Spec.Ports {
					if sp.NodePort == port && sp.NodePort != 0 {
						return pick(s, port)
					}
				}
			}
			return endpointTarget{}, ip, fmt.Sprintf("Failed to connect to %s port %d after 3 ms: Couldn't connect to server (no NodePort %d on the node)", host, port, port)
		}
		for _, s := range c.ServicesIn("") {
			if s.Spec.ClusterIP == ip {
				return endpointTarget{}, ip, fmt.Sprintf("Failed to connect to %s port %d after 10002 ms: Timeout was reached (%s is a ClusterIP: it is only reachable from inside the cluster)", host, port, ip)
			}
		}
		return endpointTarget{}, ip, fmt.Sprintf("Failed to connect to %s port %d after 10002 ms: Timeout was reached", host, port)
	}
	if host == "localhost" || host == "127.0.0.1" {
		return endpointTarget{from, port}, "127.0.0.1", ""
	}
	if isIPv4(host) {
		for _, s := range c.ServicesIn("") {
			if s.Spec.ClusterIP == host || (s.Spec.Type == "LoadBalancer" && s.ExternalIP == host) {
				return pick(s, port)
			}
		}
		for _, p := range c.PodsIn("") {
			if p.Status.PodIP == host {
				return endpointTarget{p, port}, host, ""
			}
		}
		return endpointTarget{}, host, fmt.Sprintf("Failed to connect to %s port %d after 10002 ms: Timeout was reached", host, port)
	}
	if !c.dnsAllowed(from) {
		return endpointTarget{}, "", "Could not resolve host: " + host + " (DNS lookups to kube-dns timed out)"
	}
	svc, pod := c.resolve(from.Metadata.Namespace, host)
	if svc == nil && pod == nil {
		return endpointTarget{}, "", "Could not resolve host: " + host
	}
	if pod != nil {
		return endpointTarget{pod, port}, pod.Status.PodIP, ""
	}
	return pick(svc, port)
}

func isIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return false
		}
	}
	return true
}

// deliver hands a request to a Pod, applying NetworkPolicies first.
func (c *Cluster) deliver(t endpointTarget, req httpRequest) (httpResponse, string) {
	p := t.pod
	if req.From != nil && req.From != p {
		if why := c.networkDenied(req.From, p, t.port); why != "" {
			return httpResponse{}, why
		}
	} else if req.From == nil {
		if why := c.externalDenied(p, t.port); why != "" {
			return httpResponse{}, why
		}
	}
	idx, ok := c.containerListening(p, t.port)
	if !ok {
		return httpResponse{}, fmt.Sprintf("Failed to connect to %s port %d: Connection refused (nothing in pod %s listens on port %d yet)", p.Status.PodIP, t.port, p.Metadata.Name, t.port)
	}
	return c.serve(p, idx, req), ""
}

// serve is the application's answer to an HTTP request.
func (c *Cluster) serve(p *Pod, idx int, req httpRequest) httpResponse {
	ctr := &p.Spec.Containers[idx]
	info, _ := LookupImage(ctr.Image)
	html := map[string]string{"content-type": "text/html"}
	jsonH := map[string]string{"content-type": "application/json"}
	for _, rp := range info.ReadyPaths {
		if rp == req.Path {
			if ok, why := c.dependenciesReady(p, ctr, info); !ok {
				return httpResponse{503, fmt.Sprintf("{\"status\":\"not ready\",\"reason\":%q}", why), jsonH}
			}
			return httpResponse{200, "{\"status\":\"ready\"}", jsonH}
		}
	}
	if info.Serve != nil {
		code, body := info.Serve(c, p, ctr, req)
		h := jsonH
		if strings.HasPrefix(body, "<") {
			h = html
		}
		return httpResponse{code, body, h}
	}
	docroot := map[string]string{"nginx": "/usr/share/nginx/html", "httpd": "/usr/local/apache2/htdocs"}[info.Repo]
	if docroot != "" {
		file := req.Path
		if strings.HasSuffix(file, "/") {
			file += "index.html"
		}
		if body, ok := c.visibleFiles(p, idx)[path.Join(docroot, file)]; ok {
			return httpResponse{200, strings.TrimRight(body, "\n"), html}
		}
	}
	switch info.Repo {
	case "nginx":
		if req.Path != "/" && req.Path != "/index.html" {
			return httpResponse{404, "<html>\n<head><title>404 Not Found</title></head>\n<body><center><h1>404 Not Found</h1></center></body>\n</html>", html}
		}
		return httpResponse{200, fmt.Sprintf("<!DOCTYPE html>\n<html>\n<head><title>Welcome to nginx!</title></head>\n<body>\n<h1>Welcome to nginx!</h1>\n<p>If you see this page, the nginx web server is successfully installed and working.</p>\n</body>\n</html>\n<!-- served by pod %s (%s) -->", p.Metadata.Name, p.Status.PodIP), html}
	case "httpd":
		if req.Path != "/" && req.Path != "/index.html" {
			return httpResponse{404, "<!DOCTYPE HTML PUBLIC \"-//IETF//DTD HTML 2.0//EN\">\n<html><head><title>404 Not Found</title></head><body><h1>Not Found</h1></body></html>", html}
		}
		return httpResponse{200, fmt.Sprintf("<html><body><h1>It works!</h1></body></html>\n<!-- served by pod %s -->", p.Metadata.Name), html}
	case "kubelab/hello-api":
		env, _ := c.containerEnv(p, ctr)
		return httpResponse{200, fmt.Sprintf("{\"message\":\"hello from kubelab\",\"pod\":%q,\"mode\":%q,\"path\":%q}", p.Metadata.Name, env["APP_MODE"], req.Path), jsonH}
	case "kubelab/web-frontend":
		return httpResponse{200, fmt.Sprintf("<!doctype html><title>Kubelab Shop</title><h1>Kubelab Shop</h1><!-- pod %s -->", p.Metadata.Name), html}
	}
	for _, hp := range info.HealthyPaths {
		if hp == req.Path {
			return httpResponse{200, "ok", map[string]string{"content-type": "text/plain"}}
		}
	}
	if info.DefaultPort > 0 && len(info.HealthyPaths) == 0 {
		return httpResponse{0, "", nil} // not an HTTP server
	}
	return httpResponse{404, "404 page not found", map[string]string{"content-type": "text/plain"}}
}

func (c *Cluster) curlFail(o curlOpts, code int, msg string) error {
	if o.prog == "wget" {
		return errf("wget: %s\ncommand terminated with exit code 1", msg)
	}
	return errf("curl: (%d) %s\ncommand terminated with exit code %d", code, msg, code)
}

func (c *Cluster) formatResponse(o curlOpts, req httpRequest, r httpResponse, verbose []string) (string, error) {
	if r.Status == 0 {
		if o.prog == "wget" {
			return strings.Join(verbose, "\n"), errf("wget: error getting response: Connection reset by peer\ncommand terminated with exit code 1")
		}
		return strings.Join(verbose, "\n"), errf("curl: (52) Empty reply from server (this is not an HTTP service)\ncommand terminated with exit code 52")
	}
	statusLine := fmt.Sprintf("HTTP/1.1 %d %s", r.Status, statusText[r.Status])
	hdrs := []string{statusLine}
	keys := make([]string, 0, len(r.Headers))
	for k := range r.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		hdrs = append(hdrs, k+": "+r.Headers[k])
	}
	out := []string{}
	if o.verbose {
		out = append(out, verbose...)
		out = append(out, fmt.Sprintf("> %s %s HTTP/1.1", req.Method, req.Path), "> Host: "+req.Host, "> User-Agent: curl/8.9.1", ">")
		for _, h := range hdrs {
			out = append(out, "< "+h)
		}
		out = append(out, "<")
	} else if o.include || o.head {
		out = append(out, hdrs...)
		out = append(out, "")
	}
	if r.Status >= 400 {
		if o.prog == "wget" {
			return "", errf("wget: server returned error: %s\ncommand terminated with exit code 1", statusLine)
		}
		if o.fail {
			return strings.Join(out, "\n"), errf("curl: (22) The requested URL returned error: %d\ncommand terminated with exit code 22", r.Status)
		}
	}
	if !o.head {
		out = append(out, r.Body)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n"), nil
}
