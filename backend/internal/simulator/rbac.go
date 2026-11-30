package simulator

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
)

// RBAC: Roles and ClusterRoles list allowed (verb, apiGroup, resource)
// combinations; RoleBindings and ClusterRoleBindings grant them to users,
// groups and ServiceAccounts. Everything is denied unless a rule allows it.
// The learner's own kubeconfig user is a cluster admin (group
// system:masters); --as, kubectl auth can-i and kubectl run inside a Pod
// (with its ServiceAccount token) are evaluated against the bindings.

type PolicyRule struct {
	APIGroups     []string `json:"apiGroups,omitempty" yaml:"apiGroups,omitempty"`
	Resources     []string `json:"resources,omitempty" yaml:"resources,omitempty"`
	Verbs         []string `json:"verbs" yaml:"verbs"`
	ResourceNames []string `json:"resourceNames,omitempty" yaml:"resourceNames,omitempty"`
}

// Role is used for both Roles (namespaced) and ClusterRoles.
type Role struct {
	Metadata ObjectMeta   `json:"metadata"`
	Rules    []PolicyRule `json:"rules"`
}

type Subject struct {
	Kind      string `json:"kind" yaml:"kind"`
	Name      string `json:"name" yaml:"name"`
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	APIGroup  string `json:"apiGroup,omitempty" yaml:"apiGroup,omitempty"`
}

type RoleRef struct {
	APIGroup string `json:"apiGroup" yaml:"apiGroup"`
	Kind     string `json:"kind" yaml:"kind"`
	Name     string `json:"name" yaml:"name"`
}

// RoleBinding is used for both RoleBindings and ClusterRoleBindings.
type RoleBinding struct {
	Metadata ObjectMeta `json:"metadata"`
	Subjects []Subject  `json:"subjects"`
	RoleRef  RoleRef    `json:"roleRef"`
}

type ServiceAccount struct {
	Metadata                     ObjectMeta `json:"metadata"`
	AutomountServiceAccountToken *bool      `json:"automountServiceAccountToken,omitempty"`
}

// apiGroupOf maps a resource to its API group ("" is the core group).
var apiGroupOf = map[string]string{
	"deployments": "apps", "replicasets": "apps", "statefulsets": "apps",
	"horizontalpodautoscalers": "autoscaling",
	"ingresses":                "networking.k8s.io", "ingressclasses": "networking.k8s.io", "networkpolicies": "networking.k8s.io",
	"roles": "rbac.authorization.k8s.io", "rolebindings": "rbac.authorization.k8s.io", "clusterroles": "rbac.authorization.k8s.io", "clusterrolebindings": "rbac.authorization.k8s.io",
	"storageclasses": "storage.k8s.io",
}

const bootstrapLabel = "kubernetes.io/bootstrapping"

func readVerbs() []string { return []string{"get", "list", "watch"} }
func writeVerbs() []string {
	return []string{"create", "delete", "deletecollection", "patch", "update"}
}

// addBuiltinRBAC installs the default ClusterRoles and the cluster-admin binding.
func (c *Cluster) addBuiltinRBAC() {
	if len(c.ClusterRoles) > 0 {
		return
	}
	start := c.now().Add(-72 * time.Hour)
	// Fixed UIDs: creating the defaults must not shift the sequence that
	// names Pods, so existing labs keep their Pod names.
	fixedUID := func(n string) string { h := hashString("rbac-"+n, 12); return h[:8] + "-0000-" + h[8:] }
	mk := func(name string, rules []PolicyRule) {
		r := &Role{Metadata: ObjectMeta{Name: name, UID: fixedUID(name), CreationTimestamp: start, Labels: map[string]string{bootstrapLabel: "rbac-defaults"}}, Rules: rules}
		c.ClusterRoles[name] = r
	}
	coreRead := []string{"pods", "pods/log", "pods/status", "services", "endpoints", "configmaps", "persistentvolumeclaims", "events", "serviceaccounts", "resourcequotas", "limitranges", "replicationcontrollers"}
	view := []PolicyRule{
		{APIGroups: []string{""}, Resources: coreRead, Verbs: readVerbs()},
		{APIGroups: []string{""}, Resources: []string{"namespaces"}, Verbs: readVerbs()},
		{APIGroups: []string{"apps"}, Resources: []string{"deployments", "deployments/scale", "replicasets", "replicasets/scale", "statefulsets", "statefulsets/scale"}, Verbs: readVerbs()},
		{APIGroups: []string{"autoscaling"}, Resources: []string{"horizontalpodautoscalers"}, Verbs: readVerbs()},
		{APIGroups: []string{"networking.k8s.io"}, Resources: []string{"ingresses", "networkpolicies"}, Verbs: readVerbs()},
	}
	edit := append(append([]PolicyRule{}, view...),
		PolicyRule{APIGroups: []string{""}, Resources: []string{"pods", "pods/exec", "pods/attach", "pods/portforward", "services", "configmaps", "secrets", "persistentvolumeclaims", "serviceaccounts"}, Verbs: writeVerbs()},
		PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: readVerbs()},
		PolicyRule{APIGroups: []string{"apps"}, Resources: []string{"deployments", "deployments/scale", "deployments/rollback", "replicasets", "replicasets/scale", "statefulsets", "statefulsets/scale"}, Verbs: writeVerbs()},
		PolicyRule{APIGroups: []string{"autoscaling"}, Resources: []string{"horizontalpodautoscalers"}, Verbs: writeVerbs()},
		PolicyRule{APIGroups: []string{"networking.k8s.io"}, Resources: []string{"ingresses", "networkpolicies"}, Verbs: writeVerbs()},
	)
	admin := append(append([]PolicyRule{}, edit...),
		PolicyRule{APIGroups: []string{"rbac.authorization.k8s.io"}, Resources: []string{"roles", "rolebindings"}, Verbs: append(readVerbs(), writeVerbs()...)},
		PolicyRule{APIGroups: []string{""}, Resources: []string{"resourcequotas", "limitranges"}, Verbs: readVerbs()},
	)
	mk("cluster-admin", []PolicyRule{{APIGroups: []string{"*"}, Resources: []string{"*"}, Verbs: []string{"*"}}})
	mk("admin", admin)
	mk("edit", edit)
	mk("view", view)
	b := &RoleBinding{Metadata: ObjectMeta{Name: "cluster-admin", UID: fixedUID("crb-cluster-admin"), CreationTimestamp: start, Labels: map[string]string{bootstrapLabel: "rbac-defaults"}},
		Subjects: []Subject{{Kind: "Group", Name: "system:masters", APIGroup: "rbac.authorization.k8s.io"}},
		RoleRef:  RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "cluster-admin"}}
	c.ClusterRoleBindings["cluster-admin"] = b
}

func isBuiltin(m ObjectMeta) bool { return m.Labels[bootstrapLabel] == "rbac-defaults" }

// ---------------------------------------------------------------- lookups

// ServiceAccount returns a ServiceAccount; every namespace has "default".
func (c *Cluster) ServiceAccount(ns, name string) *ServiceAccount {
	if sa := c.ServiceAccounts[key(ns, name)]; sa != nil {
		return sa
	}
	if name == "default" {
		if n := c.Namespaces[ns]; n != nil {
			return &ServiceAccount{Metadata: ObjectMeta{Name: "default", Namespace: ns, UID: hashString("sa-"+ns, 8) + "-0000-" + hashString(ns, 4), CreationTimestamp: n.Metadata.CreationTimestamp}}
		}
	}
	return nil
}

func (c *Cluster) ServiceAccountsIn(ns string) []*ServiceAccount {
	out := []*ServiceAccount{}
	for _, k := range sortedKeys(c.Namespaces) {
		if ns != "" && k != ns {
			continue
		}
		if c.ServiceAccounts[key(k, "default")] == nil {
			out = append(out, c.ServiceAccount(k, "default"))
		}
	}
	for _, k := range sortedKeys(c.ServiceAccounts) {
		if sa := c.ServiceAccounts[k]; ns == "" || sa.Metadata.Namespace == ns {
			out = append(out, sa)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Metadata.Namespace != out[j].Metadata.Namespace {
			return out[i].Metadata.Namespace < out[j].Metadata.Namespace
		}
		return out[i].Metadata.Name < out[j].Metadata.Name
	})
	return out
}

func (c *Cluster) Role(ns, name string) *Role { return c.Roles[key(ns, name)] }

func (c *Cluster) RolesIn(ns string) []*Role {
	out := []*Role{}
	for _, k := range sortedKeys(c.Roles) {
		if r := c.Roles[k]; ns == "" || r.Metadata.Namespace == ns {
			out = append(out, r)
		}
	}
	return out
}

func (c *Cluster) RoleBinding(ns, name string) *RoleBinding { return c.RoleBindings[key(ns, name)] }

func (c *Cluster) RoleBindingsIn(ns string) []*RoleBinding {
	out := []*RoleBinding{}
	for _, k := range sortedKeys(c.RoleBindings) {
		if r := c.RoleBindings[k]; ns == "" || r.Metadata.Namespace == ns {
			out = append(out, r)
		}
	}
	return out
}

func (c *Cluster) ClusterRoleList() []*Role {
	out := []*Role{}
	for _, k := range sortedKeys(c.ClusterRoles) {
		out = append(out, c.ClusterRoles[k])
	}
	return out
}

func (c *Cluster) ClusterRoleBindingList() []*RoleBinding {
	out := []*RoleBinding{}
	for _, k := range sortedKeys(c.ClusterRoleBindings) {
		out = append(out, c.ClusterRoleBindings[k])
	}
	return out
}

// ---------------------------------------------------------------- authorization

// UserInfo is an authenticated identity.
type UserInfo struct {
	Name   string
	Groups []string
}

var adminUser = UserInfo{Name: "kubernetes-admin", Groups: []string{"system:masters", "system:authenticated"}}

// userFor builds the identity for --as (and optional --as-group).
func userFor(name string, groups []string) UserInfo {
	u := UserInfo{Name: name, Groups: append([]string{}, groups...)}
	if strings.HasPrefix(name, "system:serviceaccount:") {
		parts := strings.Split(name, ":")
		if len(parts) == 4 {
			u.Groups = append(u.Groups, "system:serviceaccounts", "system:serviceaccounts:"+parts[2])
		}
	}
	if name != "system:anonymous" {
		u.Groups = append(u.Groups, "system:authenticated")
	}
	return u
}

func saUser(ns, name string) UserInfo { return userFor("system:serviceaccount:"+ns+":"+name, nil) }

func subjectMatches(s Subject, u UserInfo, bindingNS string) bool {
	switch s.Kind {
	case "User":
		return s.Name == u.Name
	case "Group":
		for _, g := range u.Groups {
			if g == s.Name {
				return true
			}
		}
	case "ServiceAccount":
		ns := orDefault(s.Namespace, bindingNS)
		return u.Name == "system:serviceaccount:"+ns+":"+s.Name
	}
	return false
}

func containsOrStar(list []string, v string) bool {
	for _, x := range list {
		if x == v || x == "*" {
			return true
		}
	}
	return false
}

// ruleAllows checks one rule; resource may include a subresource ("pods/log").
func ruleAllows(r PolicyRule, verb, group, resource, name string) bool {
	if !containsOrStar(r.Verbs, verb) || !containsOrStar(r.APIGroups, group) {
		return false
	}
	ok := false
	for _, res := range r.Resources {
		base, sub, hasSub := strings.Cut(resource, "/")
		if res == "*" || res == resource || (hasSub && res == "*/"+sub) || (!hasSub && res == base && !strings.Contains(res, "/")) {
			ok = true
		}
	}
	if !ok {
		return false
	}
	if len(r.ResourceNames) > 0 {
		if name == "" || verb == "list" || verb == "create" || verb == "watch" || verb == "deletecollection" {
			return false
		}
		for _, n := range r.ResourceNames {
			if n == name {
				return true
			}
		}
		return false
	}
	return true
}

// authorize returns whether the user may perform the request, and which
// binding allowed it.
func (c *Cluster) authorize(u UserInfo, verb, resource, ns, name string) (bool, string) {
	group := apiGroupOf[strings.Split(resource, "/")[0]]
	for _, b := range c.ClusterRoleBindingList() {
		matched := false
		for _, s := range b.Subjects {
			if subjectMatches(s, u, "") {
				matched = true
			}
		}
		if !matched {
			continue
		}
		if r := c.ClusterRoles[b.RoleRef.Name]; r != nil {
			for _, rule := range r.Rules {
				if ruleAllows(rule, verb, group, resource, name) {
					return true, "ClusterRoleBinding/" + b.Metadata.Name
				}
			}
		}
	}
	if ns == "" {
		return false, ""
	}
	for _, b := range c.RoleBindingsIn(ns) {
		matched := false
		for _, s := range b.Subjects {
			if subjectMatches(s, u, ns) {
				matched = true
			}
		}
		if !matched {
			continue
		}
		var r *Role
		if b.RoleRef.Kind == "ClusterRole" {
			r = c.ClusterRoles[b.RoleRef.Name]
		} else {
			r = c.Role(ns, b.RoleRef.Name)
		}
		if r == nil {
			continue
		}
		for _, rule := range r.Rules {
			if ruleAllows(rule, verb, group, resource, name) {
				return true, "RoleBinding/" + b.Metadata.Name
			}
		}
	}
	return false, ""
}

func forbidden(u UserInfo, verb, resource, ns, name string) error {
	group := apiGroupOf[strings.Split(resource, "/")[0]]
	what := resource
	if g := group; g != "" {
		base, sub, hasSub := strings.Cut(resource, "/")
		what = base + "." + g
		if hasSub {
			what += "/" + sub
		}
	}
	subject := what
	if name != "" {
		subject = fmt.Sprintf("%s %q", what, name)
	}
	scope := fmt.Sprintf("in the namespace %q", ns)
	if ns == "" {
		scope = "at the cluster scope"
	}
	return errf("Error from server (Forbidden): %s is forbidden: User %q cannot %s resource %q in API group %q %s", subject, u.Name, verb, resource, group, scope)
}

// check returns a Forbidden error when the acting user may not do something.
func (c *Cluster) check(u *UserInfo, verb, resource, ns, name string) error {
	if u == nil {
		return nil
	}
	if clusterScoped[strings.Split(resource, "/")[0]] {
		ns = ""
	}
	if ok, _ := c.authorize(*u, verb, resource, ns, name); !ok {
		return forbidden(*u, verb, resource, ns, name)
	}
	return nil
}

// authorizeCommand checks a kubectl command line for an impersonated user.
func (c *Cluster) authorizeCommand(u *UserInfo, verb string, a *Args) error {
	if u == nil {
		return nil
	}
	ns, _ := c.nsFromArgs(a)
	if a.Bools["all-namespaces"] {
		ns = ""
	}
	typed := func(fn func(res string, names []string) error) error {
		if len(a.Pos) == 0 {
			return nil
		}
		res, names, err := splitTypeName(a.Pos)
		if err != nil {
			return nil // the command itself reports the error
		}
		return fn(res, names)
	}
	readEach := func(res string, names []string) error {
		if res == "all" {
			for _, r := range []string{"pods", "services", "deployments", "replicasets", "statefulsets"} {
				if err := c.check(u, "list", r, ns, ""); err != nil {
					return err
				}
			}
			return nil
		}
		if len(names) == 0 {
			return c.check(u, "list", res, ns, "")
		}
		for _, n := range names {
			if err := c.check(u, "get", res, ns, n); err != nil {
				return err
			}
		}
		return nil
	}
	switch verb {
	case "get", "describe":
		if len(a.Pos) > 0 && strings.Contains(a.Pos[0], ",") {
			for _, t := range strings.Split(a.Pos[0], ",") {
				if r, ok := resourceAliases[strings.ToLower(t)]; ok {
					if err := readEach(r, nil); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return typed(readEach)
	case "logs":
		if len(a.Pos) > 0 {
			name := a.Pos[0]
			if _, n, ok := strings.Cut(name, "/"); ok {
				name = n
			}
			return c.check(u, "get", "pods/log", ns, name)
		}
	case "exec":
		if len(a.Pos) > 0 {
			return c.check(u, "create", "pods/exec", ns, a.Pos[0])
		}
	case "top":
		return c.check(u, "list", "pods", ns, "")
	case "delete":
		if a.Has("filename") {
			return c.checkFiles(u, a, "delete")
		}
		return typed(func(res string, names []string) error {
			if len(names) == 0 {
				return c.check(u, "deletecollection", res, ns, "")
			}
			for _, n := range names {
				if err := c.check(u, "delete", res, ns, n); err != nil {
					return err
				}
			}
			return nil
		})
	case "apply", "create":
		if a.Has("filename") {
			return c.checkFiles(u, a, verb)
		}
		if len(a.Pos) > 0 {
			res := map[string]string{"deployment": "deployments", "deploy": "deployments", "namespace": "namespaces", "ns": "namespaces", "configmap": "configmaps", "cm": "configmaps",
				"secret": "secrets", "service": "services", "svc": "services", "quota": "resourcequotas", "ingress": "ingresses", "serviceaccount": "serviceaccounts", "sa": "serviceaccounts",
				"role": "roles", "rolebinding": "rolebindings", "clusterrole": "clusterroles", "clusterrolebinding": "clusterrolebindings", "token": "serviceaccounts/token"}[strings.ToLower(a.Pos[0])]
			if res != "" {
				name := ""
				if res == "serviceaccounts/token" && len(a.Pos) > 1 {
					name = a.Pos[1]
				}
				return c.check(u, "create", res, ns, name)
			}
		}
	case "run":
		return c.check(u, "create", "pods", ns, "")
	case "expose":
		return c.check(u, "create", "services", ns, "")
	case "autoscale":
		return c.check(u, "create", "horizontalpodautoscalers", ns, "")
	case "scale":
		return typed(func(res string, names []string) error {
			for _, n := range names {
				if err := c.check(u, "patch", res+"/scale", ns, n); err != nil {
					return err
				}
			}
			return nil
		})
	case "set", "label", "annotate":
		pos := a.Pos
		if verb == "set" && len(pos) > 0 {
			pos = pos[1:]
		}
		if len(pos) == 0 {
			return nil
		}
		res, names, err := splitTypeName(pos)
		if err != nil || len(names) == 0 {
			return nil
		}
		return c.check(u, "patch", res, ns, names[0])
	case "rollout":
		if len(a.Pos) > 1 {
			res, names, err := splitTypeName(a.Pos[1:])
			if err != nil || len(names) == 0 {
				return nil
			}
			v := "patch"
			if a.Pos[0] == "status" || a.Pos[0] == "history" {
				v = "get"
			}
			return c.check(u, v, res, ns, names[0])
		}
	case "cordon", "uncordon", "drain":
		if len(a.Pos) > 0 {
			return c.check(u, "patch", "nodes", "", a.Pos[0])
		}
	}
	return nil
}

func (c *Cluster) checkFiles(u *UserInfo, a *Args, verb string) error {
	files, order, err := c.readFiles(a)
	if err != nil {
		return nil
	}
	flagNS, _ := c.nsFromArgs(a)
	for _, f := range order {
		objs, verrs := ParseManifests(files[f])
		if len(verrs) > 0 {
			return nil
		}
		for _, o := range objs {
			res := resourceForKind[o.Kind]
			ns := orDefault(o.Namespace, flagNS)
			v := verb
			if verb == "apply" {
				v = "create"
				if c.metaOf(res, ns, o.Name) != nil {
					v = "patch"
				}
			}
			if err := c.check(u, v, res, ns, o.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// cmdAuth implements kubectl auth can-i and kubectl auth whoami.
func (c *Cluster) cmdAuth(a *Args, actor *UserInfo) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: expected 'auth can-i VERB RESOURCE' or 'auth whoami'")
	}
	u := adminUser
	if actor != nil {
		u = *actor
	}
	switch a.Pos[0] {
	case "whoami":
		rows := [][]string{{"Username", u.Name}, {"Groups", "[" + strings.Join(u.Groups, " ") + "]"}}
		return table([]string{"ATTRIBUTE", "VALUE"}, rows, false), nil
	case "can-i":
	default:
		return "", errf("error: unknown auth subcommand %q (supported: can-i, whoami)", a.Pos[0])
	}
	ns, _ := c.nsFromArgs(a)
	if a.Bools["all-namespaces"] {
		ns = ""
	}
	if a.Bools["list"] {
		return c.canIList(u, ns), nil
	}
	if len(a.Pos) < 3 {
		return "", errf("error: you must specify two arguments: verb resource or verb resource/resourceName.\nExample: kubectl auth can-i list pods -n dev --as=system:serviceaccount:dev:reader")
	}
	verb := strings.ToLower(a.Pos[1])
	target := a.Pos[2]
	name := ""
	if t, n, ok := strings.Cut(target, "/"); ok {
		if _, isRes := resourceAliases[strings.ToLower(t)]; isRes {
			target, name = t, n
		}
	}
	base, sub, _ := strings.Cut(target, "/")
	res, ok := resourceAliases[strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(base, ".apps"), ".networking.k8s.io"), ".rbac.authorization.k8s.io"))]
	if !ok {
		res = strings.ToLower(base)
	}
	if res == "*" {
		res = "*"
	}
	if s := a.Get("subresource"); s != "" {
		sub = s
	}
	if sub != "" {
		res += "/" + sub
	}
	if clusterScoped[res] {
		ns = ""
	}
	allowed := false
	if res == "*" || verb == "*" {
		// "can-i '*' '*'" asks for everything: only wildcard rules grant it.
		allowed = c.wildcardAllowed(u, verb, res, ns)
	} else {
		allowed, _ = c.authorize(u, verb, res, ns, name)
	}
	if allowed {
		return "yes", nil
	}
	return "no", nil
}

func (c *Cluster) wildcardAllowed(u UserInfo, verb, res, ns string) bool {
	for _, g := range u.Groups {
		if g == "system:masters" {
			return true
		}
	}
	rolesFor := []*Role{}
	for _, b := range c.ClusterRoleBindingList() {
		for _, s := range b.Subjects {
			if subjectMatches(s, u, "") && c.ClusterRoles[b.RoleRef.Name] != nil {
				rolesFor = append(rolesFor, c.ClusterRoles[b.RoleRef.Name])
			}
		}
	}
	for _, r := range rolesFor {
		for _, rule := range r.Rules {
			if containsOrStar(rule.Verbs, verb) && containsOrStar(rule.Resources, res) && containsOrStar(rule.APIGroups, "*") {
				return true
			}
		}
	}
	return false
}

// canIList implements kubectl auth can-i --list.
func (c *Cluster) canIList(u UserInfo, ns string) string {
	type entry struct{ res, names, verbs string }
	seen := map[string]bool{}
	entries := []entry{}
	add := func(r *Role) {
		for _, rule := range r.Rules {
			for _, res := range rule.Resources {
				for _, g := range rule.APIGroups {
					full := res
					if g != "" && g != "*" {
						full = res + "." + g
					}
					if g == "*" && res == "*" {
						full = "*.*"
					}
					e := entry{full, "[" + strings.Join(rule.ResourceNames, " ") + "]", "[" + strings.Join(rule.Verbs, " ") + "]"}
					k := e.res + e.names + e.verbs
					if !seen[k] {
						seen[k] = true
						entries = append(entries, e)
					}
				}
			}
		}
	}
	for _, b := range c.ClusterRoleBindingList() {
		for _, s := range b.Subjects {
			if subjectMatches(s, u, "") && c.ClusterRoles[b.RoleRef.Name] != nil {
				add(c.ClusterRoles[b.RoleRef.Name])
				break
			}
		}
	}
	if ns != "" {
		for _, b := range c.RoleBindingsIn(ns) {
			for _, s := range b.Subjects {
				if !subjectMatches(s, u, ns) {
					continue
				}
				if b.RoleRef.Kind == "ClusterRole" && c.ClusterRoles[b.RoleRef.Name] != nil {
					add(c.ClusterRoles[b.RoleRef.Name])
				} else if r := c.Role(ns, b.RoleRef.Name); r != nil {
					add(r)
				}
				break
			}
		}
	}
	// Every authenticated user may review its own permissions.
	entries = append(entries, entry{"selfsubjectaccessreviews.authorization.k8s.io", "[]", "[create]"}, entry{"selfsubjectrulesreviews.authorization.k8s.io", "[]", "[create]"})
	rows := [][]string{}
	for _, e := range entries {
		rows = append(rows, []string{e.res, "[]", e.names, e.verbs})
	}
	return table([]string{"Resources", "Non-Resource URLs", "Resource Names", "Verbs"}, rows, false)
}

// ---------------------------------------------------------------- create commands

var verbList = []string{"get", "list", "watch", "create", "update", "patch", "delete", "deletecollection", "*", "use", "bind", "escalate", "impersonate"}

// ruleFromFlags builds the rules of kubectl create role/clusterrole.
func ruleFromFlags(a *Args) ([]PolicyRule, error) {
	verbs := []string{}
	for _, v := range a.Flags["verb"] {
		for _, x := range strings.Split(v, ",") {
			x = strings.TrimSpace(x)
			if !containsOrStar(verbList, x) && x != "*" {
				return nil, errf("error: invalid verb: '%s'", x)
			}
			verbs = append(verbs, x)
		}
	}
	if len(verbs) == 0 {
		return nil, errf("error: at least one verb must be specified (--verb=get,list,watch)")
	}
	groups := map[string][]string{}
	order := []string{}
	for _, r := range a.Flags["resource"] {
		for _, x := range strings.Split(r, ",") {
			x = strings.TrimSpace(x)
			base, sub, hasSub := strings.Cut(x, "/")
			name, group, _ := strings.Cut(base, ".")
			res := name
			if canon, ok := resourceAliases[strings.ToLower(name)]; ok {
				res = canon
				if group == "" {
					group = apiGroupOf[res]
				}
			} else if name != "*" {
				return nil, errf("error: the server doesn't have a resource type %q", name)
			}
			if hasSub {
				res += "/" + sub
			}
			if _, ok := groups[group]; !ok {
				order = append(order, group)
			}
			groups[group] = append(groups[group], res)
		}
	}
	if len(order) == 0 {
		return nil, errf("error: at least one resource must be specified (--resource=pods)")
	}
	rules := []PolicyRule{}
	for _, g := range order {
		rules = append(rules, PolicyRule{APIGroups: []string{g}, Resources: groups[g], Verbs: verbs, ResourceNames: a.Flags["resource-name"]})
	}
	return rules, nil
}

func (c *Cluster) cmdCreateRBAC(sub string, a *Args, ns string, dry bool) (string, error) {
	if len(a.Pos) < 2 {
		return "", errf("error: exactly one NAME is required, got 0")
	}
	name := a.Pos[1]
	if err := validateName(sub, name); err != nil {
		return "", err
	}
	switch sub {
	case "serviceaccount", "sa":
		sa := &ServiceAccount{Metadata: c.newMeta(ns, name)}
		if dry {
			return emit(a, c.ServiceAccountManifest(sa), "serviceaccount/"+name, "created", true)
		}
		if err := c.requireNamespace(ns); err != nil {
			return "", err
		}
		if c.ServiceAccounts[key(ns, name)] != nil || name == "default" {
			return "", alreadyExists("serviceaccounts", name)
		}
		c.ServiceAccounts[key(ns, name)] = sa
		return emit(a, c.ServiceAccountManifest(sa), "serviceaccount/"+name, "created", false)
	case "role", "clusterrole":
		rules, err := ruleFromFlags(a)
		if err != nil {
			return "", err
		}
		r := &Role{Metadata: c.newMeta(ns, name), Rules: rules}
		ref := "role.rbac.authorization.k8s.io/" + name
		if sub == "clusterrole" {
			r.Metadata.Namespace = ""
			ref = "clusterrole.rbac.authorization.k8s.io/" + name
		}
		man := c.RoleManifest(r, sub == "clusterrole")
		if dry {
			return emit(a, man, ref, "created", true)
		}
		if sub == "role" {
			if err := c.requireNamespace(ns); err != nil {
				return "", err
			}
			if c.Role(ns, name) != nil {
				return "", alreadyExists("roles", name)
			}
			c.Roles[key(ns, name)] = r
		} else {
			if c.ClusterRoles[name] != nil {
				return "", alreadyExists("clusterroles", name)
			}
			c.ClusterRoles[name] = r
		}
		return emit(a, man, ref, "created", false)
	case "rolebinding", "clusterrolebinding":
		b := &RoleBinding{Metadata: c.newMeta(ns, name)}
		role, crole := a.Get("role"), a.Get("clusterrole")
		switch {
		case role != "" && crole != "":
			return "", errf("error: exactly one of clusterrole or role must be specified")
		case role != "":
			if sub == "clusterrolebinding" {
				return "", errf("error: a ClusterRoleBinding can only reference a ClusterRole (use --clusterrole)")
			}
			b.RoleRef = RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "Role", Name: role}
		case crole != "":
			b.RoleRef = RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: crole}
		default:
			return "", errf("error: exactly one of clusterrole or role must be specified")
		}
		for _, u := range a.Flags["user"] {
			b.Subjects = append(b.Subjects, Subject{Kind: "User", Name: u, APIGroup: "rbac.authorization.k8s.io"})
		}
		for _, g := range a.Flags["group"] {
			b.Subjects = append(b.Subjects, Subject{Kind: "Group", Name: g, APIGroup: "rbac.authorization.k8s.io"})
		}
		for _, s := range a.Flags["serviceaccount"] {
			sns, sname, ok := strings.Cut(s, ":")
			if !ok || sns == "" || sname == "" {
				return "", errf("error: serviceaccount must be <namespace>:<name>")
			}
			b.Subjects = append(b.Subjects, Subject{Kind: "ServiceAccount", Name: sname, Namespace: sns})
		}
		ref := "rolebinding.rbac.authorization.k8s.io/" + name
		if sub == "clusterrolebinding" {
			b.Metadata.Namespace = ""
			ref = "clusterrolebinding.rbac.authorization.k8s.io/" + name
		}
		man := c.RoleBindingManifest(b, sub == "clusterrolebinding")
		if dry {
			return emit(a, man, ref, "created", true)
		}
		if sub == "rolebinding" {
			if err := c.requireNamespace(ns); err != nil {
				return "", err
			}
			if c.RoleBinding(ns, name) != nil {
				return "", alreadyExists("rolebindings", name)
			}
			c.RoleBindings[key(ns, name)] = b
		} else {
			if c.ClusterRoleBindings[name] != nil {
				return "", alreadyExists("clusterrolebindings", name)
			}
			c.ClusterRoleBindings[name] = b
		}
		return emit(a, man, ref, "created", false)
	case "token":
		if c.ServiceAccount(ns, name) == nil {
			return "", errf("error: failed to create token: serviceaccounts %q not found", name)
		}
		return fakeToken(ns, name), nil
	}
	return "", errf("error: unknown resource %s", sub)
}

// fakeToken returns a JWT-shaped, obviously fake ServiceAccount token.
func fakeToken(ns, name string) string {
	payload := fmt.Sprintf(`{"aud":["https://kubernetes.default.svc"],"iss":"https://kubernetes.default.svc","sub":"system:serviceaccount:%s:%s"}`, ns, name)
	return "eyJhbGciOiJSUzI1NiIsImtpZCI6Imt1YmVsYWIifQ." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".SIMULATED-SIGNATURE-" + hashString(ns+name, 12)
}

// ---------------------------------------------------------------- apply

type roleYAML struct {
	Metadata ObjectMeta   `yaml:"metadata"`
	Rules    []PolicyRule `yaml:"rules"`
}

type bindingYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Subjects []Subject  `yaml:"subjects"`
	RoleRef  RoleRef    `yaml:"roleRef"`
}

type saYAML struct {
	Metadata                     ObjectMeta `yaml:"metadata"`
	AutomountServiceAccountToken *bool      `yaml:"automountServiceAccountToken"`
}

func (c *Cluster) applyRBAC(o ParsedObject, ns, ref string, exists bool) (string, error) {
	switch o.Kind {
	case "ServiceAccount":
		var y saYAML
		if err := o.node.Decode(&y); err != nil {
			return "", errf("error: %v", err)
		}
		if sa := c.ServiceAccounts[key(ns, o.Name)]; sa != nil {
			if reflect.DeepEqual(sa.Metadata.Labels, y.Metadata.Labels) && reflect.DeepEqual(sa.AutomountServiceAccountToken, y.AutomountServiceAccountToken) {
				return ref + " unchanged", nil
			}
			sa.Metadata.Labels, sa.AutomountServiceAccountToken = y.Metadata.Labels, y.AutomountServiceAccountToken
			return ref + " configured", nil
		}
		sa := &ServiceAccount{Metadata: c.newMeta(ns, o.Name), AutomountServiceAccountToken: y.AutomountServiceAccountToken}
		sa.Metadata.Labels = y.Metadata.Labels
		c.ServiceAccounts[key(ns, o.Name)] = sa
		if exists {
			return ref + " configured", nil
		}
		return ref + " created", nil
	case "Role", "ClusterRole":
		var y roleYAML
		if err := o.node.Decode(&y); err != nil {
			return "", errf("error: %v", err)
		}
		for i, r := range y.Rules {
			if len(r.Verbs) == 0 {
				return "", errf("The %s %q is invalid: rules[%d].verbs: Required value: verbs must contain at least one value", o.Kind, o.Name, i)
			}
			if len(r.APIGroups) == 0 {
				return "", errf("The %s %q is invalid: rules[%d].apiGroups: Required value: resource rules must supply at least one api group (\"\" is the core group of pods, services, secrets...)", o.Kind, o.Name, i)
			}
			if len(r.Resources) == 0 {
				return "", errf("The %s %q is invalid: rules[%d].resources: Required value: resource rules must supply at least one resource", o.Kind, o.Name, i)
			}
		}
		store := c.Roles
		k := key(ns, o.Name)
		if o.Kind == "ClusterRole" {
			store, k = c.ClusterRoles, o.Name
		}
		if r := store[k]; r != nil {
			if isBuiltin(r.Metadata) {
				return "", errf("Error from server (Forbidden): clusterroles %q is a default role of the cluster; create your own role instead", o.Name)
			}
			if reflect.DeepEqual(jsonNorm(r.Rules), jsonNorm(y.Rules)) && reflect.DeepEqual(r.Metadata.Labels, y.Metadata.Labels) {
				return ref + " unchanged", nil
			}
			r.Rules, r.Metadata.Labels = y.Rules, y.Metadata.Labels
			return ref + " configured", nil
		}
		r := &Role{Metadata: c.newMeta(ns, o.Name), Rules: y.Rules}
		r.Metadata.Labels = y.Metadata.Labels
		store[k] = r
		return ref + " created", nil
	case "RoleBinding", "ClusterRoleBinding":
		var y bindingYAML
		if err := o.node.Decode(&y); err != nil {
			return "", errf("error: %v", err)
		}
		if y.RoleRef.Kind != "Role" && y.RoleRef.Kind != "ClusterRole" {
			return "", errf("The %s %q is invalid: roleRef.kind: Unsupported value: %q: supported values: \"Role\", \"ClusterRole\"", o.Kind, o.Name, y.RoleRef.Kind)
		}
		if o.Kind == "ClusterRoleBinding" && y.RoleRef.Kind != "ClusterRole" {
			return "", errf("The ClusterRoleBinding %q is invalid: roleRef.kind: Unsupported value: \"Role\": supported values: \"ClusterRole\"", o.Name)
		}
		if y.RoleRef.APIGroup != "rbac.authorization.k8s.io" {
			return "", errf("The %s %q is invalid: roleRef.apiGroup: Unsupported value: %q: supported values: \"rbac.authorization.k8s.io\"", o.Kind, o.Name, y.RoleRef.APIGroup)
		}
		for i, s := range y.Subjects {
			switch s.Kind {
			case "ServiceAccount":
				if s.Namespace == "" && o.Kind == "ClusterRoleBinding" {
					return "", errf("The ClusterRoleBinding %q is invalid: subjects[%d].namespace: Required value", o.Name, i)
				}
				if s.APIGroup != "" {
					return "", errf("The %s %q is invalid: subjects[%d].apiGroup: Unsupported value: %q: ServiceAccount subjects use apiGroup \"\"", o.Kind, o.Name, i, s.APIGroup)
				}
			case "User", "Group":
			default:
				return "", errf("The %s %q is invalid: subjects[%d].kind: Unsupported value: %q: supported values: \"ServiceAccount\", \"User\", \"Group\"", o.Kind, o.Name, i, s.Kind)
			}
		}
		store := c.RoleBindings
		k := key(ns, o.Name)
		if o.Kind == "ClusterRoleBinding" {
			store, k = c.ClusterRoleBindings, o.Name
		}
		if b := store[k]; b != nil {
			if b.RoleRef != y.RoleRef {
				return "", errf("The %s %q is invalid: roleRef: Invalid value: cannot change roleRef\nTip: delete the binding and create it again to point it at another role.", o.Kind, o.Name)
			}
			if reflect.DeepEqual(b.Subjects, y.Subjects) && reflect.DeepEqual(b.Metadata.Labels, y.Metadata.Labels) {
				return ref + " unchanged", nil
			}
			b.Subjects, b.Metadata.Labels = y.Subjects, y.Metadata.Labels
			return ref + " configured", nil
		}
		b := &RoleBinding{Metadata: c.newMeta(ns, o.Name), Subjects: y.Subjects, RoleRef: y.RoleRef}
		b.Metadata.Labels = y.Metadata.Labels
		store[k] = b
		return ref + " created", nil
	}
	return "", errf("unsupported kind %s", o.Kind)
}

// ---------------------------------------------------------------- render

func (c *Cluster) ServiceAccountManifest(sa *ServiceAccount) map[string]any {
	m := map[string]any{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": metaManifest(sa.Metadata, true)}
	if sa.AutomountServiceAccountToken != nil {
		m["automountServiceAccountToken"] = *sa.AutomountServiceAccountToken
	}
	return m
}

func (c *Cluster) RoleManifest(r *Role, cluster bool) map[string]any {
	kind := "Role"
	if cluster {
		kind = "ClusterRole"
	}
	return map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": metaManifest(r.Metadata, !cluster), "rules": toPlain(r.Rules)}
}

func (c *Cluster) RoleBindingManifest(b *RoleBinding, cluster bool) map[string]any {
	kind := "RoleBinding"
	if cluster {
		kind = "ClusterRoleBinding"
	}
	return map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": metaManifest(b.Metadata, !cluster),
		"roleRef": toPlain(b.RoleRef), "subjects": toPlain(b.Subjects)}
}

func bindingSubjects(b *RoleBinding) (users, groups, sas string) {
	us, gs, ss := []string{}, []string{}, []string{}
	for _, s := range b.Subjects {
		switch s.Kind {
		case "User":
			us = append(us, s.Name)
		case "Group":
			gs = append(gs, s.Name)
		case "ServiceAccount":
			ss = append(ss, orDefault(s.Namespace, b.Metadata.Namespace)+"/"+s.Name)
		}
	}
	return strings.Join(us, ", "), strings.Join(gs, ", "), strings.Join(ss, ", ")
}

func (c *Cluster) rbacRows(res, nsFilter string) (headers, wide []string, rows []row) {
	created := func(m ObjectMeta) string { return m.CreationTimestamp.UTC().Format("2006-01-02T15:04:05Z") }
	switch res {
	case "serviceaccounts":
		headers = []string{"NAME", "SECRETS", "AGE"}
		for _, sa := range c.ServiceAccountsIn(nsFilter) {
			rows = append(rows, row{sa.Metadata.Namespace, sa.Metadata.Name, []string{sa.Metadata.Name, "0", c.age(sa.Metadata.CreationTimestamp)}, nil, sa.Metadata.Labels, c.ServiceAccountManifest(sa)})
		}
	case "roles":
		headers = []string{"NAME", "CREATED AT"}
		for _, r := range c.RolesIn(nsFilter) {
			rows = append(rows, row{r.Metadata.Namespace, r.Metadata.Name, []string{r.Metadata.Name, created(r.Metadata)}, nil, r.Metadata.Labels, c.RoleManifest(r, false)})
		}
	case "clusterroles":
		headers = []string{"NAME", "CREATED AT"}
		for _, r := range c.ClusterRoleList() {
			rows = append(rows, row{"", r.Metadata.Name, []string{r.Metadata.Name, created(r.Metadata)}, nil, r.Metadata.Labels, c.RoleManifest(r, true)})
		}
	case "rolebindings", "clusterrolebindings":
		headers = []string{"NAME", "ROLE", "AGE"}
		wide = []string{"USERS", "GROUPS", "SERVICEACCOUNTS"}
		list := c.ClusterRoleBindingList()
		if res == "rolebindings" {
			list = c.RoleBindingsIn(nsFilter)
		}
		for _, b := range list {
			us, gs, ss := bindingSubjects(b)
			rows = append(rows, row{b.Metadata.Namespace, b.Metadata.Name, []string{b.Metadata.Name, b.RoleRef.Kind + "/" + b.RoleRef.Name, c.age(b.Metadata.CreationTimestamp)},
				[]string{us, gs, ss}, b.Metadata.Labels, c.RoleBindingManifest(b, res == "clusterrolebindings")})
		}
	}
	return
}

func policyTable(rules []PolicyRule) string {
	rows := [][]string{{"  ---------", "-----------------", "--------------", "-----"}}
	for _, r := range rules {
		for _, res := range r.Resources {
			for _, g := range r.APIGroups {
				full := res
				if g != "" {
					full = res + "." + g
				}
				rows = append(rows, []string{"  " + full, "[]", "[" + strings.Join(r.ResourceNames, " ") + "]", "[" + strings.Join(r.Verbs, " ") + "]"})
			}
		}
	}
	return table([]string{"  Resources", "Non-Resource URLs", "Resource Names", "Verbs"}, rows, false)
}

func (c *Cluster) describeRBAC(res, ns, name string) (string, error) {
	w := &descWriter{}
	switch res {
	case "serviceaccounts":
		sa := c.ServiceAccount(ns, name)
		if sa == nil {
			return "", notFound(res, name)
		}
		w.kv(0, "Name", sa.Metadata.Name)
		w.kv(0, "Namespace", sa.Metadata.Namespace)
		w.labels(0, "Labels", sa.Metadata.Labels)
		w.kv(0, "Annotations", "<none>")
		w.kv(0, "Image pull secrets", "<none>")
		w.kv(0, "Mountable secrets", "<none>")
		w.kv(0, "Tokens", "<none>")
		w.kv(0, "Events", "<none>")
	case "roles", "clusterroles":
		r := c.Role(ns, name)
		if res == "clusterroles" {
			r = c.ClusterRoles[name]
		}
		if r == nil {
			return "", notFound(res, name)
		}
		w.kv(0, "Name", r.Metadata.Name)
		w.labels(0, "Labels", r.Metadata.Labels)
		w.kv(0, "Annotations", "<none>")
		w.line(0, "PolicyRule:")
		w.b.WriteString(policyTable(r.Rules))
	case "rolebindings", "clusterrolebindings":
		b := c.RoleBinding(ns, name)
		if res == "clusterrolebindings" {
			b = c.ClusterRoleBindings[name]
		}
		if b == nil {
			return "", notFound(res, name)
		}
		w.kv(0, "Name", b.Metadata.Name)
		w.labels(0, "Labels", b.Metadata.Labels)
		w.kv(0, "Annotations", "<none>")
		w.line(0, "Role:")
		w.line(1, "Kind:  "+b.RoleRef.Kind)
		w.line(1, "Name:  "+b.RoleRef.Name)
		w.line(0, "Subjects:")
		rows := [][]string{{"  ----", "----", "---------"}}
		for _, s := range b.Subjects {
			rows = append(rows, []string{"  " + s.Kind, s.Name, s.Namespace})
		}
		w.b.WriteString(table([]string{"  Kind", "Name", "Namespace"}, rows, false))
	}
	return w.b.String(), nil
}
