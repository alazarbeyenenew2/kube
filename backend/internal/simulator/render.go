package simulator

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"gopkg.in/yaml.v3"
)

func table(headers []string, rows [][]string, noHeaders bool) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 8, 3, ' ', 0)
	if !noHeaders {
		fmt.Fprintln(w, strings.Join(headers, "\t"))
	}
	for _, r := range rows {
		fmt.Fprintln(w, strings.Join(r, "\t"))
	}
	_ = w.Flush()
	return strings.TrimRight(b.String(), "\n")
}

// humanAge mimics kubectl's duration formatting.
func humanAge(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Seconds())
	switch {
	case s < 120:
		return fmt.Sprintf("%ds", s)
	case s < 600:
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	case s < 3*3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 8*3600:
		h, m := s/3600, (s%3600)/60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	case s < 48*3600:
		return fmt.Sprintf("%dh", s/3600)
	default:
		return fmt.Sprintf("%dd", s/86400)
	}
}

func (c *Cluster) age(t time.Time) string { return humanAge(c.now().Sub(t)) }

func labelString(m map[string]string) string {
	if len(m) == 0 {
		return "<none>"
	}
	keys := sortedKeys(m)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + m[k]
	}
	return strings.Join(parts, ",")
}

func metaManifest(m ObjectMeta, namespaced bool) map[string]any {
	out := map[string]any{
		"name":              m.Name,
		"uid":               m.UID,
		"creationTimestamp": m.CreationTimestamp.UTC().Format(time.RFC3339),
	}
	if namespaced {
		out["namespace"] = m.Namespace
	}
	if len(m.Labels) > 0 {
		out["labels"] = m.Labels
	}
	if len(m.Annotations) > 0 {
		out["annotations"] = m.Annotations
	}
	if len(m.OwnerReferences) > 0 {
		refs := []any{}
		for _, o := range m.OwnerReferences {
			api := "apps/v1"
			refs = append(refs, map[string]any{"apiVersion": api, "kind": o.Kind, "name": o.Name, "uid": o.UID, "controller": true})
		}
		out["ownerReferences"] = refs
	}
	if m.Generation > 0 {
		out["generation"] = m.Generation
	}
	return out
}

// toPlain converts a struct into generic maps via its json tags.
func toPlain(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return prune(out)
}

func prune(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			p := prune(val)
			if isEmpty(p) {
				delete(t, k)
			} else {
				t[k] = p
			}
		}
		return t
	case []any:
		for i := range t {
			t[i] = prune(t[i])
		}
		return t
	}
	return v
}

func isEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(t) == 0
	case []any:
		return len(t) == 0
	case string:
		return t == ""
	}
	return false
}

func podSpecManifest(s PodSpec) any {
	m := toPlain(s).(map[string]any)
	if s.RestartPolicy == "" {
		m["restartPolicy"] = "Always"
	}
	return m
}

func (c *Cluster) PodManifest(p *Pod) map[string]any {
	statuses := []any{}
	for _, cs := range p.Status.ContainerStatuses {
		state := map[string]any{}
		switch cs.State {
		case "running":
			state["running"] = map[string]any{"startedAt": p.Metadata.CreationTimestamp.UTC().Format(time.RFC3339)}
		case "terminated":
			state["terminated"] = map[string]any{"reason": cs.Reason}
		default:
			w := map[string]any{"reason": cs.Reason}
			if cs.Message != "" {
				w["message"] = cs.Message
			}
			state["waiting"] = w
		}
		statuses = append(statuses, map[string]any{"name": cs.Name, "image": cs.Image, "ready": cs.Ready, "restartCount": cs.RestartCount, "state": state})
	}
	ready := "False"
	if p.Status.Ready {
		ready = "True"
	}
	status := map[string]any{
		"phase":      p.Status.Phase,
		"conditions": []any{map[string]any{"type": "Ready", "status": ready}},
	}
	if p.Status.PodIP != "" {
		status["podIP"] = p.Status.PodIP
		status["hostIP"] = c.node(p.Spec.NodeName).InternalIP
	}
	if len(statuses) > 0 {
		status["containerStatuses"] = statuses
	}
	return map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": metaManifest(p.Metadata, true), "spec": podSpecManifest(p.Spec), "status": status}
}

func templateManifest(t PodTemplate) map[string]any {
	md := map[string]any{}
	if len(t.Metadata.Labels) > 0 {
		md["labels"] = t.Metadata.Labels
	}
	if len(t.Metadata.Annotations) > 0 {
		md["annotations"] = t.Metadata.Annotations
	}
	return map[string]any{"metadata": md, "spec": podSpecManifest(t.Spec)}
}

func (c *Cluster) DeploymentManifest(d *Deployment) map[string]any {
	md := metaManifest(d.Metadata, true)
	ann := map[string]string{}
	for k, v := range d.Metadata.Annotations {
		ann[k] = v
	}
	ann["deployment.kubernetes.io/revision"] = fmt.Sprint(d.Revision)
	md["annotations"] = ann
	strategy := d.Spec.Strategy
	if strategy == "" {
		strategy = "RollingUpdate"
	}
	st := map[string]any{"type": strategy}
	if strategy == "RollingUpdate" {
		st["rollingUpdate"] = map[string]any{"maxSurge": "25%", "maxUnavailable": "25%"}
	}
	return map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment", "metadata": md,
		"spec": map[string]any{
			"replicas": d.Spec.Replicas, "selector": map[string]any{"matchLabels": d.Spec.Selector.MatchLabels},
			"strategy": st, "template": templateManifest(d.Spec.Template), "revisionHistoryLimit": 10,
		},
		"status": map[string]any{
			"replicas": d.Status.Replicas, "readyReplicas": d.Status.ReadyReplicas, "availableReplicas": d.Status.AvailableReplicas,
			"updatedReplicas": d.Status.UpdatedReplicas, "observedGeneration": d.Status.ObservedGeneration,
		},
	}
}

func (c *Cluster) ReplicaSetManifest(rs *ReplicaSet) map[string]any {
	md := metaManifest(rs.Metadata, true)
	md["annotations"] = map[string]string{"deployment.kubernetes.io/revision": fmt.Sprint(rs.Revision)}
	return map[string]any{
		"apiVersion": "apps/v1", "kind": "ReplicaSet", "metadata": md,
		"spec":   map[string]any{"replicas": rs.Spec.Replicas, "selector": map[string]any{"matchLabels": rs.Spec.Selector.MatchLabels}, "template": templateManifest(rs.Spec.Template)},
		"status": map[string]any{"replicas": rs.Status.Replicas, "readyReplicas": rs.Status.ReadyReplicas, "availableReplicas": rs.Status.AvailableReplicas},
	}
}

func (c *Cluster) ServiceManifest(s *Service) map[string]any {
	ports := []any{}
	for _, p := range s.Spec.Ports {
		m := map[string]any{"port": p.Port, "protocol": orDefault(p.Protocol, "TCP"), "targetPort": orInt(p.TargetPort, p.Port)}
		if p.Name != "" {
			m["name"] = p.Name
		}
		if p.NodePort > 0 {
			m["nodePort"] = p.NodePort
		}
		ports = append(ports, m)
	}
	spec := map[string]any{"type": s.Spec.Type, "clusterIP": s.Spec.ClusterIP, "ports": ports}
	if len(s.Spec.Selector) > 0 {
		spec["selector"] = s.Spec.Selector
	}
	status := map[string]any{"loadBalancer": map[string]any{}}
	if s.ExternalIP != "" {
		status["loadBalancer"] = map[string]any{"ingress": []any{map[string]any{"ip": s.ExternalIP}}}
	}
	return map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": metaManifest(s.Metadata, true), "spec": spec, "status": status}
}

func (c *Cluster) ConfigMapManifest(cm *ConfigMap) map[string]any {
	out := map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": metaManifest(cm.Metadata, true)}
	if len(cm.Data) > 0 {
		out["data"] = cm.Data
	}
	return out
}

func (c *Cluster) SecretManifest(s *Secret) map[string]any {
	data := map[string]string{}
	for k, v := range s.Data {
		data[k] = base64.StdEncoding.EncodeToString([]byte(v))
	}
	out := map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": metaManifest(s.Metadata, true), "type": s.Type}
	if len(data) > 0 {
		out["data"] = data
	}
	return out
}

func (c *Cluster) NamespaceManifest(n *Namespace) map[string]any {
	md := metaManifest(n.Metadata, false)
	md["labels"] = map[string]string{"kubernetes.io/metadata.name": n.Metadata.Name}
	return map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": md, "spec": map[string]any{"finalizers": []any{"kubernetes"}}, "status": map[string]any{"phase": "Active"}}
}

func (c *Cluster) NodeManifest(n *Node) map[string]any {
	md := map[string]any{"name": n.Name, "labels": n.Labels, "creationTimestamp": n.CreationTime.UTC().Format(time.RFC3339)}
	spec := map[string]any{"podCIDR": n.PodCIDR}
	if !n.Schedulable && n.Roles == "control-plane" {
		spec["taints"] = []any{map[string]any{"key": "node-role.kubernetes.io/control-plane", "effect": "NoSchedule"}}
	} else if !n.Schedulable {
		spec["unschedulable"] = true
	}
	return map[string]any{"apiVersion": "v1", "kind": "Node", "metadata": md, "spec": spec,
		"status": map[string]any{
			"addresses":  []any{map[string]any{"type": "InternalIP", "address": n.InternalIP}, map[string]any{"type": "Hostname", "address": n.Name}},
			"capacity":   map[string]any{"cpu": fmt.Sprint(n.CPUMilli / 1000), "memory": fmt.Sprintf("%dMi", n.MemoryMi), "pods": "110"},
			"nodeInfo":   map[string]any{"kubeletVersion": n.Version, "containerRuntimeVersion": "containerd://1.7.22", "osImage": "Debian GNU/Linux 12 (bookworm)"},
			"conditions": []any{map[string]any{"type": "Ready", "status": boolStr(n.Ready)}},
		}}
}

func (c *Cluster) EndpointsManifest(s *Service) map[string]any {
	addrs := []any{}
	port := 0
	for _, e := range c.Endpoints(s) {
		addrs = append(addrs, map[string]any{"ip": e.IP, "nodeName": e.Node, "targetRef": map[string]any{"kind": "Pod", "name": e.PodName}})
		port = e.Port
	}
	out := map[string]any{"apiVersion": "v1", "kind": "Endpoints", "metadata": map[string]any{"name": s.Metadata.Name, "namespace": s.Metadata.Namespace}}
	if len(addrs) > 0 {
		out["subsets"] = []any{map[string]any{"addresses": addrs, "ports": []any{map[string]any{"port": port, "protocol": "TCP"}}}}
	}
	return out
}

func boolStr(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func orInt(v, d int) int {
	if v == 0 {
		return d
	}
	return v
}

func toYAML(v any) string {
	b, err := yaml.Marshal(v)
	if err != nil {
		return "error: " + err.Error()
	}
	return strings.TrimRight(string(b), "\n")
}

func toJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "    ")
	return string(b)
}

// jsonPath evaluates a small subset of kubectl JSONPath: {.a.b[0].c} and {.items[*].metadata.name}.
func jsonPath(expr string, obj any) (string, error) {
	expr = strings.TrimSpace(expr)
	var out strings.Builder
	for len(expr) > 0 {
		start := strings.Index(expr, "{")
		if start < 0 {
			out.WriteString(expr)
			break
		}
		out.WriteString(expr[:start])
		end := strings.Index(expr[start:], "}")
		if end < 0 {
			return "", fmt.Errorf("error: unclosed action in jsonpath template")
		}
		path := expr[start+1 : start+end]
		expr = expr[start+end+1:]
		vals, err := evalPath(strings.TrimPrefix(path, "."), []any{obj})
		if err != nil {
			return "", err
		}
		strs := []string{}
		for _, v := range vals {
			switch t := v.(type) {
			case string:
				strs = append(strs, t)
			case map[string]any, []any:
				b, _ := json.Marshal(t)
				strs = append(strs, string(b))
			default:
				strs = append(strs, fmt.Sprint(t))
			}
		}
		out.WriteString(strings.Join(strs, " "))
	}
	return out.String(), nil
}

func evalPath(path string, cur []any) ([]any, error) {
	if path == "" {
		return cur, nil
	}
	seg := path
	rest := ""
	if i := strings.IndexAny(path, ".["); i > 0 {
		seg, rest = path[:i], path[i:]
	} else if i == 0 && path[0] == '[' {
		seg, rest = "", path
	}
	next := []any{}
	if seg != "" {
		for _, c := range cur {
			if m, ok := c.(map[string]any); ok {
				if v, ok := m[seg]; ok {
					next = append(next, v)
				}
			}
		}
	} else {
		next = cur
	}
	for strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "]")
		if end < 0 {
			return nil, fmt.Errorf("error: invalid array index in jsonpath")
		}
		idx := rest[1:end]
		rest = rest[end+1:]
		expanded := []any{}
		for _, v := range next {
			arr, ok := v.([]any)
			if !ok {
				continue
			}
			if idx == "*" {
				expanded = append(expanded, arr...)
				continue
			}
			var n int
			if _, err := fmt.Sscanf(idx, "%d", &n); err != nil {
				return nil, fmt.Errorf("error: unsupported jsonpath index %q", idx)
			}
			if n < 0 {
				n += len(arr)
			}
			if n >= 0 && n < len(arr) {
				expanded = append(expanded, arr[n])
			}
		}
		next = expanded
	}
	return evalPath(strings.TrimPrefix(rest, "."), next)
}

func sortedEnv(env map[string]string) []string {
	keys := sortedKeys(env)
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + env[k]
	}
	return out
}
