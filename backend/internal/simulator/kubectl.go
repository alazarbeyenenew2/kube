package simulator

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	MaxCommandLength = 2000
	MaxOutputLength  = 64 * 1024
)

// Result is what the terminal displays after a command.
type Result struct {
	Output  string `json:"output"`
	Error   bool   `json:"error"`
	Clear   bool   `json:"clear,omitempty"`
	Mutated bool   `json:"mutated"`
}

type cmdError struct{ msg string }

func (e *cmdError) Error() string { return e.msg }

func errf(format string, a ...any) error { return &cmdError{fmt.Sprintf(format, a...)} }

func notFound(res, name string) error {
	return errf("Error from server (NotFound): %s%s %q not found", res, groupSuffix[res], name)
}

func alreadyExists(res, name string) error {
	return errf("Error from server (AlreadyExists): %s%s %q already exists", res, groupSuffix[res], name)
}

// Execute runs one terminal line against the virtual cluster. Every line is
// parsed by the simulator; nothing is ever passed to a host shell.
func (c *Cluster) Execute(line string) Result {
	line = strings.TrimSpace(line)
	if line == "" {
		return Result{}
	}
	if len(line) > MaxCommandLength {
		return Result{Output: fmt.Sprintf("error: command is too long (max %d characters)", MaxCommandLength), Error: true}
	}
	tokens, err := Tokenize(line)
	if err != nil {
		msg := "error: " + err.Error()
		if strings.Contains(line, " exec ") && strings.ContainsAny(line, "><&") {
			msg += "\nTip: to redirect or chain inside the container, wrap the command in sh -c, e.g.\n  kubectl exec POD -- sh -c \"echo hello > /data/hello.txt\""
		}
		return Result{Output: msg, Error: true}
	}
	if len(tokens) == 0 {
		return Result{}
	}
	var out string
	mutated := false
	switch tokens[0] {
	case "kubectl", "k", "helm":
		c.CommandCount++
		before, _ := c.Snapshot()
		if tokens[0] == "helm" {
			out, err = c.helm(tokens[1:])
		} else {
			out, err = c.kubectl(tokens[1:])
		}
		c.Reconcile()
		after, _ := c.Snapshot()
		// Time passes after each command: what you just observed is the
		// state "now"; the next command sees the cluster a moment later.
		c.Advance()
		mutated = string(before) != string(after)
	case "clear":
		return Result{Clear: true}
	case "help":
		out = helpText
	case "ls":
		names := sortedKeys(c.Files)
		if len(names) == 0 {
			out = "(no files yet — create one in the YAML editor tab)"
		} else {
			out = strings.Join(names, "  ")
		}
	case "cat":
		if len(tokens) < 2 {
			err = errf("usage: cat <file>")
		} else if f, ok := c.Files[tokens[1]]; ok {
			out = strings.TrimRight(f, "\n")
		} else {
			err = errf("cat: %s: No such file", tokens[1])
		}
	case "curl", "wget":
		// The learner's own machine, outside the cluster: only public DNS,
		// node IPs (NodePorts) and load balancer IPs are reachable.
		c.CommandCount++
		out, err = c.cmdCurl(tokens)
		c.Advance()
	case "minikube", "kind", "docker", "kubeadm":
		err = errf("%s is not available in this lab. This is a simulated cluster that is already running — use kubectl.", tokens[0])
	case "sudo", "rm", "ssh", "apt", "apt-get", "bash", "sh", "python", "python3", "openssl", "nslookup", "dig", "ping":
		err = errf("%s: command not available. This terminal only talks to the simulated cluster. To run a command inside a Pod, use: kubectl exec <pod> -- <command>", tokens[0])
	default:
		suggestion := ""
		if strings.HasPrefix(tokens[0], "kube") || strings.HasPrefix(tokens[0], "kub") {
			suggestion = "\nDid you mean: kubectl?"
		}
		err = errf("%s: command not found%s\nType 'help' to see what this simulated terminal supports.", tokens[0], suggestion)
	}
	if err != nil {
		msg := err.Error()
		if out != "" {
			msg = out + "\n" + msg
		}
		return Result{Output: truncate(msg), Error: true, Mutated: mutated}
	}
	return Result{Output: truncate(out), Mutated: mutated}
}

func truncate(s string) string {
	if len(s) > MaxOutputLength {
		return s[:MaxOutputLength] + "\n... output truncated"
	}
	return s
}

func (c *Cluster) nsFromArgs(a *Args) (string, error) {
	ns := a.Get("namespace")
	if ns == "" {
		ns = c.CurrentNamespace
	}
	return ns, nil
}

func (c *Cluster) requireNamespace(ns string) error {
	if !c.namespaceExists(ns) {
		return errf("Error from server (NotFound): namespaces %q not found", ns)
	}
	return nil
}

func (c *Cluster) kubectl(tokens []string) (string, error) {
	return c.kubectlAs(tokens, nil)
}

// kubectlAs runs kubectl as a given identity (nil: the learner, a cluster
// admin). --as switches identity, like impersonation in real kubectl.
func (c *Cluster) kubectlAs(tokens []string, actor *UserInfo) (string, error) {
	if len(tokens) == 0 {
		return kubectlUsage, nil
	}
	verb := tokens[0]
	a, err := ParseArgs(tokens[1:])
	if err != nil {
		return "", errf("error: %v", err)
	}
	if as := a.Get("as"); as != "" {
		if actor != nil {
			// Impersonating needs the "impersonate" verb, which Pods don't have.
			return "", forbidden(*actor, "impersonate", "users", "", as)
		}
		u := userFor(as, a.Flags["as-group"])
		actor = &u
	} else if a.Has("as-group") {
		return "", errf("error: requesting groups without impersonating a user (--as) is not allowed")
	}
	if verb == "auth" {
		return c.cmdAuth(a, actor)
	}
	if err := c.authorizeCommand(actor, verb, a); err != nil {
		return "", err
	}
	if a.Bools["help"] {
		if h, ok := verbHelp[verb]; ok {
			return h, nil
		}
		return kubectlUsage, nil
	}
	if a.Bools["watch"] {
		return "", errf("error: --watch is not supported in the simulator. The Cluster Explorer panel updates live — or re-run the command.")
	}
	switch verb {
	case "get":
		return c.cmdGet(a)
	case "describe":
		return c.cmdDescribe(a)
	case "logs":
		return c.cmdLogs(a)
	case "run":
		return c.cmdRun(a)
	case "create":
		return c.cmdCreate(a)
	case "apply":
		return c.cmdApply(a)
	case "delete":
		return c.cmdDelete(a)
	case "scale":
		return c.cmdScale(a)
	case "expose":
		return c.cmdExpose(a)
	case "set":
		return c.cmdSet(a)
	case "rollout":
		return c.cmdRollout(a)
	case "label":
		return c.cmdLabel(a, false)
	case "annotate":
		return c.cmdLabel(a, true)
	case "exec":
		return c.cmdExec(a)
	case "explain":
		return cmdExplain(a)
	case "api-resources":
		return apiResources, nil
	case "config":
		return c.cmdConfig(a)
	case "version":
		return fmt.Sprintf("Client Version: %s\nKustomize Version: v5.4.2\nServer Version: %s (kubelab simulator)", KubernetesVersion, KubernetesVersion), nil
	case "cluster-info":
		return "Kubernetes control plane is running at https://172.18.0.2:6443\nCoreDNS is running at https://172.18.0.2:6443/api/v1/namespaces/kube-system/services/kube-dns:dns/proxy\n\n(simulated cluster — no real API server is contacted)", nil
	case "top":
		return c.cmdTop(a)
	case "autoscale":
		return c.cmdAutoscale(a)
	case "cordon", "uncordon", "drain":
		return c.cmdCordon(verb, a)
	case "edit":
		return "", errf("error: interactive editing is not supported in the simulator.\nTip: open the YAML editor tab, write the manifest, save it, then run: kubectl apply -f <file>")
	case "port-forward", "proxy", "attach", "cp", "certificate", "taint", "patch", "replace", "wait", "debug", "kustomize", "plugin", "diff":
		return "", errf("error: 'kubectl %s' is not supported by this educational simulator yet.\nType 'help' to see supported commands.", verb)
	default:
		return "", errf("error: unknown command %q for \"kubectl\"\nRun 'kubectl --help' or type 'help' for usage.", verb)
	}
}

// ---------------------------------------------------------------- get

func (c *Cluster) cmdGet(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("You must specify the type of resource to get. Use \"kubectl api-resources\" for a complete list of supported resources.")
	}
	// "kubectl get pods,services"
	if strings.Contains(a.Pos[0], ",") && !strings.Contains(a.Pos[0], "/") {
		parts := []string{}
		for _, t := range strings.Split(a.Pos[0], ",") {
			sub := *a
			sub.Pos = append([]string{t}, a.Pos[1:]...)
			out, err := c.cmdGet(&sub)
			if err != nil {
				return "", err
			}
			parts = append(parts, out)
		}
		return strings.Join(parts, "\n\n"), nil
	}
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	ns, _ := c.nsFromArgs(a)
	all := a.Bools["all-namespaces"]
	output := a.Get("output")
	var sel []selectorReq
	if s := a.Get("selector"); s != "" {
		if sel, err = parseSelector(s); err != nil {
			return "", errf("error: %v", err)
		}
	}
	if res == "all" {
		sections := []string{}
		for _, r := range []string{"pods", "services", "deployments", "replicasets", "statefulsets", "horizontalpodautoscalers"} {
			out, _, err := c.listResource(r, ns, all, nil, output, a, sel, true)
			if err != nil {
				return "", err
			}
			if out != "" {
				sections = append(sections, out)
			}
		}
		if len(sections) == 0 {
			return c.noResources(ns, all), nil
		}
		return strings.Join(sections, "\n\n"), nil
	}
	out, _, err := c.listResource(res, ns, all, names, output, a, sel, false)
	return out, err
}

func (c *Cluster) noResources(ns string, all bool) string {
	if all {
		return "No resources found"
	}
	return fmt.Sprintf("No resources found in %s namespace.", ns)
}

type row struct {
	ns     string
	name   string
	cells  []string
	wide   []string
	labels map[string]string
	obj    map[string]any
}

func (c *Cluster) listResource(res, ns string, all bool, names []string, output string, a *Args, sel []selectorReq, prefixed bool) (string, int, error) {
	var headers, wideHeaders []string
	rows := []row{}
	nsFilter := ns
	if all {
		nsFilter = ""
	}
	if !clusterScoped[res] && !all {
		if err := c.requireNamespace(ns); err != nil && len(names) > 0 {
			return "", 0, err
		}
	}
	if clusterScoped[res] {
		all = false
	}
	switch res {
	case "persistentvolumeclaims", "persistentvolumes", "storageclasses":
		headers, wideHeaders, rows = c.storageRows(res, nsFilter)
	case "resourcequotas", "limitranges":
		headers, rows = c.admissionRows(res, nsFilter)
	case "horizontalpodautoscalers":
		headers, rows = c.hpaRows(nsFilter)
	case "ingresses", "ingressclasses":
		headers, rows = c.ingressRows(res, nsFilter)
	case "networkpolicies":
		headers, rows = c.netpolRows(nsFilter)
	case "serviceaccounts", "roles", "clusterroles", "rolebindings", "clusterrolebindings":
		headers, wideHeaders, rows = c.rbacRows(res, nsFilter)
	case "statefulsets":
		headers = []string{"NAME", "READY", "AGE"}
		wideHeaders = []string{"CONTAINERS", "IMAGES"}
		for _, s := range c.StatefulSetsIn(nsFilter) {
			ctrs, imgs := containerSummary(s.Spec.Template.Spec)
			rows = append(rows, row{s.Metadata.Namespace, s.Metadata.Name,
				[]string{s.Metadata.Name, fmt.Sprintf("%d/%d", s.Status.ReadyReplicas, s.Spec.Replicas), c.age(s.Metadata.CreationTimestamp)},
				[]string{ctrs, imgs}, s.Metadata.Labels, c.StatefulSetManifest(s)})
		}
	case "pods":
		headers = []string{"NAME", "READY", "STATUS", "RESTARTS", "AGE"}
		wideHeaders = []string{"IP", "NODE", "NOMINATED NODE", "READINESS GATES"}
		for _, p := range c.PodsIn(nsFilter) {
			r, t := podReadyCount(p)
			ip, node := orDefault(p.Status.PodIP, "<none>"), orDefault(p.Spec.NodeName, "<none>")
			rows = append(rows, row{p.Metadata.Namespace, p.Metadata.Name,
				[]string{p.Metadata.Name, fmt.Sprintf("%d/%d", r, t), PodDisplayStatus(p), fmt.Sprint(podRestarts(p)), c.age(p.Metadata.CreationTimestamp)},
				[]string{ip, node, "<none>", "<none>"}, p.Metadata.Labels, c.PodManifest(p)})
		}
	case "deployments":
		headers = []string{"NAME", "READY", "UP-TO-DATE", "AVAILABLE", "AGE"}
		wideHeaders = []string{"CONTAINERS", "IMAGES", "SELECTOR"}
		for _, d := range c.DeploymentsIn(nsFilter) {
			ctrs, imgs := containerSummary(d.Spec.Template.Spec)
			rows = append(rows, row{d.Metadata.Namespace, d.Metadata.Name,
				[]string{d.Metadata.Name, fmt.Sprintf("%d/%d", d.Status.ReadyReplicas, d.Spec.Replicas), fmt.Sprint(d.Status.UpdatedReplicas), fmt.Sprint(d.Status.AvailableReplicas), c.age(d.Metadata.CreationTimestamp)},
				[]string{ctrs, imgs, labelString(d.Spec.Selector.MatchLabels)}, d.Metadata.Labels, c.DeploymentManifest(d)})
		}
	case "replicasets":
		headers = []string{"NAME", "DESIRED", "CURRENT", "READY", "AGE"}
		wideHeaders = []string{"CONTAINERS", "IMAGES", "SELECTOR"}
		for _, rs := range c.ReplicaSetsIn(nsFilter) {
			if prefixed && rs.Spec.Replicas == 0 && rs.Status.Replicas == 0 {
				continue // kubectl get all hides scaled-down ReplicaSets? it does not, but keep output short
			}
			ctrs, imgs := containerSummary(rs.Spec.Template.Spec)
			rows = append(rows, row{rs.Metadata.Namespace, rs.Metadata.Name,
				[]string{rs.Metadata.Name, fmt.Sprint(rs.Spec.Replicas), fmt.Sprint(rs.Status.Replicas), fmt.Sprint(rs.Status.ReadyReplicas), c.age(rs.Metadata.CreationTimestamp)},
				[]string{ctrs, imgs, labelString(rs.Spec.Selector.MatchLabels)}, rs.Metadata.Labels, c.ReplicaSetManifest(rs)})
		}
	case "services":
		headers = []string{"NAME", "TYPE", "CLUSTER-IP", "EXTERNAL-IP", "PORT(S)", "AGE"}
		wideHeaders = []string{"SELECTOR"}
		for _, s := range c.ServicesIn(nsFilter) {
			ext := "<none>"
			if s.Spec.Type == "LoadBalancer" {
				ext = orDefault(s.ExternalIP, "<pending>")
			}
			rows = append(rows, row{s.Metadata.Namespace, s.Metadata.Name,
				[]string{s.Metadata.Name, s.Spec.Type, s.Spec.ClusterIP, ext, portsString(s), c.age(s.Metadata.CreationTimestamp)},
				[]string{labelString(s.Spec.Selector)}, s.Metadata.Labels, c.ServiceManifest(s)})
		}
	case "endpoints":
		headers = []string{"NAME", "ENDPOINTS", "AGE"}
		for _, s := range c.ServicesIn(nsFilter) {
			eps := []string{}
			for _, e := range c.Endpoints(s) {
				eps = append(eps, fmt.Sprintf("%s:%d", e.IP, e.Port))
			}
			if s.Metadata.Name == "kubernetes" {
				eps = []string{"172.18.0.2:6443"}
			}
			epStr := "<none>"
			if len(eps) > 0 {
				epStr = strings.Join(eps, ",")
			}
			rows = append(rows, row{s.Metadata.Namespace, s.Metadata.Name, []string{s.Metadata.Name, epStr, c.age(s.Metadata.CreationTimestamp)}, nil, s.Metadata.Labels, c.EndpointsManifest(s)})
		}
	case "configmaps":
		headers = []string{"NAME", "DATA", "AGE"}
		for _, cm := range c.ConfigMapsIn(nsFilter) {
			rows = append(rows, row{cm.Metadata.Namespace, cm.Metadata.Name, []string{cm.Metadata.Name, fmt.Sprint(len(cm.Data)), c.age(cm.Metadata.CreationTimestamp)}, nil, cm.Metadata.Labels, c.ConfigMapManifest(cm)})
		}
	case "secrets":
		headers = []string{"NAME", "TYPE", "DATA", "AGE"}
		for _, s := range c.SecretsIn(nsFilter) {
			rows = append(rows, row{s.Metadata.Namespace, s.Metadata.Name, []string{s.Metadata.Name, s.Type, fmt.Sprint(len(s.Data)), c.age(s.Metadata.CreationTimestamp)}, nil, s.Metadata.Labels, c.SecretManifest(s)})
		}
	case "namespaces":
		headers = []string{"NAME", "STATUS", "AGE"}
		for _, k := range sortedKeys(c.Namespaces) {
			n := c.Namespaces[k]
			rows = append(rows, row{"", n.Metadata.Name, []string{n.Metadata.Name, "Active", c.age(n.Metadata.CreationTimestamp)}, nil, c.namespaceLabels(n.Metadata.Name), c.NamespaceManifest(n)})
		}
		all = false
	case "nodes":
		headers = []string{"NAME", "STATUS", "ROLES", "AGE", "VERSION"}
		wideHeaders = []string{"INTERNAL-IP", "EXTERNAL-IP", "OS-IMAGE", "KERNEL-VERSION", "CONTAINER-RUNTIME"}
		for _, n := range c.Nodes {
			status := "Ready"
			if !n.Ready {
				status = "NotReady"
			}
			if !n.Schedulable && n.Roles != "control-plane" {
				status += ",SchedulingDisabled"
			}
			rows = append(rows, row{"", n.Name, []string{n.Name, status, n.Roles, c.age(n.CreationTime), n.Version},
				[]string{n.InternalIP, "<none>", "Debian GNU/Linux 12 (bookworm)", "6.8.0-kubelab", "containerd://1.7.22"}, n.Labels, c.NodeManifest(n)})
		}
		all = false
	case "events":
		headers = []string{"LAST SEEN", "TYPE", "REASON", "OBJECT", "MESSAGE"}
		evs := []Event{}
		for _, e := range c.Events {
			if nsFilter == "" || e.Namespace == nsFilter {
				evs = append(evs, e)
			}
		}
		for _, e := range evs {
			obj := strings.ToLower(e.Kind) + "/" + e.Name
			rows = append(rows, row{e.Namespace, e.Name, []string{c.age(e.Time), e.Type, e.Reason, obj, e.Message}, nil, nil, toPlain(e).(map[string]any)})
		}
	}

	// Filter by name and selector.
	if len(names) > 0 {
		filtered := []row{}
		for _, n := range names {
			found := false
			for _, r := range rows {
				if r.name == n && (all || r.ns == "" || r.ns == ns || res == "events") {
					filtered = append(filtered, r)
					found = true
					break
				}
			}
			if !found {
				return "", 0, notFound(res, n)
			}
		}
		rows = filtered
	}
	if sel != nil {
		filtered := []row{}
		for _, r := range rows {
			if selectorMatches(sel, r.labels) {
				filtered = append(filtered, r)
			}
		}
		rows = filtered
	}
	if fs := a.Get("field-selector"); fs != "" {
		var err error
		if rows, err = filterFields(res, rows, fs); err != nil {
			return "", 0, err
		}
	}
	if sb := a.Get("sort-by"); sb != "" {
		sortRows(res, rows, sb)
	}
	if len(rows) == 0 {
		if prefixed {
			return "", 0, nil
		}
		return c.noResources(ns, all), 0, nil
	}

	switch {
	case output == "yaml" || output == "json" || strings.HasPrefix(output, "jsonpath"):
		var obj any
		if len(rows) == 1 && len(names) == 1 {
			obj = rows[0].obj
		} else {
			items := []any{}
			for _, r := range rows {
				items = append(items, r.obj)
			}
			obj = map[string]any{"apiVersion": "v1", "kind": "List", "items": items}
		}
		if output == "yaml" {
			return toYAML(obj), len(rows), nil
		}
		if output == "json" {
			return toJSON(obj), len(rows), nil
		}
		expr := strings.TrimPrefix(strings.TrimPrefix(output, "jsonpath="), "jsonpath")
		s, err := jsonPath(expr, obj)
		return s, len(rows), err
	case output == "name":
		lines := []string{}
		for _, r := range rows {
			lines = append(lines, resourceRef(res, r.name))
		}
		return strings.Join(lines, "\n"), len(rows), nil
	case output == "" || output == "wide":
	default:
		return "", 0, errf("error: unable to match a printer suitable for the output format %q, allowed formats are: json,jsonpath,name,wide,yaml", output)
	}

	hdr := append([]string{}, headers...)
	if output == "wide" {
		hdr = append(hdr, wideHeaders...)
	}
	showNS := all && !clusterScoped[res]
	if showNS {
		hdr = append([]string{"NAMESPACE"}, hdr...)
	}
	if a.Bools["show-labels"] {
		hdr = append(hdr, "LABELS")
	}
	if prefixed {
		hdr[0+boolInt(showNS)] = "NAME"
	}
	out := [][]string{}
	for _, r := range rows {
		cells := append([]string{}, r.cells...)
		if prefixed {
			cells[0] = resourceRef(res, cells[0])
		}
		if output == "wide" {
			cells = append(cells, r.wide...)
		}
		if showNS {
			cells = append([]string{r.ns}, cells...)
		}
		if a.Bools["show-labels"] {
			cells = append(cells, labelString(r.labels))
		}
		out = append(out, cells)
	}
	return table(hdr, out, a.Bools["no-headers"]), len(rows), nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func containerSummary(s PodSpec) (string, string) {
	names, imgs := []string{}, []string{}
	for _, c := range s.Containers {
		names = append(names, c.Name)
		imgs = append(imgs, c.Image)
	}
	return strings.Join(names, ","), strings.Join(imgs, ",")
}

func portsString(s *Service) string {
	parts := []string{}
	for _, p := range s.Spec.Ports {
		proto := orDefault(p.Protocol, "TCP")
		if p.NodePort > 0 {
			parts = append(parts, fmt.Sprintf("%d:%d/%s", p.Port, p.NodePort, proto))
		} else {
			parts = append(parts, fmt.Sprintf("%d/%s", p.Port, proto))
		}
	}
	if len(parts) == 0 {
		return "<none>"
	}
	return strings.Join(parts, ",")
}

// ---------------------------------------------------------------- logs

func (c *Cluster) cmdLogs(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: expected 'logs (POD | TYPE/NAME) [CONTAINER_NAME]'.\nPOD or TYPE/NAME is a required argument for the logs command")
	}
	ns, _ := c.nsFromArgs(a)
	target := a.Pos[0]
	prefix := ""
	var p *Pod
	if t, name, ok := strings.Cut(target, "/"); ok {
		res := resourceAliases[strings.ToLower(t)]
		switch res {
		case "pods":
			p = c.Pod(ns, name)
		case "deployments":
			d := c.Deployment(ns, name)
			if d == nil {
				return "", notFound(res, name)
			}
			pods := c.podsForDeployment(d)
			if len(pods) == 0 {
				return "", errf("error: timed out waiting for the condition (no pods for deployment %s)", name)
			}
			p = pods[0]
			if len(pods) > 1 {
				prefix = fmt.Sprintf("Found %d pods, using pod/%s\n", len(pods), p.Metadata.Name)
			}
		case "statefulsets":
			s := c.StatefulSet(ns, name)
			if s == nil {
				return "", notFound(res, name)
			}
			pods := c.StatefulSetPods(s)
			if len(pods) == 0 {
				return "", errf("error: timed out waiting for the condition (no pods for statefulset %s)", name)
			}
			p = pods[0]
		default:
			return "", errf("error: cannot get logs for %s in the simulator; use a pod, deployment or statefulset", t)
		}
		if p == nil {
			return "", notFound("pods", name)
		}
	} else {
		p = c.Pod(ns, target)
		if p == nil {
			return "", notFound("pods", target)
		}
	}
	ctrName := a.Get("container")
	if ctrName == "" && len(a.Pos) > 1 {
		ctrName = a.Pos[1]
	}
	idx := 0
	if ctrName != "" {
		idx = -1
		for i, ct := range p.Spec.Containers {
			if ct.Name == ctrName {
				idx = i
			}
		}
		if idx < 0 {
			return "", errf("error: container %s is not valid for pod %s", ctrName, p.Metadata.Name)
		}
	} else if len(p.Spec.Containers) > 1 {
		prefix += fmt.Sprintf("Defaulted container %q out of: %s\n", p.Spec.Containers[0].Name, func() string { n, _ := containerSummary(p.Spec); return strings.ReplaceAll(n, ",", ", ") }())
	}
	ctr := &p.Spec.Containers[idx]
	cs := p.Status.ContainerStatuses[idx]
	if cs.State == "waiting" && cs.RestartCount == 0 && cs.Reason != "CrashLoopBackOff" {
		switch cs.Reason {
		case "ErrImagePull", "ImagePullBackOff":
			return "", errf("Error from server (BadRequest): container %q in pod %q is waiting to start: trying and failing to pull image", ctr.Name, p.Metadata.Name)
		default:
			return "", errf("Error from server (BadRequest): container %q in pod %q is waiting to start: %s", ctr.Name, p.Metadata.Name, orDefault(cs.Reason, "ContainerCreating"))
		}
	}
	info, _ := LookupImage(ctr.Image)
	var lines []string
	if a.Bools["previous"] {
		if cs.RestartCount == 0 {
			return "", errf("Error from server (BadRequest): previous terminated container %q in pod %q not found", ctr.Name, p.Metadata.Name)
		}
		lines = cs.PreviousLogs
		if len(lines) == 0 && info != nil {
			lines = c.containerLogs(p, idx, info)
		}
	} else if info != nil {
		lines = c.containerLogs(p, idx, info)
	}
	if n, _ := a.Int("tail", -1); n >= 0 && n < len(lines) {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimRight(prefix+strings.Join(lines, "\n"), "\n"), nil
}

// containerLogs is what the current instance of a container has written.
func (c *Cluster) containerLogs(p *Pod, idx int, info *ImageInfo) []string {
	ctr := &p.Spec.Containers[idx]
	cs := p.Status.ContainerStatuses[idx]
	lines := []string{}
	switch {
	case info.LogsFor != nil:
		lines = info.LogsFor(c, p, ctr)
	case info.Logs != nil:
		lines = info.Logs(p, ctr)
	}
	if cs.Message != "" && (cs.Reason == "CrashLoopBackOff" || cs.Reason == "Error") && cs.LastState != "OOMKilled" && !cs.ProbeLoop && !strings.Contains(cs.Message, "exited with code 0") && crashesOnStart(ctr) == "" {
		if info.LogsFor != nil && len(lines) > 1 {
			lines = lines[:1] // it never got past start-up
		}
		lines = append(lines, "FATAL: "+cs.Message, "exiting with status 1")
		if info.Repo == "postgres" {
			lines = []string{
				"Error: Database is uninitialized and superuser password is not specified.",
				"       You must specify POSTGRES_PASSWORD to a non-empty value for the",
				"       superuser. For example, \"-e POSTGRES_PASSWORD=password\" on \"docker run\".",
			}
		}
	}
	if info.StartupSeconds > 0 && cs.State == "running" && !containerUp(cs, info, c.Tick) && len(lines) > 1 {
		// A slow starter hasn't got past its first lines yet.
		lines = lines[:1]
	}
	return lines
}

func (c *Cluster) podsForDeployment(d *Deployment) []*Pod {
	out := []*Pod{}
	for _, rs := range c.ownedReplicaSets(d) {
		out = append(out, c.ownedPods(rs.Metadata.UID)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Metadata.Name < out[j].Metadata.Name })
	return out
}

// ---------------------------------------------------------------- config

func (c *Cluster) cmdConfig(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: expected a subcommand: current-context, get-contexts, set-context, view")
	}
	switch a.Pos[0] {
	case "current-context":
		return "kubelab", nil
	case "get-contexts":
		return table([]string{"CURRENT", "NAME", "CLUSTER", "AUTHINFO", "NAMESPACE"}, [][]string{{"*", "kubelab", "kubelab", "learner", c.CurrentNamespace}}, false), nil
	case "set-context":
		ns := a.Get("namespace")
		if !a.Bools["current"] && (len(a.Pos) < 2 || a.Pos[1] != "kubelab") {
			return "", errf("error: use 'kubectl config set-context --current --namespace=<name>'")
		}
		if ns == "" {
			return "Context \"kubelab\" modified.", nil
		}
		c.CurrentNamespace = ns
		warn := ""
		if !c.namespaceExists(ns) {
			warn = fmt.Sprintf("\nWarning: namespace %q does not exist yet. Create it with: kubectl create namespace %s", ns, ns)
		}
		return "Context \"kubelab\" modified." + warn, nil
	case "view":
		return fmt.Sprintf("apiVersion: v1\nclusters:\n- cluster:\n    server: https://172.18.0.2:6443\n  name: kubelab\ncontexts:\n- context:\n    cluster: kubelab\n    namespace: %s\n    user: learner\n  name: kubelab\ncurrent-context: kubelab\nkind: Config\nusers:\n- name: learner\n  user:\n    token: REDACTED", c.CurrentNamespace), nil
	case "use-context":
		if len(a.Pos) > 1 && a.Pos[1] == "kubelab" {
			return "Switched to context \"kubelab\".", nil
		}
		return "", errf("error: no context exists with that name. Only \"kubelab\" is available in the simulator.")
	}
	return "", errf("error: unknown config subcommand %q", a.Pos[0])
}

var errUnsupported = errors.New("unsupported")

// fieldValue reads a field-selector field from a rendered object.
func fieldValue(res string, obj map[string]any, field string) (string, bool) {
	if res == "events" {
		switch field {
		case "type", "reason", "message":
		case "involvedObject.name":
			field = "name"
		case "involvedObject.kind":
			field = "kind"
		case "involvedObject.namespace", "metadata.namespace":
			field = "namespace"
		default:
			return "", false
		}
		v, ok := obj[field]
		return fmt.Sprint(v), ok
	}
	allowed := map[string]bool{"metadata.name": true, "metadata.namespace": true}
	switch res {
	case "pods":
		allowed["status.phase"], allowed["spec.nodeName"], allowed["spec.restartPolicy"], allowed["spec.serviceAccountName"] = true, true, true, true
	case "secrets":
		allowed["type"] = true
	case "services":
		allowed["spec.type"], allowed["spec.clusterIP"] = true, true
	case "nodes":
		allowed["spec.unschedulable"] = true
	}
	if !allowed[field] {
		return "", false
	}
	var cur any = obj
	for _, part := range strings.Split(field, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", true
		}
		cur = m[part]
	}
	if cur == nil {
		if field == "spec.unschedulable" {
			return "false", true
		}
		return "", true
	}
	return fmt.Sprint(cur), true
}

func filterFields(res string, rows []row, fs string) ([]row, error) {
	type cond struct {
		field, value string
		neg          bool
	}
	conds := []cond{}
	for _, part := range strings.Split(fs, ",") {
		if k, v, ok := strings.Cut(part, "!="); ok {
			conds = append(conds, cond{strings.TrimSpace(k), strings.TrimSpace(v), true})
		} else if k, v, ok := strings.Cut(part, "=="); ok {
			conds = append(conds, cond{strings.TrimSpace(k), strings.TrimSpace(v), false})
		} else if k, v, ok := strings.Cut(part, "="); ok {
			conds = append(conds, cond{strings.TrimSpace(k), strings.TrimSpace(v), false})
		} else {
			return nil, errf("error: invalid field selector %q (expected field=value or field!=value)", part)
		}
	}
	out := []row{}
	for _, r := range rows {
		keep := true
		for _, cd := range conds {
			v, ok := fieldValue(res, r.obj, cd.field)
			if !ok {
				return nil, errf("Error from server (BadRequest): Unable to find %q that match label selector \"\", field selector %q: field label not supported: %s", res, fs, cd.field)
			}
			if (v == cd.value) == cd.neg {
				keep = false
			}
		}
		if keep {
			out = append(out, r)
		}
	}
	return out, nil
}

// sortRows implements --sort-by with a JSONPath such as .metadata.name.
func sortRows(res string, rows []row, expr string) {
	expr = strings.Trim(expr, "{}")
	if res == "events" {
		switch expr {
		case ".lastTimestamp", ".firstTimestamp", ".metadata.creationTimestamp", ".eventTime":
			expr = ".tick"
		case ".count":
		default:
			expr = "." + strings.TrimPrefix(strings.TrimPrefix(expr, ".involvedObject"), ".")
		}
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		v, err := jsonPath("{"+expr+"}", r.obj)
		if err == nil {
			keys[i] = v
		}
	}
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	less := func(a, b string) bool {
		fa, ea := strconv.ParseFloat(a, 64)
		fb, eb := strconv.ParseFloat(b, 64)
		if ea == nil && eb == nil {
			return fa < fb
		}
		return a < b
	}
	sort.SliceStable(idx, func(i, j int) bool { return less(keys[idx[i]], keys[idx[j]]) })
	sorted := make([]row, len(rows))
	for i, k := range idx {
		sorted[i] = rows[k]
	}
	copy(rows, sorted)
}
