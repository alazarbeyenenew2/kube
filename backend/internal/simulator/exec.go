package simulator

import (
	"fmt"
	"path"
	"strings"
)

// cmdExec simulates a small, safe set of in-container commands. Nothing is
// executed: responses are computed from virtual cluster state.
func (c *Cluster) cmdExec(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: expected 'exec POD -- COMMAND [args...]'")
	}
	ns, _ := c.nsFromArgs(a)
	target := a.Pos[0]
	if t, n, ok := strings.Cut(target, "/"); ok {
		switch resourceAliases[t] {
		case "pods":
			target = n
		case "deployments":
			d := c.Deployment(ns, n)
			if d == nil {
				return "", notFound("deployments", n)
			}
			pods := c.podsForDeployment(d)
			if len(pods) == 0 {
				return "", errf("error: no pods found for deployment %s", n)
			}
			target = pods[0].Metadata.Name
		case "statefulsets":
			st := c.StatefulSet(ns, n)
			if st == nil {
				return "", notFound("statefulsets", n)
			}
			pods := c.StatefulSetPods(st)
			if len(pods) == 0 {
				return "", errf("error: no pods found for statefulset %s", n)
			}
			target = pods[0].Metadata.Name
		default:
			return "", errf("error: exec supports pods, deployments and statefulsets")
		}
	}
	p := c.Pod(ns, target)
	if p == nil {
		return "", notFound("pods", target)
	}
	cmd := a.Rest
	if len(cmd) == 0 {
		cmd = a.Pos[1:]
		if len(cmd) == 0 {
			return "", errf("error: you must specify at least one command for the container, e.g. kubectl exec %s -- env", target)
		}
	}
	idx := 0
	if cn := a.Get("container"); cn != "" {
		idx = -1
		for i, ct := range p.Spec.Containers {
			if ct.Name == cn {
				idx = i
			}
		}
		if idx < 0 {
			return "", errf("error: container %s not found in pod %s", cn, target)
		}
	}
	cs := p.Status.ContainerStatuses[idx]
	if cs.State != "running" {
		return "", errf("error: unable to upgrade connection: container not found (%q is %s)", p.Spec.Containers[idx].Name, orDefault(cs.Reason, cs.State))
	}
	ctr := &p.Spec.Containers[idx]
	env, _ := c.containerEnv(p, ctr)
	env["HOSTNAME"] = p.Metadata.Name
	env["PATH"] = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	env["KUBERNETES_SERVICE_HOST"] = "10.96.0.1"
	env["KUBERNETES_SERVICE_PORT"] = "443"

	prog := cmd[0]
	args := cmd[1:]
	if (prog == "sh" || prog == "bash" || prog == "/bin/sh" || prog == "/bin/bash") && len(args) >= 2 && args[0] == "-c" {
		return c.execScript(p, idx, env, strings.Join(args[1:], " "))
	}
	return c.execProgram(p, idx, env, prog, args)
}

// execScript runs a `sh -c` script: commands joined by && or ;, each with an
// optional > or >> redirection into the container's filesystem.
func (c *Cluster) execScript(p *Pod, idx int, env map[string]string, script string) (string, error) {
	steps, err := splitShell(expandVars(script, env))
	if err != nil {
		return "", errf("sh: %v", err)
	}
	outs := []string{}
	var lastErr error
	for _, st := range steps {
		if st.andThen && lastErr != nil {
			break
		}
		tokens, err := Tokenize(st.cmd)
		if err != nil {
			return "", errf("sh: %v", err)
		}
		if len(tokens) == 0 {
			continue
		}
		out, err := c.execProgram(p, idx, env, tokens[0], tokens[1:])
		lastErr = err
		if err != nil {
			if out != "" {
				outs = append(outs, out)
			}
			outs = append(outs, err.Error())
			continue
		}
		if st.redirect != "" {
			content := out
			if content != "" || tokens[0] == "echo" {
				content += "\n"
			}
			if werr := c.writeFile(p, idx, st.target, content, st.redirect == ">>"); werr != nil {
				lastErr = werr
				outs = append(outs, werr.Error())
			}
			continue
		}
		if out != "" {
			outs = append(outs, out)
		}
	}
	if lastErr != nil {
		return "", errf("%s", strings.Join(outs, "\n"))
	}
	return strings.Join(outs, "\n"), nil
}

func (c *Cluster) execProgram(p *Pod, idx int, env map[string]string, prog string, args []string) (string, error) {
	ctr := &p.Spec.Containers[idx]
	target := p.Metadata.Name
	switch prog {
	case "sh", "bash", "/bin/sh", "/bin/bash", "ash":
		return "", errf("Interactive shells are not available in the simulator.\nRun a single command instead, for example:\n  kubectl exec %s -- env\n  kubectl exec %s -- sh -c \"echo hello > /tmp/hello.txt\"", target, target)
	case "env", "printenv":
		if len(args) > 0 {
			if v, ok := env[args[0]]; ok {
				return v, nil
			}
			return "", errf("command terminated with exit code 1")
		}
		return strings.Join(sortedEnv(env), "\n"), nil
	case "hostname":
		return p.Metadata.Name, nil
	case "echo":
		out := []string{}
		for _, s := range args {
			if strings.HasPrefix(s, "$") {
				s = env[strings.Trim(s, "${}")]
			}
			out = append(out, s)
		}
		return strings.Join(out, " "), nil
	case "ls":
		dir := "/"
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				dir = a
			}
		}
		return c.execLs(p, idx, dir)
	case "cat":
		if len(args) == 0 {
			return "", errf("cat: missing operand")
		}
		outs := []string{}
		for _, f := range args {
			out, err := c.execCat(p, idx, f)
			if err != nil {
				return strings.Join(outs, "\n"), err
			}
			outs = append(outs, strings.TrimSuffix(out, "\n"))
		}
		return strings.Join(outs, "\n"), nil
	case "touch":
		if len(args) == 0 {
			return "", errf("touch: missing file operand")
		}
		for _, f := range args {
			abs := absPath(f)
			if _, ok := c.visibleFiles(p, idx)[abs]; ok {
				continue
			}
			if err := c.writeFile(p, idx, f, "", true); err != nil {
				return "", errf("%s", strings.Replace(err.Error(), "sh: can't create", "touch:", 1))
			}
		}
		return "", nil
	case "mkdir":
		for _, d := range args {
			if strings.HasPrefix(d, "-") {
				continue
			}
			if err := c.makeDir(p, idx, d); err != nil {
				return "", err
			}
		}
		return "", nil
	case "rm":
		recursive := false
		files := []string{}
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				recursive = recursive || strings.ContainsAny(a, "rR")
				continue
			}
			files = append(files, a)
		}
		if len(files) == 0 {
			return "", errf("rm: missing operand")
		}
		for _, f := range files {
			if err := c.removeFile(p, idx, f, recursive); err != nil {
				return "", err
			}
		}
		return "", nil
	case "df":
		return c.execDF(p, idx), nil
	case "sleep", "true", "sync":
		return "", nil
	case "curl", "wget":
		return c.execHTTP(p, prog, args)
	case "nslookup", "dig", "host":
		if len(args) == 0 {
			return "", errf("%s: missing host name", prog)
		}
		return c.execLookup(p, args[len(args)-1])
	case "ps":
		return fmt.Sprintf("PID   USER     COMMAND\n    1 root     %s\n   %d root     ps", processName(ctr), 7+podRestarts(p)), nil
	case "whoami", "id":
		info, _ := LookupImage(ctr.Image)
		uid := containerUID(p, ctr, info)
		gid := uid
		if ctr.SecurityContext != nil && ctr.SecurityContext.RunAsGroup != nil {
			gid = *ctr.SecurityContext.RunAsGroup
		} else if p.Spec.SecurityContext != nil && p.Spec.SecurityContext.RunAsGroup != nil {
			gid = *p.Spec.SecurityContext.RunAsGroup
		}
		name := map[int64]string{0: "root", 101: "nginx", 999: "redis", 1001: "app", 65532: "nonroot"}[uid]
		if prog == "whoami" {
			if name == "" {
				return "", errf("whoami: unknown uid %d\ncommand terminated with exit code 1", uid)
			}
			return name, nil
		}
		user := fmt.Sprint(uid)
		if name != "" {
			user += "(" + name + ")"
		}
		groups := fmt.Sprint(gid)
		if p.Spec.SecurityContext != nil && p.Spec.SecurityContext.FSGroup != nil {
			groups += fmt.Sprintf(",%d", *p.Spec.SecurityContext.FSGroup)
		}
		return fmt.Sprintf("uid=%s gid=%d groups=%s", user, gid, groups), nil
	case "date", "pwd", "uname":
		return map[string]string{"date": c.now().UTC().Format("Mon Jan _2 15:04:05 UTC 2006"), "pwd": "/", "uname": "Linux"}[prog], nil
	case "kubectl":
		repo, _ := ParseImage(ctr.Image)
		if repo != "bitnami/kubectl" {
			return "", errf("OCI runtime exec failed: exec: \"kubectl\": executable file not found in $PATH (use an image that ships kubectl, such as bitnami/kubectl)")
		}
		return c.kubectlInPod(p, args)
	}
	return "", errf("OCI runtime exec failed: exec: %q: executable file not found in $PATH\n(simulated commands: env, printenv, hostname, id, whoami, ls, cat, echo, touch, mkdir, rm, df, curl, wget, nslookup, ps, and kubectl in images that ship it; use sh -c \"...\" for > redirection and &&)", prog)
}

func processName(ctr *Container) string {
	if len(ctr.Command) > 0 {
		return strings.Join(append(append([]string{}, ctr.Command...), ctr.Args...), " ")
	}
	repo, _ := ParseImage(ctr.Image)
	switch repo {
	case "nginx":
		return "nginx: master process nginx -g daemon off;"
	case "redis":
		return "redis-server *:6379"
	case "postgres":
		return "postgres"
	}
	return containerName(ctr.Image)
}

// mountedFiles returns path -> content for ConfigMap/Secret volume mounts.
func (c *Cluster) mountedFiles(p *Pod, ctr *Container) map[string]string {
	files := map[string]string{}
	for _, m := range ctr.VolumeMounts {
		for _, v := range p.Spec.Volumes {
			if v.Name != m.Name {
				continue
			}
			var data map[string]string
			if v.ConfigMap != nil {
				if cm := c.ConfigMap(p.Metadata.Namespace, v.ConfigMap.Name); cm != nil {
					data = cm.Data
				}
			}
			if v.Secret != nil {
				if s := c.Secret(p.Metadata.Namespace, v.Secret.SecretName); s != nil {
					data = s.Data
				}
			}
			if v.EmptyDir != nil {
				files[path.Clean(m.MountPath)+"/"] = ""
			}
			for k, val := range data {
				files[path.Join(m.MountPath, k)] = val
			}
			if data != nil && len(data) == 0 {
				files[path.Clean(m.MountPath)+"/"] = ""
			}
		}
	}
	return files
}

func (c *Cluster) execLs(p *Pod, idx int, dir string) (string, error) {
	dir = absPath(dir)
	files := c.visibleFiles(p, idx)
	if _, ok := files[dir]; ok && dir != "/" {
		return path.Base(dir), nil // ls on a file prints its name
	}
	entries := map[string]bool{}
	for f := range files {
		f = strings.TrimSuffix(f, "/")
		if strings.HasPrefix(f, dir+"/") || dir == "/" {
			rest := strings.TrimPrefix(strings.TrimPrefix(f, dir), "/")
			if rest == "" {
				continue
			}
			entries[strings.Split(rest, "/")[0]] = true
		}
	}
	if dir == "/" {
		for _, d := range []string{"bin", "dev", "etc", "home", "proc", "root", "tmp", "usr", "var"} {
			entries[d] = true
		}
	}
	if len(entries) == 0 {
		if _, ok := files[dir+"/"]; ok || dir == "/tmp" {
			return "", nil
		}
		return "", errf("ls: cannot access '%s': No such file or directory\ncommand terminated with exit code 2", dir)
	}
	return strings.Join(sortedKeys(entries), "\n"), nil
}

func (c *Cluster) execCat(p *Pod, idx int, file string) (string, error) {
	file = absPath(file)
	if v, ok := c.visibleFiles(p, idx)[file]; ok {
		return v, nil
	}
	if strings.HasPrefix(file, saTokenDir+"/") {
		if !c.automountToken(p) {
			return "", errf("cat: %s: No such file or directory\ncommand terminated with exit code 1", file)
		}
		switch path.Base(file) {
		case "token":
			return fakeToken(p.Metadata.Namespace, orDefault(p.Spec.ServiceAccountName, "default")), nil
		case "namespace":
			return p.Metadata.Namespace, nil
		case "ca.crt":
			return "-----BEGIN CERTIFICATE-----\n(kubelab cluster CA)\n-----END CERTIFICATE-----", nil
		}
	}
	switch file {
	case "/etc/hostname":
		return p.Metadata.Name, nil
	case "/etc/resolv.conf":
		return fmt.Sprintf("search %s.svc.cluster.local svc.cluster.local cluster.local\nnameserver 10.96.0.10\noptions ndots:5", p.Metadata.Namespace), nil
	case "/etc/hosts":
		return fmt.Sprintf("127.0.0.1\tlocalhost\n%s\t%s", p.Status.PodIP, p.Metadata.Name), nil
	}
	return "", errf("cat: %s: No such file or directory\ncommand terminated with exit code 1", file)
}

// resolve implements cluster DNS for Services: name, name.ns, name.ns.svc[.cluster.local].
func (c *Cluster) resolve(fromNS, host string) (*Service, *Pod) {
	host = strings.TrimSuffix(host, ".")
	parts := strings.Split(host, ".")
	name, ns := parts[0], fromNS
	if p := c.resolvePodDNS(fromNS, parts); p != nil {
		return nil, p
	}
	switch {
	case len(parts) == 1:
	case len(parts) == 2:
		ns = parts[1]
	case len(parts) >= 3 && parts[2] == "svc":
		ns = parts[1]
	default:
		// Maybe an IP address.
		for _, s := range c.Services {
			if s.Spec.ClusterIP == host {
				return s, nil
			}
		}
		for _, p := range c.Pods {
			if p.Status.PodIP == host {
				return nil, p
			}
		}
		return nil, nil
	}
	return c.Service(ns, name), nil
}

// resolvePodDNS implements per-Pod records of headless Services:
// <pod>.<service>[.<namespace>[.svc[.cluster.local]]] for StatefulSet Pods.
func (c *Cluster) resolvePodDNS(fromNS string, parts []string) *Pod {
	if len(parts) < 2 {
		return nil
	}
	ns := fromNS
	if len(parts) >= 3 && parts[2] != "svc" {
		ns = parts[2]
	}
	svc := c.Service(ns, parts[1])
	p := c.Pod(ns, parts[0])
	if svc == nil || svc.Spec.ClusterIP != "None" || p == nil || len(p.Metadata.OwnerReferences) == 0 {
		return nil
	}
	o := p.Metadata.OwnerReferences[0]
	if s := c.StatefulSet(ns, o.Name); o.Kind == "StatefulSet" && s != nil && s.Spec.ServiceName == svc.Metadata.Name && p.Status.PodIP != "" {
		return p
	}
	return nil
}

func (c *Cluster) execLookup(p *Pod, host string) (string, error) {
	if !c.dnsAllowed(p) {
		return ";; connection timed out; no servers could be reached", errf("command terminated with exit code 1")
	}
	s, target := c.resolve(p.Metadata.Namespace, host)
	header := "Server:\t\t10.96.0.10\nAddress:\t10.96.0.10#53\n\n"
	nx := func() (string, error) {
		return header + fmt.Sprintf("** server can't find %s: NXDOMAIN", host), errf("command terminated with exit code 1")
	}
	if target != nil {
		if o := target.Metadata.OwnerReferences; len(o) > 0 && o[0].Kind == "StatefulSet" {
			if st := c.StatefulSet(target.Metadata.Namespace, o[0].Name); st != nil {
				return header + fmt.Sprintf("Name:\t%s.%s.%s.svc.cluster.local\nAddress: %s", target.Metadata.Name, st.Spec.ServiceName, target.Metadata.Namespace, target.Status.PodIP), nil
			}
		}
		return nx()
	}
	if s == nil {
		return nx()
	}
	fqdn := fmt.Sprintf("%s.%s.svc.cluster.local", s.Metadata.Name, s.Metadata.Namespace)
	if s.Spec.ClusterIP == "None" {
		// A headless Service has no virtual IP: DNS returns every ready Pod.
		eps := c.Endpoints(s)
		if len(eps) == 0 {
			return nx()
		}
		lines := []string{}
		for _, e := range eps {
			lines = append(lines, fmt.Sprintf("Name:\t%s\nAddress: %s", fqdn, e.IP))
		}
		return header + strings.Join(lines, "\n"), nil
	}
	return header + fmt.Sprintf("Name:\t%s\nAddress: %s", fqdn, s.Spec.ClusterIP), nil
}

const saTokenDir = "/var/run/secrets/kubernetes.io/serviceaccount"

// automountToken reports whether the ServiceAccount token is mounted.
func (c *Cluster) automountToken(p *Pod) bool {
	if p.Spec.AutomountServiceAccountToken != nil {
		return *p.Spec.AutomountServiceAccountToken
	}
	if sa := c.ServiceAccount(p.Metadata.Namespace, orDefault(p.Spec.ServiceAccountName, "default")); sa != nil && sa.AutomountServiceAccountToken != nil {
		return *sa.AutomountServiceAccountToken
	}
	return true
}

// kubectlInPod runs kubectl inside a Pod: it talks to the API server with
// the Pod's ServiceAccount token and defaults to the Pod's namespace.
func (c *Cluster) kubectlInPod(p *Pod, args []string) (string, error) {
	u := saUser(p.Metadata.Namespace, orDefault(p.Spec.ServiceAccountName, "default"))
	if !c.automountToken(p) {
		u = UserInfo{Name: "system:anonymous", Groups: []string{"system:unauthenticated"}}
	}
	if len(args) > 0 && (args[0] == "exec" || args[0] == "helm") {
		return "", errf("error: nested kubectl exec is not supported in the simulator")
	}
	saved := c.CurrentNamespace
	c.CurrentNamespace = p.Metadata.Namespace
	defer func() { c.CurrentNamespace = saved }()
	out, err := c.kubectlAs(args, &u)
	if err != nil {
		return out, errf("%s\ncommand terminated with exit code 1", err.Error())
	}
	return out, nil
}
