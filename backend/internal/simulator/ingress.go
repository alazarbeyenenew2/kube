package simulator

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Ingress routes external HTTP(S) traffic to Services by host and path. An
// Ingress object is only a set of rules: nothing happens until an ingress
// controller (here a simulated ingress-nginx) is running, and the address
// clients reach it on is the controller's LoadBalancer Service.

const (
	ingressNginxController = "k8s.io/ingress-nginx"
	ingressControllerImage = "registry.k8s.io/ingress-nginx/controller"
	labCAName              = "KubeLab Lab CA"
	fakeCertCN             = "Kubernetes Ingress Controller Fake Certificate"
)

type IngressServiceBackend struct {
	Name string `json:"name" yaml:"name"`
	Port struct {
		Number int    `json:"number,omitempty" yaml:"number,omitempty"`
		Name   string `json:"name,omitempty" yaml:"name,omitempty"`
	} `json:"port" yaml:"port"`
}

type IngressBackend struct {
	Service *IngressServiceBackend `json:"service,omitempty" yaml:"service,omitempty"`
}

type HTTPIngressPath struct {
	Path     string         `json:"path,omitempty" yaml:"path,omitempty"`
	PathType string         `json:"pathType" yaml:"pathType"`
	Backend  IngressBackend `json:"backend" yaml:"backend"`
}

type IngressRule struct {
	Host string `json:"host,omitempty" yaml:"host,omitempty"`
	HTTP *struct {
		Paths []HTTPIngressPath `json:"paths" yaml:"paths"`
	} `json:"http,omitempty" yaml:"http,omitempty"`
}

type IngressTLS struct {
	Hosts      []string `json:"hosts,omitempty" yaml:"hosts,omitempty"`
	SecretName string   `json:"secretName,omitempty" yaml:"secretName,omitempty"`
}

type IngressSpec struct {
	IngressClassName string          `json:"ingressClassName,omitempty" yaml:"ingressClassName,omitempty"`
	DefaultBackend   *IngressBackend `json:"defaultBackend,omitempty" yaml:"defaultBackend,omitempty"`
	TLS              []IngressTLS    `json:"tls,omitempty" yaml:"tls,omitempty"`
	Rules            []IngressRule   `json:"rules,omitempty" yaml:"rules,omitempty"`
}

type Ingress struct {
	Metadata ObjectMeta  `json:"metadata"`
	Spec     IngressSpec `json:"spec"`
}

type IngressClass struct {
	Metadata   ObjectMeta `json:"metadata"`
	Controller string     `json:"controller"`
}

func (ic *IngressClass) IsDefault() bool {
	return ic.Metadata.Annotations["ingressclass.kubernetes.io/is-default-class"] == "true"
}

func init() {
	registerImage(&ImageInfo{
		MemoryMi: 92, CPUMilli: 4,
		Repo: ingressControllerImage, Tags: []string{"v1.11.2", "v1.11.3", "v1.12.0"}, DefaultPort: 80, ExtraPorts: []int{443, 10254},
		HealthyPaths: []string{"/healthz"},
		Description:  "ingress-nginx controller: routes HTTP(S) to Services according to Ingress rules (ports 80 and 443)",
		Serve:        ingressServe,
		LogsFor: func(c *Cluster, p *Pod, ctr *Container) []string {
			lines := []string{
				"-------------------------------------------------------------------------------",
				"NGINX Ingress controller",
				"  Release:       v1.11.2",
				"-------------------------------------------------------------------------------",
				"\"Starting NGINX Ingress controller\"",
			}
			for _, ic := range c.IngressClassList() {
				if ic.Controller == ingressNginxController {
					lines = append(lines, fmt.Sprintf("\"Found valid IngressClass\" ingressclass=%q", ic.Metadata.Name))
				}
			}
			for _, ing := range c.IngressesIn("") {
				if c.ingressServed(ing) {
					lines = append(lines, fmt.Sprintf("\"Found valid IngressClass\" ingress=\"%s/%s\" ingressclass=%q", ing.Metadata.Namespace, ing.Metadata.Name, c.ingressClassOf(ing)))
				} else {
					lines = append(lines, fmt.Sprintf("\"Ignoring ingress because of error while validating ingress class\" ingress=\"%s/%s\" error=\"no object matching key %q in local store\"", ing.Metadata.Namespace, ing.Metadata.Name, orDefault(ing.Spec.IngressClassName, "<default>")))
				}
			}
			return append(lines, "\"Backend successfully reloaded\"")
		},
	})
}

func (c *Cluster) Ingress(ns, name string) *Ingress { return c.Ingresses[key(ns, name)] }

func (c *Cluster) IngressesIn(ns string) []*Ingress {
	out := []*Ingress{}
	for _, k := range sortedKeys(c.Ingresses) {
		if i := c.Ingresses[k]; ns == "" || i.Metadata.Namespace == ns {
			out = append(out, i)
		}
	}
	return out
}

func (c *Cluster) IngressClassList() []*IngressClass {
	out := []*IngressClass{}
	for _, k := range sortedKeys(c.IngressClasses) {
		out = append(out, c.IngressClasses[k])
	}
	return out
}

func isIngressController(p *Pod) bool {
	for _, ct := range p.Spec.Containers {
		if repo, _ := ParseImage(ct.Image); repo == ingressControllerImage {
			return true
		}
	}
	return false
}

// ingressControllers returns ready controller Pods.
func (c *Cluster) ingressControllers() []*Pod {
	out := []*Pod{}
	for _, p := range c.PodsIn("") {
		if isIngressController(p) && p.Status.Ready {
			out = append(out, p)
		}
	}
	return out
}

// ingressClassOf is the class an Ingress asks for (or the default class).
func (c *Cluster) ingressClassOf(ing *Ingress) string {
	if ing.Spec.IngressClassName != "" {
		return ing.Spec.IngressClassName
	}
	if ing.Metadata.Annotations["kubernetes.io/ingress.class"] != "" {
		return ing.Metadata.Annotations["kubernetes.io/ingress.class"]
	}
	for _, ic := range c.IngressClassList() {
		if ic.IsDefault() {
			return ic.Metadata.Name
		}
	}
	return ""
}

// ingressServed reports whether a running controller picks up the Ingress.
func (c *Cluster) ingressServed(ing *Ingress) bool {
	ic := c.IngressClasses[c.ingressClassOf(ing)]
	return ic != nil && ic.Controller == ingressNginxController && len(c.ingressControllers()) > 0
}

// controllerAddress is the external IP of the controller's LoadBalancer Service.
func (c *Cluster) controllerAddress() string {
	ctrls := c.ingressControllers()
	if len(ctrls) == 0 {
		return ""
	}
	for _, s := range c.ServicesIn("") {
		if s.Spec.Type != "LoadBalancer" || s.ExternalIP == "" {
			continue
		}
		for _, p := range ctrls {
			if p.Metadata.Namespace == s.Metadata.Namespace && matchesSelector(s.Spec.Selector, p.Metadata.Labels) {
				return s.ExternalIP
			}
		}
	}
	return ""
}

// IngressAddress is the ADDRESS column: empty until a controller serves it.
func (c *Cluster) IngressAddress(ing *Ingress) string {
	if !c.ingressServed(ing) {
		return ""
	}
	return c.controllerAddress()
}

// publicDNS is the lab's public DNS: *.example.com and *.kubelab.test point
// at the ingress controller's load balancer, if there is one.
func (c *Cluster) publicDNS(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "example.com" || strings.HasSuffix(host, ".example.com") || strings.HasSuffix(host, ".kubelab.test") {
		return c.controllerAddress()
	}
	return ""
}

func hostMatches(rule, host string) bool {
	if rule == "" {
		return true
	}
	if strings.HasPrefix(rule, "*.") {
		suffix := rule[1:]
		return strings.HasSuffix(host, suffix) && !strings.Contains(strings.TrimSuffix(host, suffix), ".") && len(host) > len(suffix)
	}
	return strings.EqualFold(rule, host)
}

func pathMatches(pathType, rulePath, reqPath string) (bool, int) {
	rulePath = orDefault(rulePath, "/")
	if pathType == "Exact" {
		return rulePath == reqPath, len(rulePath)*2 + 1
	}
	// Prefix (and ImplementationSpecific): whole path elements.
	if rulePath == "/" {
		return true, 2
	}
	rp := strings.TrimSuffix(rulePath, "/")
	if reqPath == rp || strings.HasPrefix(reqPath, rp+"/") {
		return true, len(rp) * 2
	}
	return false, 0
}

type ingressMatch struct {
	ing     *Ingress
	backend *IngressBackend
	path    string
}

// matchIngress picks the rule ingress-nginx would use: the most specific
// host, then the longest matching path (Exact beats Prefix on a tie).
func (c *Cluster) matchIngress(host, reqPath string) *ingressMatch {
	var best *ingressMatch
	bestHost, bestScore := -1, -1
	for _, ing := range c.IngressesIn("") {
		if !c.ingressServed(ing) {
			continue
		}
		for _, r := range ing.Spec.Rules {
			if !hostMatches(r.Host, host) || r.HTTP == nil {
				continue
			}
			hs := 0
			if r.Host != "" {
				hs = 1
				if !strings.HasPrefix(r.Host, "*.") {
					hs = 2
				}
			}
			for i := range r.HTTP.Paths {
				hp := &r.HTTP.Paths[i]
				ok, score := pathMatches(hp.PathType, hp.Path, reqPath)
				if !ok {
					continue
				}
				if hs > bestHost || hs == bestHost && score > bestScore {
					best, bestHost, bestScore = &ingressMatch{ing, &hp.Backend, orDefault(hp.Path, "/")}, hs, score
				}
			}
		}
	}
	if best != nil {
		return best
	}
	for _, ing := range c.IngressesIn("") {
		if c.ingressServed(ing) && ing.Spec.DefaultBackend != nil {
			return &ingressMatch{ing, ing.Spec.DefaultBackend, ""}
		}
	}
	return nil
}

const nginx404 = "<html>\n<head><title>404 Not Found</title></head>\n<body>\n<center><h1>404 Not Found</h1></center>\n<hr><center>nginx</center>\n</body>\n</html>"
const nginx503 = "<html>\n<head><title>503 Service Temporarily Unavailable</title></head>\n<body>\n<center><h1>503 Service Temporarily Unavailable</h1></center>\n<hr><center>nginx</center>\n</body>\n</html>"
const nginx502 = "<html>\n<head><title>502 Bad Gateway</title></head>\n<body>\n<center><h1>502 Bad Gateway</h1></center>\n<hr><center>nginx</center>\n</body>\n</html>"

func (c *Cluster) ingressHasTLS(ing *Ingress, host string) bool {
	for _, t := range ing.Spec.TLS {
		for _, h := range t.Hosts {
			if hostMatches(h, host) {
				return true
			}
		}
	}
	return false
}

// ingressServe is the controller's request handling.
func ingressServe(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string) {
	if req.Path == "/healthz" && req.Host == "" {
		return 200, "ok"
	}
	m := c.matchIngress(req.Host, req.Path)
	if m == nil {
		return 404, nginx404
	}
	if !req.TLS && c.ingressHasTLS(m.ing, req.Host) && m.ing.Metadata.Annotations["nginx.ingress.kubernetes.io/ssl-redirect"] != "false" {
		return 308, fmt.Sprintf("<html>\n<head><title>308 Permanent Redirect</title></head>\n<body>\n<center><h1>308 Permanent Redirect</h1></center>\n<hr><center>nginx</center>\n</body>\n</html>\n(redirecting to https://%s%s: TLS is configured for this host)", req.Host, req.Path)
	}
	be := m.backend.Service
	if be == nil {
		return 503, nginx503
	}
	svc := c.Service(m.ing.Metadata.Namespace, be.Name)
	if svc == nil {
		return 503, nginx503 + fmt.Sprintf("\n(Service %s/%s does not exist)", m.ing.Metadata.Namespace, be.Name)
	}
	port := be.Port.Number
	if be.Port.Name != "" {
		for _, sp := range svc.Spec.Ports {
			if sp.Name == be.Port.Name {
				port = sp.Port
			}
		}
	}
	target, _, why := c.route(p, svc.Metadata.Name+"."+svc.Metadata.Namespace, port)
	if why != "" {
		return 503, nginx503 + "\n(" + why + ")"
	}
	fwd := req
	fwd.From, fwd.TLS = p, false
	if rt := m.ing.Metadata.Annotations["nginx.ingress.kubernetes.io/rewrite-target"]; rt == "/" && m.path != "/" {
		fwd.Path = "/" + strings.TrimPrefix(strings.TrimPrefix(req.Path, strings.TrimSuffix(m.path, "/")), "/")
	}
	resp, why := c.deliver(target, fwd)
	if why != "" {
		return 502, nginx502 + "\n(" + why + ")"
	}
	return resp.Status, resp.Body
}

// ---------------------------------------------------------------- TLS

type certInfo struct {
	CN      string
	Hosts   []string
	Issuer  string
	Trusted bool
}

var certMarker = regexp.MustCompile(`kubelab-cert\s+CN=(\S+)(?:\s+SAN=(\S+))?(?:\s+ISSUER=(.+))?`)

// parseCert reads the lab's demo certificates: PEM blocks whose body carries
// a "kubelab-cert CN=... SAN=... ISSUER=..." marker instead of real DER.
func parseCert(pem string) (certInfo, bool) {
	if !strings.Contains(pem, "BEGIN CERTIFICATE") {
		return certInfo{}, false
	}
	m := certMarker.FindStringSubmatch(pem)
	if m == nil {
		return certInfo{CN: "unknown", Issuer: "unknown", Trusted: false}, true
	}
	ci := certInfo{CN: m[1], Hosts: []string{m[1]}, Issuer: orDefault(strings.TrimSpace(m[3]), m[1])}
	if m[2] != "" {
		ci.Hosts = strings.Split(m[2], ",")
	}
	ci.Trusted = ci.Issuer == labCAName
	return ci, true
}

func certMatches(hosts []string, host string) bool {
	for _, h := range hosts {
		if hostMatches(h, host) && h != "" {
			return true
		}
	}
	return false
}

// tlsCertificate is the certificate a Pod presents for a server name, if it
// terminates TLS at all.
func (c *Cluster) tlsCertificate(p *Pod, sni string) (certInfo, bool) {
	if !isIngressController(p) {
		return certInfo{}, false
	}
	for _, ing := range c.IngressesIn("") {
		if !c.ingressServed(ing) {
			continue
		}
		for _, t := range ing.Spec.TLS {
			for _, h := range t.Hosts {
				if !hostMatches(h, sni) {
					continue
				}
				if s := c.Secret(ing.Metadata.Namespace, t.SecretName); s != nil {
					if ci, ok := parseCert(s.Data["tls.crt"]); ok {
						return ci, true
					}
				}
			}
		}
	}
	return certInfo{CN: fakeCertCN, Hosts: []string{"ingress.local"}, Issuer: fakeCertCN}, true
}

// ---------------------------------------------------------------- apply

type ingressYAML struct {
	Metadata ObjectMeta  `yaml:"metadata"`
	Spec     IngressSpec `yaml:"spec"`
}

func validateIngressBackend(b *IngressBackend, path string) error {
	if b == nil || b.Service == nil {
		return errf("%s.service: Required value: the simulator supports Service backends", path)
	}
	if b.Service.Name == "" {
		return errf("%s.service.name: Required value", path)
	}
	if (b.Service.Port.Number == 0) == (b.Service.Port.Name == "") {
		return errf("%s.service.port: Invalid value: exactly one of port.number or port.name is required", path)
	}
	return nil
}

var hostPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

func validateIngressSpec(name string, s *IngressSpec) error {
	inv := func(f string, a ...any) error {
		return errf("The Ingress %q is invalid: %s", name, fmt.Sprintf(f, a...))
	}
	if len(s.Rules) == 0 && s.DefaultBackend == nil {
		return inv("spec: Invalid value: either `defaultBackend` or `rules` must be specified")
	}
	if s.DefaultBackend != nil {
		if err := validateIngressBackend(s.DefaultBackend, "spec.defaultBackend"); err != nil {
			return inv("%v", err)
		}
	}
	for i, r := range s.Rules {
		if r.Host != "" {
			if isIPv4(r.Host) {
				return inv("spec.rules[%d].host: Invalid value: %q: must be a DNS name, not an IP address", i, r.Host)
			}
			if !hostPattern.MatchString(r.Host) {
				return inv("spec.rules[%d].host: Invalid value: %q: a lowercase RFC 1123 subdomain (a wildcard is only allowed as the first label, e.g. *.example.com)", i, r.Host)
			}
		}
		if r.HTTP == nil || len(r.HTTP.Paths) == 0 {
			return inv("spec.rules[%d].http.paths: Required value", i)
		}
		for j, p := range r.HTTP.Paths {
			pp := fmt.Sprintf("spec.rules[%d].http.paths[%d]", i, j)
			switch p.PathType {
			case "Prefix", "Exact", "ImplementationSpecific":
			case "":
				return inv("%s.pathType: Required value: pathType must be specified", pp)
			default:
				return inv("%s.pathType: Unsupported value: %q: supported values: \"Exact\", \"ImplementationSpecific\", \"Prefix\"", pp, p.PathType)
			}
			if p.Path != "" && !strings.HasPrefix(p.Path, "/") {
				return inv("%s.path: Invalid value: %q: must be an absolute path", pp, p.Path)
			}
			if err := validateIngressBackend(&r.HTTP.Paths[j].Backend, pp+".backend"); err != nil {
				return inv("%v", err)
			}
		}
	}
	for i, t := range s.TLS {
		for _, h := range t.Hosts {
			if !hostPattern.MatchString(h) {
				return inv("spec.tls[%d].hosts: Invalid value: %q", i, h)
			}
		}
	}
	return nil
}

func (c *Cluster) applyIngress(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y ingressYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	for i := range y.Spec.Rules {
		y.Spec.Rules[i].Host = strings.ToLower(y.Spec.Rules[i].Host)
	}
	if err := validateIngressSpec(o.Name, &y.Spec); err != nil {
		return "", err
	}
	if exists {
		ing := c.Ingress(ns, o.Name)
		if reflect.DeepEqual(jsonNorm(ing.Spec), jsonNorm(y.Spec)) && reflect.DeepEqual(ing.Metadata.Labels, y.Metadata.Labels) && reflect.DeepEqual(ing.Metadata.Annotations, y.Metadata.Annotations) {
			return ref + " unchanged", nil
		}
		ing.Spec, ing.Metadata.Labels, ing.Metadata.Annotations = y.Spec, y.Metadata.Labels, y.Metadata.Annotations
		c.ingressSynced(ing)
		return ref + " configured", nil
	}
	ing := &Ingress{Metadata: c.newMeta(ns, o.Name), Spec: y.Spec}
	ing.Metadata.Labels, ing.Metadata.Annotations = y.Metadata.Labels, y.Metadata.Annotations
	c.Ingresses[key(ns, o.Name)] = ing
	c.ingressSynced(ing)
	return ref + " created", nil
}

func (c *Cluster) ingressSynced(ing *Ingress) {
	if c.ingressServed(ing) {
		c.event(ing.Metadata.Namespace, "Normal", "Sync", "Ingress", ing.Metadata.Name, "Scheduled for sync")
	}
}

type ingressClassYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Controller string `yaml:"controller"`
	} `yaml:"spec"`
}

func (c *Cluster) applyIngressClass(o ParsedObject, ref string, exists bool) (string, error) {
	var y ingressClassYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	if exists {
		ic := c.IngressClasses[o.Name]
		if ic.Controller != y.Spec.Controller {
			return "", errf("The IngressClass %q is invalid: spec.controller: Invalid value: %q: field is immutable", o.Name, y.Spec.Controller)
		}
		if reflect.DeepEqual(ic.Metadata.Annotations, y.Metadata.Annotations) && reflect.DeepEqual(ic.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		ic.Metadata.Annotations, ic.Metadata.Labels = y.Metadata.Annotations, y.Metadata.Labels
		return ref + " configured", nil
	}
	ic := &IngressClass{Metadata: c.newMeta("", o.Name), Controller: y.Spec.Controller}
	ic.Metadata.Annotations, ic.Metadata.Labels = y.Metadata.Annotations, y.Metadata.Labels
	c.IngressClasses[o.Name] = ic
	return ref + " created", nil
}

// cmdCreateIngress implements
// kubectl create ingress NAME --class=nginx --rule="host/path*=svc:port[,tls[=secret]]".
func (c *Cluster) cmdCreateIngress(a *Args, ns string, dry bool) (string, error) {
	if len(a.Pos) < 2 {
		return "", errf("error: usage: kubectl create ingress NAME --class=nginx --rule=\"host/path=service:port\"")
	}
	name := a.Pos[1]
	if err := validateName("Ingress", name); err != nil {
		return "", err
	}
	spec := IngressSpec{IngressClassName: a.Get("class")}
	parseBackend := func(s string) (*IngressBackend, error) {
		svc, port, ok := strings.Cut(s, ":")
		if !ok || svc == "" || port == "" {
			return nil, errf("error: backend %q must be SERVICE:PORT", s)
		}
		b := &IngressBackend{Service: &IngressServiceBackend{Name: svc}}
		if n, err := fmt.Sscanf(port, "%d", &b.Service.Port.Number); n != 1 || err != nil {
			b.Service.Port.Number = 0
			b.Service.Port.Name = port
		}
		return b, nil
	}
	if d := a.Get("default-backend"); d != "" {
		b, err := parseBackend(d)
		if err != nil {
			return "", err
		}
		spec.DefaultBackend = b
	}
	for _, rule := range a.Flags["rule"] {
		hp, rest, ok := strings.Cut(rule, "=")
		if !ok {
			return "", errf("error: rule %q must be HOST/PATH=SERVICE:PORT", rule)
		}
		backendPart, opts, _ := strings.Cut(rest, ",")
		b, err := parseBackend(backendPart)
		if err != nil {
			return "", err
		}
		host, p, hasPath := strings.Cut(hp, "/")
		p = "/" + p
		if !hasPath {
			p = "/"
		}
		pt := "Exact"
		if strings.HasSuffix(p, "*") {
			pt, p = "Prefix", strings.TrimSuffix(p, "*")
		}
		var r *IngressRule
		for i := range spec.Rules {
			if spec.Rules[i].Host == host {
				r = &spec.Rules[i]
			}
		}
		if r == nil {
			spec.Rules = append(spec.Rules, IngressRule{Host: host})
			r = &spec.Rules[len(spec.Rules)-1]
			r.HTTP = &struct {
				Paths []HTTPIngressPath `json:"paths" yaml:"paths"`
			}{}
		}
		r.HTTP.Paths = append(r.HTTP.Paths, HTTPIngressPath{Path: p, PathType: pt, Backend: *b})
		if strings.HasPrefix(opts, "tls") {
			_, secret, _ := strings.Cut(opts, "=")
			if host == "" {
				return "", errf("error: tls requires a host in rule %q", rule)
			}
			spec.TLS = append(spec.TLS, IngressTLS{Hosts: []string{host}, SecretName: secret})
		}
	}
	if err := validateIngressSpec(name, &spec); err != nil {
		return "", err
	}
	ing := &Ingress{Metadata: c.newMeta(ns, name), Spec: spec}
	for _, an := range a.Flags["annotation"] {
		k, v, ok := strings.Cut(an, "=")
		if !ok {
			return "", errf("error: annotation %q must be KEY=VALUE", an)
		}
		if ing.Metadata.Annotations == nil {
			ing.Metadata.Annotations = map[string]string{}
		}
		ing.Metadata.Annotations[k] = v
	}
	if dry {
		return emit(a, c.IngressManifest(ing), "ingress.networking.k8s.io/"+name, "created", true)
	}
	if err := c.requireNamespace(ns); err != nil {
		return "", err
	}
	if c.Ingress(ns, name) != nil {
		return "", alreadyExists("ingresses", name)
	}
	if err := c.checkCapacity(); err != nil {
		return "", errf("error: %v", err)
	}
	c.Ingresses[key(ns, name)] = ing
	c.ingressSynced(ing)
	return emit(a, c.IngressManifest(ing), "ingress.networking.k8s.io/"+name, "created", false)
}

// ---------------------------------------------------------------- render

func (c *Cluster) IngressManifest(ing *Ingress) map[string]any {
	status := map[string]any{"loadBalancer": map[string]any{}}
	if addr := c.IngressAddress(ing); addr != "" {
		status["loadBalancer"] = map[string]any{"ingress": []any{map[string]any{"ip": addr}}}
	}
	return map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "Ingress", "metadata": metaManifest(ing.Metadata, true),
		"spec": toPlain(ing.Spec), "status": status}
}

func (c *Cluster) IngressClassManifest(ic *IngressClass) map[string]any {
	return map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "IngressClass", "metadata": metaManifest(ic.Metadata, false),
		"spec": map[string]any{"controller": ic.Controller}}
}

func ingressHosts(ing *Ingress) string {
	hosts := []string{}
	for _, r := range ing.Spec.Rules {
		hosts = append(hosts, orDefault(r.Host, "*"))
	}
	if len(hosts) == 0 {
		return "*"
	}
	return strings.Join(hosts, ",")
}

func (c *Cluster) ingressRows(res, nsFilter string) (headers []string, rows []row) {
	switch res {
	case "ingresses":
		headers = []string{"NAME", "CLASS", "HOSTS", "ADDRESS", "PORTS", "AGE"}
		for _, ing := range c.IngressesIn(nsFilter) {
			ports := "80"
			if len(ing.Spec.TLS) > 0 {
				ports = "80, 443"
			}
			rows = append(rows, row{ing.Metadata.Namespace, ing.Metadata.Name, []string{ing.Metadata.Name, orDefault(ing.Spec.IngressClassName, "<none>"), ingressHosts(ing),
				c.IngressAddress(ing), ports, c.age(ing.Metadata.CreationTimestamp)}, nil, ing.Metadata.Labels, c.IngressManifest(ing)})
		}
	case "ingressclasses":
		headers = []string{"NAME", "CONTROLLER", "PARAMETERS", "AGE"}
		for _, ic := range c.IngressClassList() {
			rows = append(rows, row{"", ic.Metadata.Name, []string{ic.Metadata.Name, ic.Controller, "<none>", c.age(ic.Metadata.CreationTimestamp)}, nil, ic.Metadata.Labels, c.IngressClassManifest(ic)})
		}
	}
	return
}

func (c *Cluster) backendString(ns string, b *IngressBackend) string {
	if b == nil || b.Service == nil {
		return "<default>"
	}
	port := fmt.Sprint(b.Service.Port.Number)
	if b.Service.Port.Name != "" {
		port = b.Service.Port.Name
	}
	s := c.Service(ns, b.Service.Name)
	if s == nil {
		return fmt.Sprintf("%s:%s (<error: services %q not found>)", b.Service.Name, port, b.Service.Name)
	}
	eps := []string{}
	for _, e := range c.Endpoints(s) {
		eps = append(eps, fmt.Sprintf("%s:%d", e.IP, e.Port))
	}
	sort.Strings(eps)
	if len(eps) == 0 {
		return fmt.Sprintf("%s:%s (<none>)", b.Service.Name, port)
	}
	return fmt.Sprintf("%s:%s (%s)", b.Service.Name, port, strings.Join(eps, ","))
}

func (c *Cluster) describeIngress(ns, name string) (string, error) {
	ing := c.Ingress(ns, name)
	if ing == nil {
		return "", notFound("ingresses", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", ing.Metadata.Name)
	w.labels(0, "Labels", ing.Metadata.Labels)
	w.kv(0, "Namespace", ing.Metadata.Namespace)
	w.kv(0, "Address", c.IngressAddress(ing))
	w.kv(0, "Ingress Class", orDefault(ing.Spec.IngressClassName, "<none>"))
	w.kv(0, "Default backend", c.backendString(ns, ing.Spec.DefaultBackend))
	if len(ing.Spec.TLS) > 0 {
		w.line(0, "TLS:")
		for _, t := range ing.Spec.TLS {
			w.line(1, fmt.Sprintf("%s terminates %s", orDefault(t.SecretName, "SNI routes"), strings.Join(t.Hosts, ",")))
		}
	}
	w.line(0, "Rules:")
	rows := [][]string{{"  ----", "----", "--------"}}
	for _, r := range ing.Spec.Rules {
		rows = append(rows, []string{"  " + orDefault(r.Host, "*"), "", ""})
		if r.HTTP != nil {
			for i := range r.HTTP.Paths {
				hp := &r.HTTP.Paths[i]
				rows = append(rows, []string{"", orDefault(hp.Path, "/"), c.backendString(ns, &hp.Backend)})
			}
		}
	}
	w.b.WriteString(table([]string{"  Host", "Path", "Backends"}, rows, false))
	w.b.WriteString("\n")
	w.labels(0, "Annotations", ing.Metadata.Annotations)
	if !c.ingressServed(ing) {
		why := "no running ingress controller"
		if cls := c.ingressClassOf(ing); cls == "" {
			why = "no ingressClassName and no default IngressClass"
		} else if c.IngressClasses[cls] == nil {
			why = fmt.Sprintf("IngressClass %q does not exist", cls)
		}
		w.kv(0, "Note", "not served by any controller ("+why+")")
	}
	c.eventsFor(w, ns, "Ingress", name)
	return w.b.String(), nil
}

func (c *Cluster) describeIngressClass(name string) (string, error) {
	ic := c.IngressClasses[name]
	if ic == nil {
		return "", notFound("ingressclasses", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", ic.Metadata.Name)
	w.labels(0, "Labels", ic.Metadata.Labels)
	w.labels(0, "Annotations", ic.Metadata.Annotations)
	w.kv(0, "Controller", ic.Controller)
	w.kv(0, "Events", "<none>")
	return w.b.String(), nil
}
