package simulator

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
var dnsSubdomain = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
var fileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
var labelKey = regexp.MustCompile(`^([a-z0-9.-]+/)?[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`)
var labelValue = regexp.MustCompile(`^(([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?$`)

func validateName(kind, name string) error {
	if name == "" {
		return errf("error: resource name may not be empty")
	}
	if len(name) > 63 || !dnsSubdomain.MatchString(name) {
		return errf("The %s %q is invalid: metadata.name: Invalid value: %q: a lowercase RFC 1123 name must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character (e.g. 'my-name')", kind, name, name)
	}
	return nil
}

func validateLabels(labels map[string]string) error {
	for k, v := range labels {
		if !labelKey.MatchString(k) || len(k) > 253 {
			return errf("error: invalid label key %q", k)
		}
		if len(v) > 63 || !labelValue.MatchString(v) {
			return errf("error: invalid label value %q for key %q: must be 63 characters or less, alphanumeric, '-', '_' or '.'", v, k)
		}
	}
	return nil
}

func dryRun(a *Args) (bool, error) {
	v := a.Get("dry-run")
	switch v {
	case "":
		return false, nil
	case "client", "server", "none":
		return v != "none", nil
	}
	return false, errf("error: Invalid dry-run value (%s). Must be \"none\", \"server\", or \"client\".", v)
}

// emit prints the dry-run manifest or the standard "created" message.
func emit(a *Args, manifest map[string]any, ref, verb string, dry bool) (string, error) {
	switch a.Get("output") {
	case "yaml":
		return toYAML(manifest), nil
	case "json":
		return toJSON(manifest), nil
	case "name":
		return ref, nil
	case "":
	default:
		return "", errf("error: unsupported output format %q", a.Get("output"))
	}
	if dry {
		return ref + " " + verb + " (dry run)", nil
	}
	return ref + " " + verb, nil
}

// ---------------------------------------------------------------- run

func (c *Cluster) cmdRun(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: NAME is required for run\nUsage: kubectl run NAME --image=image [--port=port] [--labels=key=value] [--env=KEY=VALUE]")
	}
	name := a.Pos[0]
	image := a.Get("image")
	if image == "" {
		return "", errf("error: required flag(s) \"image\" not set")
	}
	if err := validateName("Pod", name); err != nil {
		return "", err
	}
	ns, _ := c.nsFromArgs(a)
	dry, err := dryRun(a)
	if err != nil {
		return "", err
	}
	if err := c.requireNamespace(ns); err != nil && !dry {
		return "", err
	}
	labels := map[string]string{"run": name}
	if l := a.Get("labels"); l != "" {
		if labels, err = parseKV(l); err != nil {
			return "", errf("error: %v", err)
		}
	}
	if err := validateLabels(labels); err != nil {
		return "", err
	}
	ctr := Container{Name: name, Image: image}
	if a.Has("port") {
		port, err := a.Int("port", 0)
		if err != nil {
			return "", errf("error: %v", err)
		}
		if port < 1 || port > 65535 {
			return "", errf("error: --port must be between 1 and 65535")
		}
		ctr.Ports = []ContainerPort{{ContainerPort: port}}
	}
	for _, e := range a.Flags["env"] {
		k, v, ok := strings.Cut(e, "=")
		if !ok || !envName.MatchString(k) {
			return "", errf("error: invalid env: %s (expected KEY=VALUE)", e)
		}
		ctr.Env = append(ctr.Env, EnvVar{Name: k, Value: v})
	}
	if len(a.Rest) > 0 {
		if a.Bools["command"] {
			ctr.Command = a.Rest
		} else {
			ctr.Args = a.Rest
		}
	}
	if r := a.Get("requests"); r != "" {
		m, err := parseResourceList(r)
		if err != nil {
			return "", err
		}
		ctr.Resources.Requests = m
	}
	if r := a.Get("limits"); r != "" {
		m, err := parseResourceList(r)
		if err != nil {
			return "", err
		}
		ctr.Resources.Limits = m
	}
	restart := orDefault(a.Get("restart"), "Always")
	if restart != "Always" && restart != "Never" && restart != "OnFailure" {
		return "", errf("error: invalid restart policy: %s (Always, OnFailure or Never)", restart)
	}
	p := &Pod{Metadata: c.newMeta(ns, name), Spec: PodSpec{Containers: []Container{ctr}, RestartPolicy: restart}}
	p.Metadata.Labels = labels
	if dry {
		return emit(a, c.PodManifest(p), "pod/"+name, "created", true)
	}
	if c.Pod(ns, name) != nil {
		return "", alreadyExists("pods", name)
	}
	if err := c.checkCapacity(); err != nil {
		return "", errf("error: %v", err)
	}
	if err := c.admitPod(p); err != nil {
		return "", errf("Error from server (Forbidden): %v", err)
	}
	c.initPodStatus(p)
	c.Pods[key(ns, name)] = p
	return emit(a, c.PodManifest(p), "pod/"+name, "created", false)
}

func parseResourceList(s string) (map[string]string, error) {
	m, err := parseKV(s)
	if err != nil {
		return nil, errf("error: %v", err)
	}
	for k, v := range m {
		if k != "cpu" && k != "memory" {
			return nil, errf("error: unsupported resource %q (the simulator supports cpu and memory)", k)
		}
		if !ValidQuantity(k, v) {
			return nil, errf("error: invalid quantity %q for %s (examples: cpu=250m, memory=128Mi)", v, k)
		}
	}
	return m, nil
}

// ---------------------------------------------------------------- create

func (c *Cluster) cmdCreate(a *Args) (string, error) {
	if a.Has("filename") {
		return c.applyFiles(a, "create")
	}
	if len(a.Pos) == 0 {
		return "", errf("error: must specify one of -f or a resource type: deployment, namespace, configmap, secret generic, service")
	}
	ns, _ := c.nsFromArgs(a)
	dry, err := dryRun(a)
	if err != nil {
		return "", err
	}
	sub := strings.ToLower(a.Pos[0])
	switch sub {
	case "deployment", "deploy":
		if len(a.Pos) < 2 {
			return "", errf("error: exactly one NAME is required, got 0")
		}
		name := a.Pos[1]
		images := a.Flags["image"]
		if len(images) == 0 {
			return "", errf("error: required flag(s) \"image\" not set")
		}
		if err := validateName("Deployment", name); err != nil {
			return "", err
		}
		replicas, err := a.Int("replicas", 1)
		if err != nil || replicas < 0 {
			return "", errf("error: --replicas must be a non-negative integer")
		}
		d := &Deployment{Metadata: c.newMeta(ns, name)}
		d.Metadata.Generation = 1
		d.Metadata.Labels = map[string]string{"app": name}
		d.Spec.Replicas = replicas
		d.Spec.Selector.MatchLabels = map[string]string{"app": name}
		d.Spec.Template.Metadata.Labels = map[string]string{"app": name}
		for _, img := range images {
			ctr := Container{Name: containerName(img), Image: img}
			if a.Has("port") {
				port, err := a.Int("port", 0)
				if err != nil {
					return "", errf("error: %v", err)
				}
				ctr.Ports = []ContainerPort{{ContainerPort: port}}
			}
			d.Spec.Template.Spec.Containers = append(d.Spec.Template.Spec.Containers, ctr)
		}
		d.Spec.Template.Spec.RestartPolicy = "Always"
		if dry {
			return emit(a, c.DeploymentManifest(d), "deployment.apps/"+name, "created", true)
		}
		if err := c.requireNamespace(ns); err != nil {
			return "", err
		}
		if c.Deployment(ns, name) != nil {
			return "", alreadyExists("deployments", name)
		}
		if err := c.checkCapacity(); err != nil {
			return "", errf("error: %v", err)
		}
		if err := c.admitCount(ns, "deployments", name); err != nil {
			return "", err
		}
		c.Deployments[key(ns, name)] = d
		return emit(a, c.DeploymentManifest(d), "deployment.apps/"+name, "created", false)
	case "namespace", "ns":
		if len(a.Pos) < 2 {
			return "", errf("error: exactly one NAME is required, got 0")
		}
		name := a.Pos[1]
		if len(name) > 63 || !dnsLabel.MatchString(name) {
			return "", errf("The Namespace %q is invalid: metadata.name: Invalid value: %q: a lowercase RFC 1123 label must consist of lower case alphanumeric characters or '-'", name, name)
		}
		n := &Namespace{Metadata: c.newMeta("", name)}
		if dry {
			return emit(a, c.NamespaceManifest(n), "namespace/"+name, "created", true)
		}
		if c.namespaceExists(name) {
			return "", alreadyExists("namespaces", name)
		}
		c.Namespaces[name] = n
		return emit(a, c.NamespaceManifest(n), "namespace/"+name, "created", false)
	case "configmap", "cm":
		if len(a.Pos) < 2 {
			return "", errf("error: exactly one NAME is required, got 0")
		}
		name := a.Pos[1]
		if err := validateName("ConfigMap", name); err != nil {
			return "", err
		}
		data, err := c.literalData(a)
		if err != nil {
			return "", err
		}
		cm := &ConfigMap{Metadata: c.newMeta(ns, name), Data: data}
		if dry {
			return emit(a, c.ConfigMapManifest(cm), "configmap/"+name, "created", true)
		}
		if err := c.requireNamespace(ns); err != nil {
			return "", err
		}
		if c.ConfigMap(ns, name) != nil {
			return "", alreadyExists("configmaps", name)
		}
		if err := c.admitCount(ns, "configmaps", name); err != nil {
			return "", err
		}
		c.ConfigMaps[key(ns, name)] = cm
		return emit(a, c.ConfigMapManifest(cm), "configmap/"+name, "created", false)
	case "secret":
		if len(a.Pos) < 3 || a.Pos[1] != "generic" {
			if len(a.Pos) >= 3 && a.Pos[1] == "tls" {
				return c.cmdCreateTLSSecret(a, ns, dry)
			}
			if len(a.Pos) >= 2 && a.Pos[1] == "docker-registry" {
				return "", errf("error: 'kubectl create secret docker-registry' is not supported by the simulator; the lab's registry needs no credentials")
			}
			return "", errf("error: usage: kubectl create secret generic NAME --from-literal=key=value")
		}
		name := a.Pos[2]
		if err := validateName("Secret", name); err != nil {
			return "", err
		}
		data, err := c.literalData(a)
		if err != nil {
			return "", err
		}
		s := &Secret{Metadata: c.newMeta(ns, name), Type: "Opaque", Data: data}
		if dry {
			return emit(a, c.SecretManifest(s), "secret/"+name, "created", true)
		}
		if err := c.requireNamespace(ns); err != nil {
			return "", err
		}
		if c.Secret(ns, name) != nil {
			return "", alreadyExists("secrets", name)
		}
		if err := c.admitCount(ns, "secrets", name); err != nil {
			return "", err
		}
		c.Secrets[key(ns, name)] = s
		return emit(a, c.SecretManifest(s), "secret/"+name, "created", false)
	case "service", "svc":
		if len(a.Pos) < 3 {
			return "", errf("error: usage: kubectl create service clusterip|nodeport|loadbalancer NAME --tcp=<port>:<targetPort>")
		}
		typ := map[string]string{"clusterip": "ClusterIP", "nodeport": "NodePort", "loadbalancer": "LoadBalancer"}[strings.ToLower(a.Pos[1])]
		if typ == "" {
			return "", errf("error: unknown service type %q", a.Pos[1])
		}
		name := a.Pos[2]
		if err := validateName("Service", name); err != nil {
			return "", err
		}
		tcp := a.Get("tcp")
		if tcp == "" {
			return "", errf("error: at least one --tcp=<port>:<targetPort> is required")
		}
		ps, ts, _ := strings.Cut(tcp, ":")
		port, err1 := strconv.Atoi(ps)
		target := port
		var err2 error
		if ts != "" {
			target, err2 = strconv.Atoi(ts)
		}
		if err1 != nil || err2 != nil {
			return "", errf("error: invalid --tcp value %q", tcp)
		}
		s := c.newService(ns, name, typ, map[string]string{"app": name}, port, target, "TCP")
		s.Metadata.Labels = map[string]string{"app": name}
		switch ip := a.Get("clusterip"); ip {
		case "":
		case "None":
			if typ != "ClusterIP" {
				return "", errf("error: --clusterip=None (a headless Service) requires 'create service clusterip'")
			}
			s.Spec.ClusterIP = "None"
		default:
			return "", errf("error: the simulator assigns cluster IPs itself; only --clusterip=None (headless) is supported")
		}
		if dry {
			return emit(a, c.ServiceManifest(s), "service/"+name, "created", true)
		}
		if c.Service(ns, name) != nil {
			return "", alreadyExists("services", name)
		}
		if err := c.admitCount(ns, "services", name); err != nil {
			return "", err
		}
		c.assignServiceIPs(s)
		c.Services[key(ns, name)] = s
		return emit(a, c.ServiceManifest(s), "service/"+name, "created", false)
	case "quota", "resourcequota":
		return c.cmdCreateQuota(a, ns, dry)
	case "ingress", "ing":
		return c.cmdCreateIngress(a, ns, dry)
	case "serviceaccount", "sa", "role", "clusterrole", "rolebinding", "clusterrolebinding", "token":
		return c.cmdCreateRBAC(sub, a, ns, dry)
	case "pod", "pods":
		return "", errf("error: 'kubectl create pod' does not exist. Use 'kubectl run NAME --image=IMAGE' or 'kubectl apply -f pod.yaml'")
	}
	return "", errf("error: unknown resource type %q for create. Supported: deployment, namespace, configmap, secret generic|tls, service, quota, ingress, serviceaccount, role, clusterrole, rolebinding, clusterrolebinding, token, or -f FILE", sub)
}

func (c *Cluster) literalData(a *Args) (map[string]string, error) {
	data := map[string]string{}
	for _, lit := range a.Flags["from-literal"] {
		k, v, ok := strings.Cut(lit, "=")
		if !ok || k == "" {
			return nil, errf("error: invalid literal source %s, expected key=value", lit)
		}
		if !envName.MatchString(k) {
			return nil, errf("error: %q is not a valid key name", k)
		}
		if _, dup := data[k]; dup {
			return nil, errf("error: cannot add key %q, another key by that name already exists", k)
		}
		data[k] = v
	}
	for _, f := range a.Flags["from-file"] {
		k, fname, ok := strings.Cut(f, "=")
		if !ok {
			fname, k = f, f
		}
		content, exists := c.Files[fname]
		if !exists {
			return nil, errf("error: error reading %s: no such file (files are created in the YAML editor tab)", fname)
		}
		data[k] = content
	}
	return data, nil
}

func (c *Cluster) newService(ns, name, typ string, selector map[string]string, port, target int, proto string) *Service {
	s := &Service{Metadata: c.newMeta(ns, name)}
	s.Spec.Type = typ
	s.Spec.Selector = selector
	s.Spec.Ports = []ServicePort{{Port: port, TargetPort: target, Protocol: orDefault(proto, "TCP")}}
	return s
}

func (c *Cluster) assignServiceIPs(s *Service) {
	if s.Spec.ClusterIP == "" {
		c.ServiceIPCounter++
		s.Spec.ClusterIP = fmt.Sprintf("10.96.%d.%d", c.ServiceIPCounter/250, c.ServiceIPCounter%250+1)
	}
	if s.Spec.Type == "NodePort" || s.Spec.Type == "LoadBalancer" {
		for i := range s.Spec.Ports {
			if s.Spec.Ports[i].NodePort == 0 {
				c.NodePortCounter++
				s.Spec.Ports[i].NodePort = c.NodePortCounter + 80
			}
		}
	}
	if s.Spec.Type == "LoadBalancer" && s.ExternalIP == "" {
		s.ExternalIP = fmt.Sprintf("203.0.113.%d", c.ServiceIPCounter%250+10)
	}
}

// ---------------------------------------------------------------- delete

func (c *Cluster) cmdDelete(a *Args) (string, error) {
	if a.Has("filename") {
		return c.deleteFiles(a)
	}
	ns, _ := c.nsFromArgs(a)
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	if res == "all" && !a.Bools["all"] {
		return "", errf("error: 'kubectl delete all' requires --all in the simulator (it deletes every pod, service, deployment and replicaset in the namespace)")
	}
	if a.Bools["all"] || a.Get("selector") != "" {
		var sel []selectorReq
		if s := a.Get("selector"); s != "" {
			if sel, err = parseSelector(s); err != nil {
				return "", errf("error: %v", err)
			}
		}
		types := []string{res}
		if res == "all" {
			types = []string{"deployments", "replicasets", "statefulsets", "services", "pods"}
		}
		lines := []string{}
		for _, t := range types {
			for _, n := range c.namesOf(t, ns) {
				if sel != nil && !selectorMatches(sel, c.labelsOf(t, ns, n)) {
					continue
				}
				if t == "services" && n == "kubernetes" {
					continue
				}
				if t == "pods" && c.Pod(ns, n) == nil {
					continue // removed by a cascading delete
				}
				if msg, err := c.deleteOne(t, ns, n); err == nil {
					lines = append(lines, msg)
				}
			}
		}
		if len(lines) == 0 {
			return c.noResources(ns, false), nil
		}
		return strings.Join(lines, "\n"), nil
	}
	if len(names) == 0 {
		return "", errf("error: resource(s) were provided, but no name was specified")
	}
	lines := []string{}
	for _, n := range names {
		msg, err := c.deleteOne(res, ns, n)
		if err != nil {
			if len(lines) > 0 {
				return strings.Join(lines, "\n"), err
			}
			return "", err
		}
		lines = append(lines, msg)
	}
	return strings.Join(lines, "\n"), nil
}

func (c *Cluster) namesOf(res, ns string) []string {
	out := []string{}
	switch res {
	case "pods":
		for _, p := range c.PodsIn(ns) {
			out = append(out, p.Metadata.Name)
		}
	case "deployments":
		for _, d := range c.DeploymentsIn(ns) {
			out = append(out, d.Metadata.Name)
		}
	case "replicasets":
		for _, r := range c.ReplicaSetsIn(ns) {
			out = append(out, r.Metadata.Name)
		}
	case "services":
		for _, s := range c.ServicesIn(ns) {
			out = append(out, s.Metadata.Name)
		}
	case "configmaps":
		for _, s := range c.ConfigMapsIn(ns) {
			out = append(out, s.Metadata.Name)
		}
	case "secrets":
		for _, s := range c.SecretsIn(ns) {
			out = append(out, s.Metadata.Name)
		}
	case "statefulsets":
		for _, s := range c.StatefulSetsIn(ns) {
			out = append(out, s.Metadata.Name)
		}
	case "persistentvolumeclaims":
		for _, s := range c.PVCsIn(ns) {
			out = append(out, s.Metadata.Name)
		}
	case "persistentvolumes":
		for _, s := range c.PVList() {
			out = append(out, s.Metadata.Name)
		}
	case "storageclasses":
		for _, s := range c.StorageClassList() {
			out = append(out, s.Metadata.Name)
		}
	case "resourcequotas":
		for _, q := range c.QuotasIn(ns) {
			out = append(out, q.Metadata.Name)
		}
	case "limitranges":
		for _, l := range c.LimitRangesIn(ns) {
			out = append(out, l.Metadata.Name)
		}
	case "horizontalpodautoscalers":
		for _, h := range c.HPAsIn(ns) {
			out = append(out, h.Metadata.Name)
		}
	case "ingresses":
		for _, i := range c.IngressesIn(ns) {
			out = append(out, i.Metadata.Name)
		}
	case "ingressclasses":
		for _, i := range c.IngressClassList() {
			out = append(out, i.Metadata.Name)
		}
	case "networkpolicies":
		for _, n := range c.NetworkPoliciesIn(ns) {
			out = append(out, n.Metadata.Name)
		}
	case "serviceaccounts":
		for _, sa := range c.ServiceAccountsIn(ns) {
			out = append(out, sa.Metadata.Name)
		}
	case "roles":
		for _, r := range c.RolesIn(ns) {
			out = append(out, r.Metadata.Name)
		}
	case "rolebindings":
		for _, r := range c.RoleBindingsIn(ns) {
			out = append(out, r.Metadata.Name)
		}
	case "clusterroles":
		for _, r := range c.ClusterRoleList() {
			out = append(out, r.Metadata.Name)
		}
	case "clusterrolebindings":
		for _, r := range c.ClusterRoleBindingList() {
			out = append(out, r.Metadata.Name)
		}
	}
	return out
}

func (c *Cluster) labelsOf(res, ns, name string) map[string]string {
	if m := c.metaOf(res, ns, name); m != nil {
		return m.Labels
	}
	return nil
}

func (c *Cluster) metaOf(res, ns, name string) *ObjectMeta {
	switch res {
	case "pods":
		if p := c.Pod(ns, name); p != nil {
			return &p.Metadata
		}
	case "deployments":
		if d := c.Deployment(ns, name); d != nil {
			return &d.Metadata
		}
	case "replicasets":
		if r := c.ReplicaSets[key(ns, name)]; r != nil {
			return &r.Metadata
		}
	case "services":
		if s := c.Service(ns, name); s != nil {
			return &s.Metadata
		}
	case "configmaps":
		if s := c.ConfigMap(ns, name); s != nil {
			return &s.Metadata
		}
	case "secrets":
		if s := c.Secret(ns, name); s != nil {
			return &s.Metadata
		}
	case "namespaces":
		if n := c.Namespaces[name]; n != nil {
			return &n.Metadata
		}
	case "statefulsets":
		if s := c.StatefulSet(ns, name); s != nil {
			return &s.Metadata
		}
	case "persistentvolumeclaims":
		if s := c.PVC(ns, name); s != nil {
			return &s.Metadata
		}
	case "persistentvolumes":
		if s := c.PV(name); s != nil {
			return &s.Metadata
		}
	case "storageclasses":
		if s := c.StorageClass(name); s != nil {
			return &s.Metadata
		}
	case "resourcequotas":
		if q := c.Quota(ns, name); q != nil {
			return &q.Metadata
		}
	case "limitranges":
		if l := c.LimitRange(ns, name); l != nil {
			return &l.Metadata
		}
	case "horizontalpodautoscalers":
		if h := c.HPA(ns, name); h != nil {
			return &h.Metadata
		}
	case "ingresses":
		if i := c.Ingress(ns, name); i != nil {
			return &i.Metadata
		}
	case "ingressclasses":
		if i := c.IngressClasses[name]; i != nil {
			return &i.Metadata
		}
	case "networkpolicies":
		if n := c.NetworkPolicy(ns, name); n != nil {
			return &n.Metadata
		}
	case "serviceaccounts":
		if sa := c.ServiceAccounts[key(ns, name)]; sa != nil {
			return &sa.Metadata
		}
		if sa := c.ServiceAccount(ns, name); sa != nil {
			// The implicit default account: materialise it so labels stick.
			c.ServiceAccounts[key(ns, name)] = sa
			return &sa.Metadata
		}
	case "roles":
		if r := c.Role(ns, name); r != nil {
			return &r.Metadata
		}
	case "rolebindings":
		if r := c.RoleBinding(ns, name); r != nil {
			return &r.Metadata
		}
	case "clusterroles":
		if r := c.ClusterRoles[name]; r != nil {
			return &r.Metadata
		}
	case "clusterrolebindings":
		if r := c.ClusterRoleBindings[name]; r != nil {
			return &r.Metadata
		}
	}
	return nil
}

func (c *Cluster) deleteOne(res, ns, name string) (string, error) {
	ref := resourceRef(res, name)
	switch res {
	case "pods":
		p := c.Pod(ns, name)
		if p == nil {
			return "", notFound(res, name)
		}
		delete(c.Pods, key(ns, name))
		c.event(ns, "Normal", "Killing", "Pod", name, "Stopping container "+p.Spec.Containers[0].Name)
	case "deployments":
		d := c.Deployment(ns, name)
		if d == nil {
			return "", notFound(res, name)
		}
		for _, rs := range c.ownedReplicaSets(d) {
			c.deleteReplicaSet(rs)
		}
		delete(c.Deployments, key(ns, name))
	case "replicasets":
		rs := c.ReplicaSets[key(ns, name)]
		if rs == nil {
			return "", notFound(res, name)
		}
		c.deleteReplicaSet(rs)
	case "services":
		if c.Service(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.Services, key(ns, name))
	case "configmaps":
		if c.ConfigMap(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.ConfigMaps, key(ns, name))
	case "secrets":
		if c.Secret(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.Secrets, key(ns, name))
	case "statefulsets":
		s := c.StatefulSet(ns, name)
		if s == nil {
			return "", notFound(res, name)
		}
		c.deleteStatefulSet(s)
	case "persistentvolumeclaims":
		if err := c.deleteClaim(ns, name); err != nil {
			return "", err
		}
	case "persistentvolumes":
		if err := c.deleteVolume(name); err != nil {
			return "", err
		}
	case "storageclasses":
		if c.StorageClass(name) == nil {
			return "", notFound(res, name)
		}
		delete(c.StorageClasses, name)
	case "resourcequotas":
		if c.Quota(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.ResourceQuotas, key(ns, name))
	case "limitranges":
		if c.LimitRange(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.LimitRanges, key(ns, name))
	case "horizontalpodautoscalers":
		if c.HPA(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.HPAs, key(ns, name))
	case "ingresses":
		if c.Ingress(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.Ingresses, key(ns, name))
	case "ingressclasses":
		if c.IngressClasses[name] == nil {
			return "", notFound(res, name)
		}
		delete(c.IngressClasses, name)
	case "networkpolicies":
		if c.NetworkPolicy(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.NetworkPolicies, key(ns, name))
	case "serviceaccounts":
		if c.ServiceAccount(ns, name) == nil {
			return "", notFound(res, name)
		}
		// Deleting "default" works, but the controller recreates it at once.
		delete(c.ServiceAccounts, key(ns, name))
	case "roles":
		if c.Role(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.Roles, key(ns, name))
	case "rolebindings":
		if c.RoleBinding(ns, name) == nil {
			return "", notFound(res, name)
		}
		delete(c.RoleBindings, key(ns, name))
	case "clusterroles", "clusterrolebindings":
		var meta *ObjectMeta
		if res == "clusterroles" && c.ClusterRoles[name] != nil {
			meta = &c.ClusterRoles[name].Metadata
		}
		if res == "clusterrolebindings" && c.ClusterRoleBindings[name] != nil {
			meta = &c.ClusterRoleBindings[name].Metadata
		}
		if meta == nil {
			return "", notFound(res, name)
		}
		if isBuiltin(*meta) {
			return "", errf("Error from server (Forbidden): %s %q is a default object of the cluster and can't be deleted in the lab", res, name)
		}
		if res == "clusterroles" {
			delete(c.ClusterRoles, name)
		} else {
			delete(c.ClusterRoleBindings, name)
		}
	case "namespaces":
		if !c.namespaceExists(name) {
			return "", notFound(res, name)
		}
		switch name {
		case "default", "kube-system", "kube-public", "kube-node-lease":
			return "", errf("Error from server (Forbidden): namespaces %q is forbidden: this namespace may not be deleted", name)
		}
		for k, v := range c.Pods {
			if v.Metadata.Namespace == name {
				delete(c.Pods, k)
			}
		}
		for k, v := range c.Deployments {
			if v.Metadata.Namespace == name {
				delete(c.Deployments, k)
			}
		}
		for k, v := range c.ReplicaSets {
			if v.Metadata.Namespace == name {
				delete(c.ReplicaSets, k)
			}
		}
		for k, v := range c.Services {
			if v.Metadata.Namespace == name {
				delete(c.Services, k)
			}
		}
		for k, v := range c.ConfigMaps {
			if v.Metadata.Namespace == name {
				delete(c.ConfigMaps, k)
			}
		}
		for k, v := range c.Secrets {
			if v.Metadata.Namespace == name {
				delete(c.Secrets, k)
			}
		}
		for k, v := range c.StatefulSets {
			if v.Metadata.Namespace == name {
				delete(c.StatefulSets, k)
			}
		}
		for k, v := range c.PersistentVolumeClaims {
			if v.Metadata.Namespace == name {
				delete(c.PersistentVolumeClaims, k)
			}
		}
		for k, v := range c.ResourceQuotas {
			if v.Metadata.Namespace == name {
				delete(c.ResourceQuotas, k)
			}
		}
		for k, v := range c.LimitRanges {
			if v.Metadata.Namespace == name {
				delete(c.LimitRanges, k)
			}
		}
		for k, v := range c.HPAs {
			if v.Metadata.Namespace == name {
				delete(c.HPAs, k)
			}
		}
		for k, v := range c.Ingresses {
			if v.Metadata.Namespace == name {
				delete(c.Ingresses, k)
			}
		}
		for k, v := range c.NetworkPolicies {
			if v.Metadata.Namespace == name {
				delete(c.NetworkPolicies, k)
			}
		}
		for k, v := range c.ServiceAccounts {
			if v.Metadata.Namespace == name {
				delete(c.ServiceAccounts, k)
			}
		}
		for k, v := range c.Roles {
			if v.Metadata.Namespace == name {
				delete(c.Roles, k)
			}
		}
		for k, v := range c.RoleBindings {
			if v.Metadata.Namespace == name {
				delete(c.RoleBindings, k)
			}
		}
		for k, v := range c.HelmReleases {
			if v.Namespace == name {
				delete(c.HelmReleases, k)
			}
		}
		delete(c.Namespaces, name)
		if c.CurrentNamespace == name {
			c.CurrentNamespace = "default"
		}
	case "nodes":
		return "", errf("Error from server (Forbidden): deleting nodes is disabled in the simulated lab")
	default:
		return "", errf("error: deleting %s is not supported", res)
	}
	return fmt.Sprintf("%s deleted", ref), nil
}

func (c *Cluster) deleteReplicaSet(rs *ReplicaSet) {
	for _, p := range c.ownedPods(rs.Metadata.UID) {
		delete(c.Pods, key(p.Metadata.Namespace, p.Metadata.Name))
	}
	delete(c.ReplicaSets, key(rs.Metadata.Namespace, rs.Metadata.Name))
}

// ---------------------------------------------------------------- scale

func (c *Cluster) cmdScale(a *Args) (string, error) {
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errf("error: resource(s) were provided, but no name was specified")
	}
	if !a.Has("replicas") {
		return "", errf("error: required flag(s) \"replicas\" not set")
	}
	n, err := a.Int("replicas", 0)
	if err != nil {
		return "", errf("error: %v", err)
	}
	if n < 0 {
		return "", errf("error: The Deployment %q is invalid: spec.replicas: Invalid value: %d: must be greater than or equal to 0", names[0], n)
	}
	if n > 20 {
		return "", errf("error: the simulated lab allows at most 20 replicas per workload")
	}
	ns, _ := c.nsFromArgs(a)
	lines := []string{}
	for _, name := range names {
		switch res {
		case "deployments":
			d := c.Deployment(ns, name)
			if d == nil {
				return "", notFound(res, name)
			}
			d.Spec.Replicas = n
		case "replicasets":
			rs := c.ReplicaSets[key(ns, name)]
			if rs == nil {
				return "", notFound(res, name)
			}
			rs.Spec.Replicas = n // a Deployment-owned RS will be scaled back by its controller
		case "statefulsets":
			s := c.StatefulSet(ns, name)
			if s == nil {
				return "", notFound(res, name)
			}
			s.Spec.Replicas = n
		default:
			return "", errf("error: cannot scale %s; scalable resources are deployments, replicasets and statefulsets", res)
		}
		lines = append(lines, resourceRef(res, name)+" scaled")
	}
	return strings.Join(lines, "\n"), nil
}

// ---------------------------------------------------------------- expose

func (c *Cluster) cmdExpose(a *Args) (string, error) {
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	if len(names) != 1 {
		return "", errf("error: exactly one resource name is required")
	}
	ns, _ := c.nsFromArgs(a)
	name := names[0]
	var selector map[string]string
	var spec PodSpec
	switch res {
	case "deployments":
		d := c.Deployment(ns, name)
		if d == nil {
			return "", notFound(res, name)
		}
		selector, spec = copyMap(d.Spec.Selector.MatchLabels), d.Spec.Template.Spec
	case "pods":
		p := c.Pod(ns, name)
		if p == nil {
			return "", notFound(res, name)
		}
		selector, spec = copyMap(p.Metadata.Labels), p.Spec
		if len(selector) == 0 {
			return "", errf("error: the pod has no labels and cannot be exposed")
		}
	case "replicasets":
		rs := c.ReplicaSets[key(ns, name)]
		if rs == nil {
			return "", notFound(res, name)
		}
		selector, spec = copyMap(rs.Spec.Selector.MatchLabels), rs.Spec.Template.Spec
	case "services":
		s := c.Service(ns, name)
		if s == nil {
			return "", notFound(res, name)
		}
		selector = copyMap(s.Spec.Selector)
	default:
		return "", errf("error: cannot expose a %s", kindOf[res])
	}
	port, err := a.Int("port", 0)
	if err != nil {
		return "", errf("error: %v", err)
	}
	if port == 0 {
		for _, ctr := range spec.Containers {
			if len(ctr.Ports) > 0 {
				port = ctr.Ports[0].ContainerPort
				break
			}
		}
	}
	if port == 0 {
		return "", errf("error: couldn't find port via --port flag or introspection\nSee 'kubectl expose -h' for help and examples")
	}
	target := port
	if a.Has("target-port") {
		if target, err = a.Int("target-port", port); err != nil {
			return "", errf("error: --target-port must be a number in the simulator")
		}
	}
	typ := orDefault(a.Get("type"), "ClusterIP")
	switch strings.ToLower(typ) {
	case "clusterip":
		typ = "ClusterIP"
	case "nodeport":
		typ = "NodePort"
	case "loadbalancer":
		typ = "LoadBalancer"
	default:
		return "", errf("error: invalid service type %q: must be ClusterIP, NodePort or LoadBalancer", typ)
	}
	svcName := orDefault(a.Get("name"), name)
	if err := validateName("Service", svcName); err != nil {
		return "", err
	}
	s := c.newService(ns, svcName, typ, selector, port, target, a.Get("protocol"))
	s.Metadata.Labels = copyMap(selector)
	dry, err := dryRun(a)
	if err != nil {
		return "", err
	}
	if dry {
		return emit(a, c.ServiceManifest(s), "service/"+svcName, "exposed", true)
	}
	if c.Service(ns, svcName) != nil {
		return "", alreadyExists("services", svcName)
	}
	if err := c.admitCount(ns, "services", svcName); err != nil {
		return "", err
	}
	c.assignServiceIPs(s)
	c.Services[key(ns, svcName)] = s
	return emit(a, c.ServiceManifest(s), "service/"+svcName, "exposed", false)
}

// ---------------------------------------------------------------- set

func (c *Cluster) targetDeployment(a *Args, pos []string) (*Deployment, []string, error) {
	res, names, err := splitTypeName(pos)
	if err != nil {
		return nil, nil, err
	}
	if res != "deployments" {
		return nil, nil, errf("error: the simulator supports 'set' on deployments only (got %s)", res)
	}
	if len(names) == 0 {
		return nil, nil, errf("error: you must specify a deployment name, e.g. deployment/web")
	}
	ns, _ := c.nsFromArgs(a)
	d := c.Deployment(ns, names[0])
	if d == nil {
		return nil, nil, notFound(res, names[0])
	}
	rest := names[1:]
	if strings.Contains(pos[0], "/") {
		rest = pos[1:]
	} else if len(pos) > 2 {
		rest = pos[2:]
	} else {
		rest = nil
	}
	return d, rest, nil
}

func (c *Cluster) bumpTemplate(d *Deployment, cause string) {
	d.Metadata.Generation++
	if d.Metadata.Annotations == nil {
		d.Metadata.Annotations = map[string]string{}
	}
	if cause != "" {
		d.Metadata.Annotations["kubernetes.io/change-cause"] = cause
	}
}

func (c *Cluster) cmdSet(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: expected 'set image', 'set env', 'set resources' or 'set serviceaccount'")
	}
	switch a.Pos[0] {
	case "image":
		d, pairs, err := c.targetDeployment(a, a.Pos[1:])
		if err != nil {
			return "", err
		}
		if len(pairs) == 0 {
			return "", errf("error: at least one image update is required, e.g. kubectl set image deployment/web nginx=nginx:1.27")
		}
		changed := false
		for _, pair := range pairs {
			ctrName, img, ok := strings.Cut(pair, "=")
			if !ok || img == "" {
				return "", errf("error: invalid image update %q, expected CONTAINER=IMAGE", pair)
			}
			found := false
			for i := range d.Spec.Template.Spec.Containers {
				ct := &d.Spec.Template.Spec.Containers[i]
				if ct.Name == ctrName || ctrName == "*" {
					found = true
					if ct.Image != img {
						ct.Image = img
						changed = true
					}
				}
			}
			if !found {
				names, _ := containerSummary(d.Spec.Template.Spec)
				return "", errf("error: unable to find container named %q (containers in this deployment: %s)", ctrName, names)
			}
		}
		if changed {
			c.bumpTemplate(d, "kubectl set image "+strings.Join(pairs, " "))
			return "deployment.apps/" + d.Metadata.Name + " image updated", nil
		}
		return "deployment.apps/" + d.Metadata.Name + " image unchanged", nil
	case "env":
		d, pairs, err := c.targetDeployment(a, a.Pos[1:])
		if err != nil {
			return "", err
		}
		ctrs := d.Spec.Template.Spec.Containers
		for i := range ctrs {
			if cn := a.Get("container"); cn != "" && ctrs[i].Name != cn {
				continue
			}
			if from := a.Get("from"); from != "" {
				t, n, ok := strings.Cut(from, "/")
				switch {
				case ok && resourceAliases[t] == "configmaps":
					if c.ConfigMap(d.Metadata.Namespace, n) == nil {
						return "", notFound("configmaps", n)
					}
					ctrs[i].EnvFrom = append(ctrs[i].EnvFrom, EnvFromSource{ConfigMapRef: &NameRef{Name: n}})
				case ok && resourceAliases[t] == "secrets":
					if c.Secret(d.Metadata.Namespace, n) == nil {
						return "", notFound("secrets", n)
					}
					ctrs[i].EnvFrom = append(ctrs[i].EnvFrom, EnvFromSource{SecretRef: &NameRef{Name: n}})
				default:
					return "", errf("error: --from must be configmap/NAME or secret/NAME")
				}
			}
			for _, p := range pairs {
				if strings.HasSuffix(p, "-") && !strings.Contains(p, "=") {
					name := strings.TrimSuffix(p, "-")
					kept := ctrs[i].Env[:0]
					for _, e := range ctrs[i].Env {
						if e.Name != name {
							kept = append(kept, e)
						}
					}
					ctrs[i].Env = kept
					continue
				}
				k, v, ok := strings.Cut(p, "=")
				if !ok || !envName.MatchString(k) {
					return "", errf("error: invalid env %q, expected KEY=VALUE or KEY-", p)
				}
				replaced := false
				for j := range ctrs[i].Env {
					if ctrs[i].Env[j].Name == k {
						ctrs[i].Env[j] = EnvVar{Name: k, Value: v}
						replaced = true
					}
				}
				if !replaced {
					ctrs[i].Env = append(ctrs[i].Env, EnvVar{Name: k, Value: v})
				}
			}
		}
		if len(pairs) == 0 && a.Get("from") == "" {
			return "", errf("error: at least one environment variable or --from is required")
		}
		c.bumpTemplate(d, "")
		return "deployment.apps/" + d.Metadata.Name + " env updated", nil
	case "serviceaccount", "sa":
		d, rest, err := c.targetDeployment(a, a.Pos[1:])
		if err != nil {
			return "", err
		}
		if len(rest) != 1 {
			return "", errf("error: usage: kubectl set serviceaccount deployment/NAME SERVICEACCOUNT")
		}
		sa := rest[0]
		if c.ServiceAccount(d.Metadata.Namespace, sa) == nil {
			return "", errf("Error from server (NotFound): serviceaccounts %q not found", sa)
		}
		if d.Spec.Template.Spec.ServiceAccountName == sa {
			return "deployment.apps/" + d.Metadata.Name + " serviceaccount unchanged", nil
		}
		d.Spec.Template.Spec.ServiceAccountName = sa
		c.bumpTemplate(d, "")
		return "deployment.apps/" + d.Metadata.Name + " serviceaccount updated", nil
	case "resources":
		d, _, err := c.targetDeployment(a, a.Pos[1:])
		if err != nil {
			return "", err
		}
		var req, lim map[string]string
		if v := a.Get("requests"); v != "" {
			if req, err = parseResourceList(v); err != nil {
				return "", err
			}
		}
		if v := a.Get("limits"); v != "" {
			if lim, err = parseResourceList(v); err != nil {
				return "", err
			}
		}
		if req == nil && lim == nil {
			return "", errf("error: you must specify --requests and/or --limits, e.g. --requests=cpu=100m,memory=128Mi")
		}
		for i := range d.Spec.Template.Spec.Containers {
			ct := &d.Spec.Template.Spec.Containers[i]
			if cn := a.Get("container"); cn != "" && ct.Name != cn {
				continue
			}
			if req != nil {
				if ct.Resources.Requests == nil {
					ct.Resources.Requests = map[string]string{}
				}
				for k, v := range req {
					ct.Resources.Requests[k] = v
				}
			}
			if lim != nil {
				if ct.Resources.Limits == nil {
					ct.Resources.Limits = map[string]string{}
				}
				for k, v := range lim {
					ct.Resources.Limits[k] = v
				}
			}
			if err := checkRequestsWithinLimits(ct); err != nil {
				return "", err
			}
		}
		c.bumpTemplate(d, "")
		return "deployment.apps/" + d.Metadata.Name + " resource requirements updated", nil
	}
	return "", errf("error: unknown 'set' subcommand %q (supported: image, env, resources)", a.Pos[0])
}

func checkRequestsWithinLimits(ct *Container) error {
	if l, ok := ct.Resources.Limits["cpu"]; ok {
		if r, ok := ct.Resources.Requests["cpu"]; ok && parseCPU(r) > parseCPU(l) {
			return errf("error: spec.containers[].resources.requests: Invalid value: %q: must be less than or equal to cpu limit of %s", r, l)
		}
	}
	if l, ok := ct.Resources.Limits["memory"]; ok {
		if r, ok := ct.Resources.Requests["memory"]; ok && parseMemory(r) > parseMemory(l) {
			return errf("error: spec.containers[].resources.requests: Invalid value: %q: must be less than or equal to memory limit of %s", r, l)
		}
	}
	return nil
}

// ---------------------------------------------------------------- rollout

func (c *Cluster) cmdRollout(a *Args) (string, error) {
	if len(a.Pos) < 2 {
		return "", errf("error: usage: kubectl rollout status|history|undo|restart deployment/NAME")
	}
	sub := a.Pos[0]
	if res, names, err := splitTypeName(a.Pos[1:]); err == nil && res == "statefulsets" {
		if len(names) == 0 {
			return "", errf("error: you must specify a statefulset name, e.g. statefulset/web")
		}
		ns, _ := c.nsFromArgs(a)
		s := c.StatefulSet(ns, names[0])
		if s == nil {
			return "", notFound(res, names[0])
		}
		return c.rolloutStatefulSet(sub, s)
	}
	d, _, err := c.targetDeployment(a, a.Pos[1:])
	if err != nil {
		return "", err
	}
	name := d.Metadata.Name
	switch sub {
	case "status":
		lines := []string{}
		last := ""
		for i := 0; i < 10; i++ {
			c.Reconcile()
			if !c.rolloutInProgress(d) {
				lines = append(lines, fmt.Sprintf("deployment %q successfully rolled out", name))
				return strings.Join(lines, "\n"), nil
			}
			cur := c.currentReplicaSet(d)
			var msg string
			oldReplicas := d.Status.Replicas - d.Status.UpdatedReplicas
			switch {
			case cur != nil && cur.Status.Replicas < d.Spec.Replicas:
				msg = fmt.Sprintf("Waiting for deployment %q rollout to finish: %d out of %d new replicas have been updated...", name, d.Status.UpdatedReplicas, d.Spec.Replicas)
			case oldReplicas > 0:
				msg = fmt.Sprintf("Waiting for deployment %q rollout to finish: %d old replicas are pending termination...", name, oldReplicas)
			default:
				msg = fmt.Sprintf("Waiting for deployment %q rollout to finish: %d of %d updated replicas are available...", name, d.Status.AvailableReplicas, d.Spec.Replicas)
			}
			if msg != last {
				lines = append(lines, msg)
				last = msg
			}
			if c.rolloutStuck(d) && i >= 3 {
				lines = append(lines, fmt.Sprintf("error: deployment %q exceeded its progress deadline", name))
				hint := "Hint: inspect the new Pods with 'kubectl get pods' and 'kubectl describe pod <name>'."
				if cur := c.currentReplicaSet(d); cur != nil && cur.CreateError != "" {
					hint = "Hint: the ReplicaSet can't create Pods — see 'kubectl describe replicaset " + cur.Metadata.Name + "':\n  " + cur.CreateError
				}
				return "", errf("%s\n%s", strings.Join(lines, "\n"), hint)
			}
			c.Advance()
		}
		return strings.Join(lines, "\n"), nil
	case "history":
		rsList := c.ownedReplicaSets(d)
		if rev := a.Get("revision"); rev != "" {
			for _, rs := range rsList {
				if fmt.Sprint(rs.Revision) == rev {
					ctrs := []string{}
					for _, ct := range rs.Spec.Template.Spec.Containers {
						ctrs = append(ctrs, fmt.Sprintf("   %s:\n    Image:\t%s", ct.Name, ct.Image))
					}
					return fmt.Sprintf("deployment.apps/%s with revision #%s\nPod Template:\n  Labels:\t%s\n  Containers:\n%s", name, rev, labelString(rs.Spec.Template.Metadata.Labels), strings.Join(ctrs, "\n")), nil
				}
			}
			return "", errf("error: unable to find the specified revision")
		}
		rows := [][]string{}
		for _, rs := range rsList {
			rows = append(rows, []string{fmt.Sprint(rs.Revision), orDefault(rs.ChangeCause, "<none>")})
		}
		sort.Slice(rows, func(i, j int) bool { x, _ := strconv.Atoi(rows[i][0]); y, _ := strconv.Atoi(rows[j][0]); return x < y })
		return "deployment.apps/" + name + "\n" + table([]string{"REVISION", "CHANGE-CAUSE"}, rows, false), nil
	case "undo":
		rsList := c.ownedReplicaSets(d)
		if len(rsList) < 2 {
			return "", errf("error: no rollout history found for deployment %q", name)
		}
		var target *ReplicaSet
		if rev := a.Get("to-revision"); rev != "" && rev != "0" {
			for _, rs := range rsList {
				if fmt.Sprint(rs.Revision) == rev {
					target = rs
				}
			}
			if target == nil {
				return "", errf("error: unable to find specified revision %s in history", rev)
			}
		} else {
			target = rsList[len(rsList)-2]
		}
		d.Spec.Template.Spec = deepCopyPodSpec(target.Spec.Template.Spec)
		labels := copyMap(target.Spec.Template.Metadata.Labels)
		delete(labels, "pod-template-hash")
		d.Spec.Template.Metadata.Labels = labels
		c.bumpTemplate(d, target.ChangeCause)
		return "deployment.apps/" + name + " rolled back", nil
	case "restart":
		if d.Spec.Template.Metadata.Annotations == nil {
			d.Spec.Template.Metadata.Annotations = map[string]string{}
		}
		d.Spec.Template.Metadata.Annotations["kubectl.kubernetes.io/restartedAt"] = c.now().UTC().Format("2006-01-02T15:04:05Z")
		c.bumpTemplate(d, "")
		return "deployment.apps/" + name + " restarted", nil
	case "pause", "resume":
		return "", errf("error: rollout %s is not supported by the simulator", sub)
	}
	return "", errf("error: unknown rollout subcommand %q (status, history, undo, restart)", sub)
}

// ---------------------------------------------------------------- label / annotate

func (c *Cluster) cmdLabel(a *Args, annotate bool) (string, error) {
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errf("error: one or more resources must be specified as <resource> <name>")
	}
	ns, _ := c.nsFromArgs(a)
	// Arguments containing "=" or ending in "-" are changes; others are names.
	targets := []string{}
	changes := []string{}
	for _, n := range names {
		if strings.Contains(n, "=") || strings.HasSuffix(n, "-") {
			changes = append(changes, n)
		} else {
			targets = append(targets, n)
		}
	}
	if len(changes) == 0 {
		return "", errf("error: at least one label update is required, e.g. tier=frontend (or tier- to remove)")
	}
	word, verb := "label", "labeled"
	if annotate {
		word, verb = "annotation", "annotated"
	}
	lines := []string{}
	for _, t := range targets {
		m := c.metaOf(res, ns, t)
		if m == nil {
			if res == "nodes" {
				return "", errf("error: labeling nodes is not supported in the simulator")
			}
			return "", notFound(res, t)
		}
		target := &m.Labels
		if annotate {
			target = &m.Annotations
		}
		if *target == nil {
			*target = map[string]string{}
		}
		for _, ch := range changes {
			if strings.HasSuffix(ch, "-") && !strings.Contains(ch, "=") {
				k := strings.TrimSuffix(ch, "-")
				if _, ok := (*target)[k]; !ok {
					lines = append(lines, fmt.Sprintf("%s %q not found.", word, k))
				}
				delete(*target, k)
				continue
			}
			k, v, _ := strings.Cut(ch, "=")
			if !annotate {
				if err := validateLabels(map[string]string{k: v}); err != nil {
					return "", err
				}
			}
			if old, ok := (*target)[k]; ok && old != v && !a.Bools["overwrite"] {
				return "", errf("error: '%s' already has a value (%s), and --overwrite is false", k, old)
			}
			(*target)[k] = v
		}
		if res == "deployments" && annotate {
			// change-cause annotations apply to the current revision
			if d := c.Deployment(ns, t); d != nil {
				if rs := c.currentReplicaSet(d); rs != nil {
					rs.ChangeCause = d.Metadata.Annotations["kubernetes.io/change-cause"]
				}
			}
		}
		lines = append(lines, resourceRef(res, t)+" "+verb)
	}
	return strings.Join(lines, "\n"), nil
}
