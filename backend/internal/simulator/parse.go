package simulator

import (
	"fmt"
	"strconv"
	"strings"
)

// Tokenize splits a command line into words, honouring single and double
// quotes and backslash escapes. It never invokes a shell.
func Tokenize(line string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
			inWord = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inWord = true
		case r == ' ' || r == '\t':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		case r == '|' || r == ';' || r == '&' || r == '>' || r == '<' || r == '`' || r == '$':
			return nil, fmt.Errorf("shell operators like %q are not supported: this terminal runs one simulated kubectl command at a time", string(r))
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in command")
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, nil
}

// Args holds parsed positional arguments and flags.
type Args struct {
	Pos   []string
	Flags map[string][]string
	Bools map[string]bool
	Rest  []string // everything after a bare "--"
}

var valueFlags = map[string]string{
	"-n": "namespace", "--namespace": "namespace",
	"-o": "output", "--output": "output",
	"-l": "selector", "--selector": "selector",
	"-f": "filename", "--filename": "filename",
	"-c": "container", "--container": "container",
	"--image": "image", "--replicas": "replicas", "--port": "port", "--target-port": "target-port",
	"--type": "type", "--name": "name", "--from-literal": "from-literal", "--from-file": "from-file",
	"--labels": "labels", "--env": "env", "--restart": "restart", "--from": "from",
	"--to-revision": "to-revision", "--protocol": "protocol", "--tail": "tail",
	"--limits": "limits", "--requests": "requests", "--tcp": "tcp", "--dry-run": "dry-run",
	"--grace-period": "grace-period", "--sort-by": "sort-by", "--field-selector": "field-selector",
	"--context": "context", "--revision": "revision", "--min": "min", "--max": "max", "--cpu-percent": "cpu-percent",
	"--clusterip": "clusterip", "--hard": "hard",
	"--as": "as", "--as-group": "as-group", "--class": "class", "--rule": "rule", "--default-backend": "default-backend", "--annotation": "annotation",
	"--verb": "verb", "--resource": "resource", "--resource-name": "resource-name", "--role": "role", "--clusterrole": "clusterrole",
	"--user": "user", "--group": "group", "--serviceaccount": "serviceaccount", "--subresource": "subresource", "--cert": "cert", "--key": "key",
	"--duration": "duration", "--timeout": "timeout",
}

var boolFlags = map[string]string{
	"-A": "all-namespaces", "--all-namespaces": "all-namespaces",
	"--show-labels": "show-labels", "--overwrite": "overwrite", "--force": "force",
	"-w": "watch", "--watch": "watch", "--record": "record", "--command": "command",
	"-i": "stdin", "-t": "tty", "-it": "stdin", "-ti": "stdin", "--stdin": "stdin", "--tty": "tty",
	"--all": "all", "-h": "help", "--help": "help", "-p": "previous", "--previous": "previous",
	"--rm": "rm", "--current": "current", "--minify": "minify", "--no-headers": "no-headers",
	"--short": "short", "--recursive": "recursive", "--containers": "containers",
	"--list": "list", "--ignore-daemonsets": "ignore-daemonsets", "--delete-emptydir-data": "delete-emptydir-data",
}

// ParseArgs separates flags from positional arguments.
func ParseArgs(tokens []string) (*Args, error) {
	a := &Args{Flags: map[string][]string{}, Bools: map[string]bool{}}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t == "--" {
			a.Rest = tokens[i+1:]
			break
		}
		if !strings.HasPrefix(t, "-") || t == "-" {
			a.Pos = append(a.Pos, t)
			continue
		}
		name, val, hasVal := t, "", false
		if eq := strings.Index(t, "="); eq > 0 {
			name, val, hasVal = t[:eq], t[eq+1:], true
		}
		// Support -nkube-system and -owide style.
		if !hasVal && len(t) > 2 && !strings.HasPrefix(t, "--") {
			if _, ok := valueFlags[t[:2]]; ok {
				if _, isBool := boolFlags[t]; !isBool {
					name, val, hasVal = t[:2], t[2:], true
				}
			}
		}
		if canon, ok := valueFlags[name]; ok {
			if !hasVal {
				if i+1 >= len(tokens) {
					return nil, fmt.Errorf("flag needs an argument: %s", name)
				}
				i++
				val = tokens[i]
			}
			a.Flags[canon] = append(a.Flags[canon], val)
			continue
		}
		if canon, ok := boolFlags[name]; ok {
			if hasVal && (val == "false" || val == "0") {
				continue
			}
			a.Bools[canon] = true
			if name == "-it" || name == "-ti" {
				a.Bools["tty"] = true
			}
			continue
		}
		return nil, fmt.Errorf("unknown flag: %s\nSee 'kubectl <command> --help' or type 'help' for the commands supported by this simulator", name)
	}
	return a, nil
}

func (a *Args) Get(name string) string {
	if v := a.Flags[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func (a *Args) Has(name string) bool { _, ok := a.Flags[name]; return ok }

func (a *Args) Int(name string, def int) (int, error) {
	v := a.Get(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid argument %q for \"--%s\" flag: must be an integer", v, name)
	}
	return n, nil
}

// parseKV parses "a=b,c=d" into a map.
func parseKV(s string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(s) == "" {
		return out, nil
	}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("invalid label/value pair %q, expected key=value", part)
		}
		out[k] = v
	}
	return out, nil
}

type selectorReq struct {
	key, value string
	op         string // "=", "!=", "exists"
}

func parseSelector(s string) ([]selectorReq, error) {
	var out []selectorReq
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if k, v, ok := strings.Cut(part, "!="); ok {
			out = append(out, selectorReq{k, v, "!="})
		} else if k, v, ok := strings.Cut(part, "=="); ok {
			out = append(out, selectorReq{k, v, "="})
		} else if k, v, ok := strings.Cut(part, "="); ok {
			out = append(out, selectorReq{k, v, "="})
		} else if strings.ContainsAny(part, " ()") {
			return nil, fmt.Errorf("set-based selectors are not supported by the simulator: %q", part)
		} else {
			out = append(out, selectorReq{part, "", "exists"})
		}
	}
	return out, nil
}

func selectorMatches(reqs []selectorReq, labels map[string]string) bool {
	for _, r := range reqs {
		v, ok := labels[r.key]
		switch r.op {
		case "=":
			if !ok || v != r.value {
				return false
			}
		case "!=":
			if ok && v == r.value {
				return false
			}
		case "exists":
			if !ok {
				return false
			}
		}
	}
	return true
}

// resourceAliases maps every accepted spelling to a canonical plural.
var resourceAliases = map[string]string{
	"pod": "pods", "pods": "pods", "po": "pods",
	"deployment": "deployments", "deployments": "deployments", "deploy": "deployments",
	"deployment.apps": "deployments", "deployments.apps": "deployments",
	"replicaset": "replicasets", "replicasets": "replicasets", "rs": "replicasets",
	"service": "services", "services": "services", "svc": "services",
	"endpoints": "endpoints", "endpoint": "endpoints", "ep": "endpoints",
	"configmap": "configmaps", "configmaps": "configmaps", "cm": "configmaps",
	"secret": "secrets", "secrets": "secrets",
	"namespace": "namespaces", "namespaces": "namespaces", "ns": "namespaces",
	"node": "nodes", "nodes": "nodes", "no": "nodes",
	"event": "events", "events": "events", "ev": "events",
	"statefulset": "statefulsets", "statefulsets": "statefulsets", "sts": "statefulsets",
	"statefulset.apps": "statefulsets", "statefulsets.apps": "statefulsets",
	"persistentvolumeclaim": "persistentvolumeclaims", "persistentvolumeclaims": "persistentvolumeclaims", "pvc": "persistentvolumeclaims",
	"persistentvolume": "persistentvolumes", "persistentvolumes": "persistentvolumes", "pv": "persistentvolumes",
	"storageclass": "storageclasses", "storageclasses": "storageclasses", "sc": "storageclasses",
	"storageclass.storage.k8s.io": "storageclasses", "storageclasses.storage.k8s.io": "storageclasses",
	"resourcequota": "resourcequotas", "resourcequotas": "resourcequotas", "quota": "resourcequotas",
	"limitrange": "limitranges", "limitranges": "limitranges", "limits": "limitranges",
	"horizontalpodautoscaler": "horizontalpodautoscalers", "horizontalpodautoscalers": "horizontalpodautoscalers", "hpa": "horizontalpodautoscalers",
	"horizontalpodautoscalers.autoscaling": "horizontalpodautoscalers",
	"ingress":                              "ingresses", "ingresses": "ingresses", "ing": "ingresses", "ingresses.networking.k8s.io": "ingresses",
	"ingressclass": "ingressclasses", "ingressclasses": "ingressclasses",
	"serviceaccount": "serviceaccounts", "serviceaccounts": "serviceaccounts", "sa": "serviceaccounts",
	"role": "roles", "roles": "roles",
	"clusterrole": "clusterroles", "clusterroles": "clusterroles",
	"rolebinding": "rolebindings", "rolebindings": "rolebindings",
	"clusterrolebinding": "clusterrolebindings", "clusterrolebindings": "clusterrolebindings",
	"networkpolicy": "networkpolicies", "networkpolicies": "networkpolicies", "netpol": "networkpolicies",
	"all": "all",
}

// resourceForKind maps a manifest kind to its canonical plural resource.
var resourceForKind = map[string]string{
	"Pod": "pods", "Deployment": "deployments", "Service": "services", "ConfigMap": "configmaps", "Secret": "secrets",
	"Namespace": "namespaces", "StatefulSet": "statefulsets", "PersistentVolumeClaim": "persistentvolumeclaims",
	"PersistentVolume": "persistentvolumes", "StorageClass": "storageclasses",
	"ResourceQuota": "resourcequotas", "LimitRange": "limitranges",
	"HorizontalPodAutoscaler": "horizontalpodautoscalers", "Ingress": "ingresses", "IngressClass": "ingressclasses",
	"ServiceAccount": "serviceaccounts", "Role": "roles", "ClusterRole": "clusterroles", "RoleBinding": "rolebindings",
	"ClusterRoleBinding": "clusterrolebindings", "NetworkPolicy": "networkpolicies",
}

// clusterScoped resources have no namespace.
var clusterScoped = map[string]bool{"nodes": true, "namespaces": true, "persistentvolumes": true, "storageclasses": true,
	"ingressclasses": true, "clusterroles": true, "clusterrolebindings": true}

var kindOf = map[string]string{
	"pods": "Pod", "deployments": "Deployment", "replicasets": "ReplicaSet", "services": "Service",
	"configmaps": "ConfigMap", "secrets": "Secret", "namespaces": "Namespace", "nodes": "Node",
	"endpoints": "Endpoints", "events": "Event", "statefulsets": "StatefulSet", "persistentvolumeclaims": "PersistentVolumeClaim",
	"persistentvolumes": "PersistentVolume", "storageclasses": "StorageClass",
	"resourcequotas": "ResourceQuota", "limitranges": "LimitRange",
	"horizontalpodautoscalers": "HorizontalPodAutoscaler", "ingresses": "Ingress", "ingressclasses": "IngressClass",
	"serviceaccounts": "ServiceAccount", "roles": "Role", "clusterroles": "ClusterRole", "rolebindings": "RoleBinding",
	"clusterrolebindings": "ClusterRoleBinding", "networkpolicies": "NetworkPolicy",
}

var groupSuffix = map[string]string{"deployments": ".apps", "replicasets": ".apps", "statefulsets": ".apps", "storageclasses": ".storage.k8s.io",
	"horizontalpodautoscalers": ".autoscaling", "ingresses": ".networking.k8s.io", "ingressclasses": ".networking.k8s.io", "networkpolicies": ".networking.k8s.io",
	"roles": ".rbac.authorization.k8s.io", "clusterroles": ".rbac.authorization.k8s.io", "rolebindings": ".rbac.authorization.k8s.io", "clusterrolebindings": ".rbac.authorization.k8s.io"}

func singular(res string) string {
	return strings.ToLower(kindOf[res])
}

// resourceRef returns "deployment.apps/web" style names used in output.
func resourceRef(res, name string) string {
	return singular(res) + groupSuffix[res] + "/" + name
}

// splitTypeName accepts "pod web", "pod/web" or "pods web other".
func splitTypeName(pos []string) (string, []string, error) {
	if len(pos) == 0 {
		return "", nil, fmt.Errorf("you must specify the type of resource")
	}
	first := strings.ToLower(pos[0])
	if t, n, ok := strings.Cut(first, "/"); ok {
		res, known := resourceAliases[t]
		if !known {
			return "", nil, unknownResource(t)
		}
		names := []string{pos[0][len(t)+1:]}
		for _, p := range pos[1:] {
			if _, n2, ok := strings.Cut(p, "/"); ok {
				names = append(names, n2)
			} else {
				names = append(names, p)
			}
		}
		_ = n
		return res, names, nil
	}
	res, known := resourceAliases[first]
	if !known {
		return "", nil, unknownResource(first)
	}
	return res, pos[1:], nil
}

func unknownResource(t string) error {
	return fmt.Errorf("error: the server doesn't have a resource type %q\nSupported in this simulator: pods, deployments, replicasets, statefulsets, services, endpoints, configmaps, secrets,\npersistentvolumeclaims (pvc), persistentvolumes (pv), storageclasses (sc), resourcequotas (quota), limitranges (limits),\nhorizontalpodautoscalers (hpa), ingresses (ing), ingressclasses, networkpolicies (netpol), serviceaccounts (sa),\nroles, rolebindings, clusterroles, clusterrolebindings, namespaces, nodes, events", t)
}
