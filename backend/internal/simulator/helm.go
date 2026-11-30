package simulator

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"

	"gopkg.in/yaml.v3"
)

// A small Helm 3: charts come from built-in repositories, templates are
// rendered with Go's text/template (the same engine Helm uses) and applied
// like `kubectl apply`. Each install, upgrade or rollback is a numbered
// revision stored with the release (and, as Helm does, in a Secret named
// sh.helm.release.v1.<release>.v<revision>).

const helmVersion = "v3.16.2"

type HelmRevision struct {
	Revision     int            `json:"revision"`
	Chart        string         `json:"chart"`
	ChartVersion string         `json:"chartVersion"`
	AppVersion   string         `json:"appVersion"`
	Values       map[string]any `json:"values"` // user-supplied values only
	Manifest     string         `json:"manifest"`
	Notes        string         `json:"notes"`
	Status       string         `json:"status"` // deployed | superseded | failed | uninstalled
	Description  string         `json:"description"`
	Updated      time.Time      `json:"updated"`
}

type HelmRelease struct {
	Name      string          `json:"name"`
	Namespace string          `json:"namespace"`
	Revisions []*HelmRevision `json:"revisions"`
}

func (r *HelmRelease) current() *HelmRevision {
	for i := len(r.Revisions) - 1; i >= 0; i-- {
		if r.Revisions[i].Status == "deployed" {
			return r.Revisions[i]
		}
	}
	if len(r.Revisions) == 0 {
		return nil
	}
	return r.Revisions[len(r.Revisions)-1]
}

func (r *HelmRelease) last() *HelmRevision { return r.Revisions[len(r.Revisions)-1] }

func (r *HelmRelease) revision(n int) *HelmRevision {
	for _, rev := range r.Revisions {
		if rev.Revision == n {
			return rev
		}
	}
	return nil
}

type helmChart struct {
	Repo, Name, Version, AppVersion, Description string
	Values                                       string
	Templates                                    map[string]string
	Readme                                       string
}

var helmRepoURLs = map[string]string{
	"kubelab":       "https://charts.kubelab.test",
	"ingress-nginx": "https://kubernetes.github.io/ingress-nginx",
}

func (c *Cluster) HelmRelease(ns, name string) *HelmRelease { return c.HelmReleases[key(ns, name)] }

func (c *Cluster) HelmReleasesIn(ns string) []*HelmRelease {
	out := []*HelmRelease{}
	for _, k := range sortedKeys(c.HelmReleases) {
		if r := c.HelmReleases[k]; ns == "" || r.Namespace == ns {
			out = append(out, r)
		}
	}
	return out
}

// ---------------------------------------------------------------- args

type helmArgs struct {
	pos        []string
	flags      map[string][]string
	bools      map[string]bool
	explicitNS bool
}

var helmValueFlags = map[string]string{"-n": "namespace", "--namespace": "namespace", "-f": "values", "--values": "values", "--set": "set", "--set-string": "set-string",
	"--version": "version", "-o": "output", "--output": "output", "--revision": "revision", "-s": "show-only", "--show-only": "show-only", "--timeout": "timeout", "--max": "max",
	"--description": "description", "--kube-context": "kube-context"}

var helmBoolFlags = map[string]string{"--create-namespace": "create-namespace", "--dry-run": "dry-run", "--wait": "wait", "--atomic": "atomic", "--reuse-values": "reuse-values",
	"--reset-values": "reset-values", "-A": "all-namespaces", "--all-namespaces": "all-namespaces", "-a": "all", "--all": "all", "--keep-history": "keep-history",
	"-i": "install", "--install": "install", "--debug": "debug", "--versions": "versions", "-h": "help", "--help": "help", "--force-update": "force-update", "--short": "short"}

func parseHelmArgs(tokens []string) (*helmArgs, error) {
	a := &helmArgs{flags: map[string][]string{}, bools: map[string]bool{}}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if !strings.HasPrefix(t, "-") || t == "-" {
			a.pos = append(a.pos, t)
			continue
		}
		name, val, hasVal := t, "", false
		if eq := strings.Index(t, "="); eq > 0 {
			name, val, hasVal = t[:eq], t[eq+1:], true
		}
		if canon, ok := helmValueFlags[name]; ok {
			if !hasVal {
				if i+1 >= len(tokens) {
					return nil, errf("Error: flag needs an argument: %s", name)
				}
				i++
				val = tokens[i]
			}
			a.flags[canon] = append(a.flags[canon], val)
			if canon == "namespace" {
				a.explicitNS = true
			}
			continue
		}
		if canon, ok := helmBoolFlags[name]; ok {
			if hasVal && (val == "false" || val == "0") {
				continue
			}
			a.bools[canon] = true
			continue
		}
		return nil, errf("Error: unknown flag: %s", name)
	}
	return a, nil
}

func (a *helmArgs) get(k string) string {
	if v := a.flags[k]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

// ---------------------------------------------------------------- values

func deepMerge(dst, src map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range dst {
		out[k] = v
	}
	for k, v := range src {
		if sm, ok := v.(map[string]any); ok {
			if dm, ok := out[k].(map[string]any); ok {
				out[k] = deepMerge(dm, sm)
				continue
			}
		}
		if v == nil {
			delete(out, k) // null removes a default, like Helm
			continue
		}
		out[k] = v
	}
	return out
}

func deepCopyValues(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return deepMerge(map[string]any{}, m)
}

func parseYAMLValues(src, name string) (map[string]any, error) {
	out := map[string]any{}
	if strings.TrimSpace(src) == "" {
		return out, nil
	}
	if err := yaml.Unmarshal([]byte(src), &out); err != nil {
		return nil, errf("Error: failed to parse %s: %v", name, err)
	}
	return normalizeValues(out).(map[string]any), nil
}

// normalizeValues converts yaml's map[string]interface{} trees to plain maps.
func normalizeValues(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalizeValues(x)
		}
		return t
	case map[any]any:
		m := map[string]any{}
		for k, x := range t {
			m[fmt.Sprint(k)] = normalizeValues(x)
		}
		return m
	case []any:
		for i := range t {
			t[i] = normalizeValues(t[i])
		}
		return t
	}
	return v
}

func setValue(m map[string]any, path, raw string, asString bool) error {
	parts := strings.Split(path, ".")
	cur := m
	for i, p := range parts {
		if p == "" {
			return errf("Error: failed parsing --set data: key %q has no value", path)
		}
		if i == len(parts)-1 {
			var v any = raw
			if !asString {
				switch {
				case raw == "true":
					v = true
				case raw == "false":
					v = false
				case raw == "null":
					v = nil
				default:
					if n, err := strconv.ParseInt(raw, 10, 64); err == nil && !strings.HasPrefix(raw, "0") || raw == "0" {
						v = n
					}
				}
			}
			cur[p] = v
			return nil
		}
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	return nil
}

// userValues merges -f files and --set flags (in that order).
func (c *Cluster) userValues(a *helmArgs) (map[string]any, error) {
	vals := map[string]any{}
	for _, f := range a.flags["values"] {
		src, ok := c.Files[f]
		if !ok {
			return nil, errf("Error: open %s: no such file or directory (create it in the YAML editor tab)", f)
		}
		m, err := parseYAMLValues(src, f)
		if err != nil {
			return nil, err
		}
		vals = deepMerge(vals, m)
	}
	set := func(flag string, asString bool) error {
		for _, s := range a.flags[flag] {
			for _, kv := range splitSet(s) {
				k, v, ok := strings.Cut(kv, "=")
				if !ok {
					return errf("Error: failed parsing --%s data: key %q has no value", flag, kv)
				}
				over := map[string]any{}
				if err := setValue(over, k, v, asString); err != nil {
					return err
				}
				vals = deepMerge(vals, over)
				if v == "null" && !asString {
					// keep the explicit null so it removes the chart default
					setValueNull(vals, k)
				}
			}
		}
		return nil
	}
	if err := set("set", false); err != nil {
		return nil, err
	}
	if err := set("set-string", true); err != nil {
		return nil, err
	}
	return vals, nil
}

func setValueNull(m map[string]any, path string) {
	parts := strings.Split(path, ".")
	cur := m
	for i, p := range parts {
		if i == len(parts)-1 {
			cur[p] = nil
			return
		}
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
}

// splitSet splits "a=1,b=2" but keeps escaped commas ("a=x\,y").
func splitSet(s string) []string {
	out := []string{}
	cur := strings.Builder{}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == ',' {
			cur.WriteByte(',')
			i++
			continue
		}
		if s[i] == ',' {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func valuesYAML(v map[string]any) string {
	if len(v) == 0 {
		return "null"
	}
	b, _ := yaml.Marshal(v)
	return strings.TrimRight(string(b), "\n")
}

// ---------------------------------------------------------------- rendering

func toYAMLString(v any) string {
	if v == nil {
		return ""
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(b), "\n")
}

func indentText(n int, s string) string {
	pad := strings.Repeat(" ", n)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = pad + l
	}
	return strings.Join(lines, "\n")
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String, reflect.Map, reflect.Slice:
		return rv.Len() == 0
	case reflect.Bool:
		return !rv.Bool()
	case reflect.Int, reflect.Int64, reflect.Int32:
		return rv.Int() == 0
	case reflect.Float64:
		return rv.Float() == 0
	}
	return false
}

type renderedDoc struct {
	source  string
	content string
}

// renderChart renders every template of a chart for a release.
func renderChart(ch *helmChart, release, ns string, revision int, install bool, values map[string]any) ([]renderedDoc, string, error) {
	var tmpl *template.Template
	funcs := template.FuncMap{
		"default": func(d any, v ...any) any {
			if len(v) == 0 || isEmptyValue(v[0]) {
				return d
			}
			return v[0]
		},
		"quote":   func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
		"squote":  func(v any) string { return "'" + fmt.Sprint(v) + "'" },
		"toYaml":  toYAMLString,
		"nindent": func(n int, s string) string { return "\n" + indentText(n, s) },
		"indent":  indentText,
		"trunc": func(n int, s string) string {
			if len(s) > n {
				return s[:n]
			}
			return s
		},
		"trimSuffix": func(suf, s string) string { return strings.TrimSuffix(s, suf) },
		"trimPrefix": func(pre, s string) string { return strings.TrimPrefix(s, pre) },
		"upper":      strings.ToUpper,
		"lower":      strings.ToLower,
		"replace":    func(old, new, s string) string { return strings.ReplaceAll(s, old, new) },
		"contains":   func(sub, s string) bool { return strings.Contains(s, sub) },
		"b64enc":     func(v any) string { return base64.StdEncoding.EncodeToString([]byte(fmt.Sprint(v))) },
		"toString":   func(v any) string { return fmt.Sprint(v) },
		"int":        func(v any) int { n, _ := strconv.Atoi(fmt.Sprint(v)); return n },
		"empty":      isEmptyValue,
		"hasKey":     func(m map[string]any, k string) bool { _, ok := m[k]; return ok },
		"required": func(msg string, v any) (any, error) {
			if isEmptyValue(v) {
				return nil, fmt.Errorf("%s", msg)
			}
			return v, nil
		},
		"include": func(name string, data any) (string, error) {
			var b bytes.Buffer
			if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
				return "", err
			}
			return b.String(), nil
		},
	}
	tmpl = template.New(ch.Name).Funcs(funcs).Option("missingkey=zero")
	names := sortedKeys(ch.Templates)
	for _, n := range names {
		if _, err := tmpl.New(n).Parse(ch.Templates[n]); err != nil {
			return nil, "", errf("Error: parse error in %s: %v", n, err)
		}
	}
	data := map[string]any{
		"Values":  values,
		"Release": map[string]any{"Name": release, "Namespace": ns, "Revision": revision, "IsInstall": install, "IsUpgrade": !install, "Service": "Helm"},
		"Chart":   map[string]any{"Name": ch.Name, "Version": ch.Version, "AppVersion": ch.AppVersion},
	}
	docs := []renderedDoc{}
	notes := ""
	for _, n := range names {
		base := n[strings.LastIndex(n, "/")+1:]
		if strings.HasPrefix(base, "_") {
			continue
		}
		var b bytes.Buffer
		if err := tmpl.ExecuteTemplate(&b, n, data); err != nil {
			msg := err.Error()
			if i := strings.LastIndex(msg, ": "); i >= 0 && strings.Contains(msg, "error calling required") {
				msg = msg[i+2:]
			}
			return nil, "", errf("Error: execution error at (%s/%s): %s", ch.Name, n, msg)
		}
		out := strings.ReplaceAll(b.String(), "<no value>", "")
		if base == "NOTES.txt" {
			notes = strings.TrimSpace(out)
			continue
		}
		for _, doc := range strings.Split(out, "\n---") {
			if strings.TrimSpace(strings.Trim(doc, "-")) == "" {
				continue
			}
			docs = append(docs, renderedDoc{source: ch.Name + "/" + n, content: strings.Trim(doc, "\n")})
		}
	}
	return docs, notes, nil
}

func joinManifest(docs []renderedDoc) string {
	parts := []string{}
	for _, d := range docs {
		parts = append(parts, "---\n# Source: "+d.source+"\n"+d.content)
	}
	return strings.Join(parts, "\n")
}

// ---------------------------------------------------------------- charts

func (c *Cluster) findChart(ref, version string) (*helmChart, error) {
	repo, name, ok := strings.Cut(ref, "/")
	if !ok {
		if _, isFile := c.Files[ref]; isFile {
			return nil, errf("Error: %s is a file, not a chart. Charts in this lab come from repositories, e.g. kubelab/webapp", ref)
		}
		return nil, errf("Error: non-absolute URLs should be in form of repo_name/path_to_chart, got: %s", ref)
	}
	if _, added := c.HelmRepos[repo]; !added {
		if _, known := helmRepoURLs[repo]; known {
			return nil, errf("Error: repo %s not found. Add it first: helm repo add %s %s", repo, repo, helmRepoURLs[repo])
		}
		return nil, errf("Error: repo %s not found", repo)
	}
	var best *helmChart
	for i := range helmCharts {
		ch := &helmCharts[i]
		if ch.Repo != repo || ch.Name != name {
			continue
		}
		if version != "" && ch.Version != version {
			continue
		}
		if best == nil || versionLess(best.Version, ch.Version) {
			best = ch
		}
	}
	if best == nil {
		if version != "" {
			return nil, errf("Error: chart %q matching %s not found in %s index. (try 'helm repo update')", name, version, repo)
		}
		return nil, errf("Error: chart %q not found in %s index. (try 'helm search repo %s')", name, repo, repo)
	}
	return best, nil
}

func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

// ---------------------------------------------------------------- deploy

const helmManagedBy = "app.kubernetes.io/managed-by"

type helmObject struct {
	o  ParsedObject
	ns string
}

// parseRendered validates the rendered documents as Kubernetes manifests.
func (c *Cluster) parseRendered(docs []renderedDoc, ns string) ([]helmObject, error) {
	out := []helmObject{}
	for _, d := range docs {
		objs, verrs := ParseManifests(d.content)
		if len(verrs) > 0 {
			return nil, errf("Error: unable to build kubernetes objects from release manifest: %s: %s", d.source, verrs[0].String())
		}
		for _, o := range objs {
			ons := ""
			if !clusterScoped[resourceForKind[o.Kind]] {
				ons = orDefault(o.Namespace, ns)
			}
			out = append(out, helmObject{o, ons})
		}
	}
	return out, nil
}

func releaseOwner(m *ObjectMeta) string {
	if m == nil || m.Annotations == nil {
		return ""
	}
	return m.Annotations["meta.helm.sh/release-namespace"] + "/" + m.Annotations["meta.helm.sh/release-name"]
}

// deployObjects applies a release's objects and removes the ones the
// previous revision had that the new one doesn't.
func (c *Cluster) deployObjects(rel *HelmRelease, objs []helmObject, previous string) error {
	owner := rel.Namespace + "/" + rel.Name
	for _, ho := range objs {
		res := resourceForKind[ho.o.Kind]
		if m := c.metaOf(res, ho.ns, ho.o.Name); m != nil && releaseOwner(m) != owner {
			return errf("Unable to continue with install: %s %q in namespace %q exists and cannot be imported into the current release: invalid ownership metadata; annotation validation error: missing key \"meta.helm.sh/release-name\": must be set to %q", ho.o.Kind, ho.o.Name, ho.ns, rel.Name)
		}
	}
	for _, ho := range objs {
		if ho.ns != "" && !c.namespaceExists(ho.ns) {
			return errf("namespaces %q not found", ho.ns)
		}
		if _, err := c.applyObject(ho.o, ho.ns, "apply"); err != nil {
			return errf("%s", strings.TrimPrefix(err.Error(), "Error from server "))
		}
		if m := c.metaOf(resourceForKind[ho.o.Kind], ho.ns, ho.o.Name); m != nil {
			if m.Labels == nil {
				m.Labels = map[string]string{}
			}
			m.Labels[helmManagedBy] = "Helm"
			if m.Annotations == nil {
				m.Annotations = map[string]string{}
			}
			m.Annotations["meta.helm.sh/release-name"] = rel.Name
			m.Annotations["meta.helm.sh/release-namespace"] = rel.Namespace
		}
		c.Reconcile()
	}
	if previous != "" {
		keep := map[string]bool{}
		for _, ho := range objs {
			keep[resourceForKind[ho.o.Kind]+"|"+ho.ns+"|"+ho.o.Name] = true
		}
		old, _ := c.parseRendered([]renderedDoc{{content: previous}}, rel.Namespace)
		for _, ho := range old {
			res := resourceForKind[ho.o.Kind]
			if !keep[res+"|"+ho.ns+"|"+ho.o.Name] {
				_, _ = c.deleteOne(res, ho.ns, ho.o.Name)
			}
		}
	}
	return nil
}

func (c *Cluster) workloadsReady(objs []helmObject) (bool, string) {
	for _, ho := range objs {
		switch ho.o.Kind {
		case "Deployment":
			if d := c.Deployment(ho.ns, ho.o.Name); d != nil && (d.Status.AvailableReplicas < d.Spec.Replicas || c.rolloutInProgress(d)) {
				return false, fmt.Sprintf("Deployment is not ready: %s/%s. %d out of %d expected pods are ready", ho.ns, ho.o.Name, d.Status.AvailableReplicas, d.Spec.Replicas)
			}
		case "StatefulSet":
			if s := c.StatefulSet(ho.ns, ho.o.Name); s != nil && s.Status.ReadyReplicas < s.Spec.Replicas {
				return false, fmt.Sprintf("StatefulSet is not ready: %s/%s. %d out of %d expected pods are ready", ho.ns, ho.o.Name, s.Status.ReadyReplicas, s.Spec.Replicas)
			}
		}
	}
	return true, ""
}

// releaseSecret mirrors Helm's storage driver: one Secret per revision.
func (c *Cluster) releaseSecret(rel *HelmRelease, rev *HelmRevision) {
	name := fmt.Sprintf("sh.helm.release.v1.%s.v%d", rel.Name, rev.Revision)
	s := c.Secret(rel.Namespace, name)
	if s == nil {
		s = &Secret{Metadata: c.newMeta(rel.Namespace, name), Type: "helm.sh/release.v1", Data: map[string]string{}}
		c.Secrets[key(rel.Namespace, name)] = s
	}
	s.Metadata.Labels = map[string]string{"name": rel.Name, "owner": "helm", "status": rev.Status, "version": strconv.Itoa(rev.Revision)}
	s.Data["release"] = "H4sIAAAAAAAC/+y9" + hashString(rel.Name+rev.Manifest, 24) + "... (gzip+base64 release record: chart, values, manifest)"
}

func (c *Cluster) syncReleaseSecrets(rel *HelmRelease) {
	for _, rev := range rel.Revisions {
		c.releaseSecret(rel, rev)
	}
}

func (c *Cluster) helmStatusText(rel *HelmRelease, rev *HelmRevision, notes bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "NAME: %s\nLAST DEPLOYED: %s\nNAMESPACE: %s\nSTATUS: %s\nREVISION: %d\nTEST SUITE: None", rel.Name, rev.Updated.Format("Mon Jan _2 15:04:05 2006"), rel.Namespace, rev.Status, rev.Revision)
	if notes && rev.Notes != "" {
		b.WriteString("\nNOTES:\n" + rev.Notes)
	}
	return b.String()
}

// ---------------------------------------------------------------- commands

func (c *Cluster) helm(tokens []string) (string, error) {
	if len(tokens) == 0 {
		return helmUsage, nil
	}
	a, err := parseHelmArgs(tokens[1:])
	if err != nil {
		return "", err
	}
	if a.bools["help"] {
		return helmUsage, nil
	}
	ns := orDefault(a.get("namespace"), c.CurrentNamespace)
	switch tokens[0] {
	case "version":
		return fmt.Sprintf("version.BuildInfo{Version:%q, GitCommit:\"kubelab\", GitTreeState:\"clean\", GoVersion:\"go1.22.7\"} (simulated)", helmVersion), nil
	case "repo":
		return c.helmRepo(a)
	case "search":
		return c.helmSearch(a)
	case "show", "inspect":
		return c.helmShow(a)
	case "template":
		return c.helmTemplate(a, ns)
	case "install":
		return c.helmInstall(a, ns, false)
	case "upgrade":
		return c.helmInstall(a, ns, true)
	case "rollback":
		return c.helmRollback(a, ns)
	case "uninstall", "delete", "un", "del":
		return c.helmUninstall(a, ns)
	case "list", "ls":
		return c.helmList(a, ns)
	case "history", "hist":
		return c.helmHistory(a, ns)
	case "status":
		rel, err := c.needRelease(a, ns)
		if err != nil {
			return "", err
		}
		return c.helmStatusText(rel, rel.last(), true), nil
	case "get":
		return c.helmGet(a, ns)
	case "lint", "package", "create", "pull", "push", "dependency", "plugin", "registry", "env", "test", "verify":
		return "", errf("Error: 'helm %s' is not supported in this lab. Supported: repo, search, show, template, install, upgrade, rollback, history, list, status, get, uninstall", tokens[0])
	}
	return "", errf("Error: unknown command %q for \"helm\"\nRun 'helm --help' for usage.", tokens[0])
}

const helmUsage = `The Kubernetes package manager (simulated Helm ` + helmVersion + `)

Common actions:
  helm repo add kubelab https://charts.kubelab.test   add a chart repository
  helm search repo kubelab                            list charts in added repositories
  helm show values kubelab/webapp                     show a chart's default values
  helm template shop kubelab/webapp --set replicaCount=3   render without installing
  helm install shop kubelab/webapp -f my-values.yaml  install a release
  helm upgrade shop kubelab/webapp --set image.tag=1.27   upgrade a release
  helm history shop / helm rollback shop 1            inspect and roll back revisions
  helm list / helm status shop / helm get values shop
  helm uninstall shop

Flags: -n NAMESPACE, -f FILE, --set k=v, --version, --create-namespace, --reuse-values, --wait, --atomic, --dry-run`

func (c *Cluster) helmRepo(a *helmArgs) (string, error) {
	if len(a.pos) == 0 {
		return "", errf("Error: expected a repo subcommand: add, list, update, remove")
	}
	switch a.pos[0] {
	case "add":
		if len(a.pos) < 3 {
			return "", errf("Error: \"helm repo add\" requires 2 arguments: NAME URL")
		}
		name, u := a.pos[1], strings.TrimRight(a.pos[2], "/")
		known := ""
		for n, url := range helmRepoURLs {
			if url == u {
				known = n
			}
		}
		if known == "" {
			return "", errf("Error: looks like %q is not a valid chart repository or cannot be reached (this lab can reach: %s)", u, strings.Join(func() []string {
				out := []string{}
				for _, n := range sortedKeys(helmRepoURLs) {
					out = append(out, helmRepoURLs[n])
				}
				return out
			}(), ", "))
		}
		if cur, ok := c.HelmRepos[name]; ok {
			if cur == u {
				return fmt.Sprintf("%q already exists with the same configuration, skipping", name), nil
			}
			if !a.bools["force-update"] {
				return "", errf("Error: repository name (%s) already exists, please specify a different name", name)
			}
		}
		if name != known {
			return "", errf("Error: in this lab, add %s under its usual name: helm repo add %s %s", u, known, u)
		}
		c.HelmRepos[name] = u
		return fmt.Sprintf("%q has been added to your repositories", name), nil
	case "list", "ls":
		if len(c.HelmRepos) == 0 {
			return "", errf("Error: no repositories to show")
		}
		rows := [][]string{}
		for _, n := range sortedKeys(c.HelmRepos) {
			rows = append(rows, []string{n, c.HelmRepos[n]})
		}
		return table([]string{"NAME", "URL"}, rows, false), nil
	case "update", "up":
		if len(c.HelmRepos) == 0 {
			return "", errf("Error: no repositories found. You must add one before updating")
		}
		lines := []string{"Hang tight while we grab the latest from your chart repositories..."}
		for _, n := range sortedKeys(c.HelmRepos) {
			lines = append(lines, fmt.Sprintf("...Successfully got an update from the %q chart repository", n))
		}
		return strings.Join(append(lines, "Update Complete. ⎈Happy Helming!⎈"), "\n"), nil
	case "remove", "rm":
		if len(a.pos) < 2 {
			return "", errf("Error: requires at least 1 argument: NAME")
		}
		if _, ok := c.HelmRepos[a.pos[1]]; !ok {
			return "", errf("Error: no repo named %q found", a.pos[1])
		}
		delete(c.HelmRepos, a.pos[1])
		return fmt.Sprintf("%q has been removed from your repositories", a.pos[1]), nil
	}
	return "", errf("Error: unknown repo subcommand %q", a.pos[0])
}

func (c *Cluster) helmSearch(a *helmArgs) (string, error) {
	if len(a.pos) == 0 || a.pos[0] != "repo" {
		return "", errf("Error: this lab supports 'helm search repo [KEYWORD]' (Artifact Hub search needs the internet)")
	}
	if len(c.HelmRepos) == 0 {
		return "", errf("Error: no repositories configured")
	}
	kw := ""
	if len(a.pos) > 1 {
		kw = strings.ToLower(a.pos[1])
	}
	rows := [][]string{}
	latest := map[string]*helmChart{}
	for i := range helmCharts {
		ch := &helmCharts[i]
		if _, ok := c.HelmRepos[ch.Repo]; !ok {
			continue
		}
		full := ch.Repo + "/" + ch.Name
		if kw != "" && !strings.Contains(strings.ToLower(full+" "+ch.Description), kw) {
			continue
		}
		if a.bools["versions"] {
			rows = append(rows, []string{full, ch.Version, ch.AppVersion, ch.Description})
			continue
		}
		if l := latest[full]; l == nil || versionLess(l.Version, ch.Version) {
			latest[full] = ch
		}
	}
	for _, k := range sortedKeys(latest) {
		ch := latest[k]
		rows = append(rows, []string{k, ch.Version, ch.AppVersion, ch.Description})
	}
	if len(rows) == 0 {
		return "No results found", nil
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i][0] != rows[j][0] {
			return rows[i][0] < rows[j][0]
		}
		return versionLess(rows[j][1], rows[i][1])
	})
	return table([]string{"NAME", "CHART VERSION", "APP VERSION", "DESCRIPTION"}, rows, false), nil
}

func chartYAML(ch *helmChart) string {
	return fmt.Sprintf("apiVersion: v2\nappVersion: %q\ndescription: %s\nname: %s\ntype: application\nversion: %s", ch.AppVersion, ch.Description, ch.Name, ch.Version)
}

func (c *Cluster) helmShow(a *helmArgs) (string, error) {
	if len(a.pos) < 2 {
		return "", errf("Error: usage: helm show chart|values|readme|all CHART")
	}
	ch, err := c.findChart(a.pos[1], a.get("version"))
	if err != nil {
		return "", err
	}
	switch a.pos[0] {
	case "chart":
		return chartYAML(ch), nil
	case "values":
		return strings.TrimRight(ch.Values, "\n"), nil
	case "readme":
		return strings.TrimRight(ch.Readme, "\n"), nil
	case "all":
		return chartYAML(ch) + "\n\n---\n" + strings.TrimRight(ch.Values, "\n") + "\n\n---\n" + strings.TrimRight(ch.Readme, "\n"), nil
	}
	return "", errf("Error: unknown show subcommand %q (chart, values, readme, all)", a.pos[0])
}

func (c *Cluster) renderFor(a *helmArgs, ch *helmChart, release, ns string, revision int, install bool, user map[string]any) ([]renderedDoc, string, map[string]any, error) {
	defaults, err := parseYAMLValues(ch.Values, "values.yaml")
	if err != nil {
		return nil, "", nil, err
	}
	vals := deepMerge(defaults, user)
	docs, notes, err := renderChart(ch, release, ns, revision, install, vals)
	return docs, notes, vals, err
}

func (c *Cluster) helmTemplate(a *helmArgs, ns string) (string, error) {
	if len(a.pos) < 2 {
		return "", errf("Error: usage: helm template RELEASE CHART [-f values.yaml] [--set key=value]")
	}
	ch, err := c.findChart(a.pos[1], a.get("version"))
	if err != nil {
		return "", err
	}
	user, err := c.userValues(a)
	if err != nil {
		return "", err
	}
	docs, _, _, err := c.renderFor(a, ch, a.pos[0], ns, 1, true, user)
	if err != nil {
		return "", err
	}
	if only := a.flags["show-only"]; len(only) > 0 {
		filtered := []renderedDoc{}
		for _, d := range docs {
			for _, o := range only {
				if strings.TrimPrefix(d.source, ch.Name+"/") == o {
					filtered = append(filtered, d)
				}
			}
		}
		if len(filtered) == 0 {
			return "", errf("Error: could not find template %s in chart", strings.Join(only, ", "))
		}
		docs = filtered
	}
	if _, err := c.parseRendered(docs, ns); err != nil {
		return joinManifest(docs), err
	}
	return joinManifest(docs), nil
}

func validReleaseName(n string) bool {
	return len(n) <= 53 && dnsLabel.MatchString(n)
}

func (c *Cluster) helmInstall(a *helmArgs, ns string, upgrade bool) (string, error) {
	verb := "INSTALLATION"
	if upgrade {
		verb = "UPGRADE"
	}
	if len(a.pos) < 2 {
		if upgrade {
			return "", errf("Error: \"helm upgrade\" requires 2 arguments: RELEASE CHART")
		}
		return "", errf("Error: INSTALLATION FAILED: must either provide a name or specify --generate-name (usage: helm install RELEASE CHART)")
	}
	name, chartRef := a.pos[0], a.pos[1]
	if !validReleaseName(name) {
		return "", errf("Error: %s FAILED: invalid release name %q: names must be lowercase letters, digits and '-', at most 53 characters", verb, name)
	}
	if !c.namespaceExists(ns) {
		if !a.bools["create-namespace"] {
			return "", errf("Error: %s FAILED: create: failed to create: namespaces %q not found (add --create-namespace)", verb, ns)
		}
		if !a.bools["dry-run"] {
			c.Namespaces[ns] = &Namespace{Metadata: c.newMeta("", ns)}
		}
	}
	rel := c.HelmRelease(ns, name)
	if upgrade && rel == nil && !a.bools["install"] {
		return "", errf("Error: UPGRADE FAILED: %q has no deployed releases", name)
	}
	install := rel == nil || rel.current().Status == "uninstalled"
	if !upgrade && rel != nil && rel.current().Status != "uninstalled" {
		return "", errf("Error: INSTALLATION FAILED: cannot re-use a name that is still in use")
	}
	ch, err := c.findChart(chartRef, a.get("version"))
	if err != nil {
		return "", errf("%s", strings.Replace(err.Error(), "Error: ", "Error: "+verb+" FAILED: ", 1))
	}
	user, err := c.userValues(a)
	if err != nil {
		return "", err
	}
	previous := ""
	if rel != nil && !install {
		cur := rel.current()
		previous = cur.Manifest
		if a.bools["reuse-values"] && !a.bools["reset-values"] {
			user = deepMerge(cur.Values, user)
		}
	}
	revision := 1
	if rel != nil {
		revision = rel.last().Revision + 1
	}
	docs, notes, _, err := c.renderFor(a, ch, name, ns, revision, install, user)
	if err != nil {
		return "", errf("%s", strings.Replace(err.Error(), "Error: ", "Error: "+verb+" FAILED: ", 1))
	}
	objs, err := c.parseRendered(docs, ns)
	if err != nil {
		return "", errf("%s", strings.Replace(err.Error(), "Error: ", "Error: "+verb+" FAILED: ", 1))
	}
	manifest := joinManifest(docs)
	rev := &HelmRevision{Revision: revision, Chart: ch.Name, ChartVersion: ch.Version, AppVersion: ch.AppVersion, Values: deepCopyValues(user),
		Manifest: manifest, Notes: notes, Status: "deployed", Updated: c.now()}
	rev.Description = "Install complete"
	if !install {
		rev.Description = "Upgrade complete"
	}
	if a.bools["dry-run"] {
		rev.Status = "pending-install"
		if !install {
			rev.Status = "pending-upgrade"
		}
		tmp := &HelmRelease{Name: name, Namespace: ns}
		return c.helmStatusText(tmp, rev, true) + "\nHOOKS:\nMANIFEST:\n" + manifest, nil
	}
	if rel == nil {
		rel = &HelmRelease{Name: name, Namespace: ns}
		c.HelmReleases[key(ns, name)] = rel
	}
	prevCurrent := rel.current()
	if err := c.deployObjects(rel, objs, previous); err != nil {
		rev.Status = "failed"
		if upgrade {
			rev.Description = "Upgrade \"" + name + "\" failed: " + err.Error()
		} else {
			rev.Description = "Release \"" + name + "\" failed: " + err.Error()
		}
		rel.Revisions = append(rel.Revisions, rev)
		c.syncReleaseSecrets(rel)
		return "", errf("Error: %s FAILED: %v", verb, err)
	}
	if a.bools["wait"] || a.bools["atomic"] {
		c.Settle()
		if ok, why := c.workloadsReady(objs); !ok {
			rev.Status = "failed"
			rev.Description = fmt.Sprintf("Release %q failed: context deadline exceeded (%s)", name, why)
			rel.Revisions = append(rel.Revisions, rev)
			if a.bools["atomic"] {
				if prevCurrent != nil && !install {
					_ = c.rollbackTo(rel, prevCurrent, fmt.Sprintf("Rollback to %d", prevCurrent.Revision))
					c.syncReleaseSecrets(rel)
					return "", errf("Error: UPGRADE FAILED: release %s failed, and has been rolled back due to atomic being set: context deadline exceeded (%s)", name, why)
				}
				_ = c.deleteRelease(rel)
				delete(c.HelmReleases, key(ns, name))
				return "", errf("Error: INSTALLATION FAILED: release %s failed, and has been uninstalled due to atomic being set: context deadline exceeded (%s)", name, why)
			}
			if prevCurrent != nil && !install {
				prevCurrent.Status = "superseded"
			}
			c.syncReleaseSecrets(rel)
			return "", errf("Error: %s FAILED: context deadline exceeded (%s)", verb, why)
		}
	}
	for _, r := range rel.Revisions {
		if r.Status == "deployed" {
			r.Status = "superseded"
		}
	}
	rel.Revisions = append(rel.Revisions, rev)
	c.syncReleaseSecrets(rel)
	out := c.helmStatusText(rel, rev, true)
	if !install {
		out = fmt.Sprintf("Release %q has been upgraded. Happy Helming!\n", name) + out
	}
	return out, nil
}

// rollbackTo re-deploys an earlier revision as a new revision.
func (c *Cluster) rollbackTo(rel *HelmRelease, target *HelmRevision, desc string) error {
	cur := rel.current()
	objs, err := c.parseRendered([]renderedDoc{{content: target.Manifest}}, rel.Namespace)
	if err != nil {
		return err
	}
	prev := ""
	if cur != nil {
		prev = cur.Manifest
	}
	if err := c.deployObjects(rel, objs, prev); err != nil {
		return err
	}
	for _, r := range rel.Revisions {
		if r.Status == "deployed" {
			r.Status = "superseded"
		}
	}
	rev := &HelmRevision{Revision: rel.last().Revision + 1, Chart: target.Chart, ChartVersion: target.ChartVersion, AppVersion: target.AppVersion,
		Values: deepCopyValues(target.Values), Manifest: target.Manifest, Notes: target.Notes, Status: "deployed", Description: desc, Updated: c.now()}
	rel.Revisions = append(rel.Revisions, rev)
	return nil
}

func (c *Cluster) needRelease(a *helmArgs, ns string) (*HelmRelease, error) {
	if len(a.pos) == 0 {
		return nil, errf("Error: release name is required")
	}
	rel := c.HelmRelease(ns, a.pos[0])
	if rel == nil {
		return nil, errf("Error: release: not found")
	}
	return rel, nil
}

func (c *Cluster) helmRollback(a *helmArgs, ns string) (string, error) {
	rel, err := c.needRelease(a, ns)
	if err != nil {
		return "", err
	}
	var target *HelmRevision
	if len(a.pos) > 1 {
		n, err := strconv.Atoi(a.pos[1])
		if err != nil {
			return "", errf("Error: invalid revision %q", a.pos[1])
		}
		if target = rel.revision(n); target == nil {
			return "", errf("Error: release has no %d version", n)
		}
	} else {
		cur := rel.current()
		for i := len(rel.Revisions) - 1; i >= 0; i-- {
			if r := rel.Revisions[i]; r.Revision < cur.Revision && (r.Status == "superseded" || r.Status == "deployed") {
				target = r
				break
			}
		}
		if target == nil {
			return "", errf("Error: no revision for release %q to roll back to", rel.Name)
		}
	}
	if err := c.rollbackTo(rel, target, fmt.Sprintf("Rollback to %d", target.Revision)); err != nil {
		return "", errf("Error: %v", err)
	}
	c.syncReleaseSecrets(rel)
	return "Rollback was a success! Happy Helming!", nil
}

func (c *Cluster) deleteRelease(rel *HelmRelease) []string {
	lines := []string{}
	cur := rel.current()
	if cur == nil {
		return lines
	}
	objs, _ := c.parseRendered([]renderedDoc{{content: cur.Manifest}}, rel.Namespace)
	for i := len(objs) - 1; i >= 0; i-- {
		ho := objs[i]
		if _, err := c.deleteOne(resourceForKind[ho.o.Kind], ho.ns, ho.o.Name); err == nil {
			lines = append(lines, ho.o.Kind+"/"+ho.o.Name)
		}
	}
	for _, r := range rel.Revisions {
		delete(c.Secrets, key(rel.Namespace, fmt.Sprintf("sh.helm.release.v1.%s.v%d", rel.Name, r.Revision)))
	}
	return lines
}

func (c *Cluster) helmUninstall(a *helmArgs, ns string) (string, error) {
	rel, err := c.needRelease(a, ns)
	if err != nil {
		return "", errf("Error: uninstall: Release not loaded: %s: release: not found", strings.Join(a.pos, " "))
	}
	c.deleteRelease(rel)
	if a.bools["keep-history"] {
		cur := rel.current()
		cur.Status, cur.Description = "uninstalled", "Uninstallation complete"
		c.syncReleaseSecrets(rel)
	} else {
		delete(c.HelmReleases, key(ns, rel.Name))
	}
	return fmt.Sprintf("release %q uninstalled", rel.Name), nil
}

func (c *Cluster) helmList(a *helmArgs, ns string) (string, error) {
	filter := ns
	if a.bools["all-namespaces"] {
		filter = ""
	}
	rows := [][]string{}
	for _, rel := range c.HelmReleasesIn(filter) {
		rev := rel.last()
		if rev.Status == "uninstalled" && !a.bools["all"] {
			continue
		}
		rows = append(rows, []string{rel.Name, rel.Namespace, strconv.Itoa(rev.Revision), rev.Updated.Format("2006-01-02 15:04:05.000000 -0700 MST"), rev.Status, rev.Chart + "-" + rev.ChartVersion, rev.AppVersion})
	}
	if a.bools["short"] {
		names := []string{}
		for _, r := range rows {
			names = append(names, r[0])
		}
		return strings.Join(names, "\n"), nil
	}
	return table([]string{"NAME", "NAMESPACE", "REVISION", "UPDATED", "STATUS", "CHART", "APP VERSION"}, rows, false), nil
}

func (c *Cluster) helmHistory(a *helmArgs, ns string) (string, error) {
	rel, err := c.needRelease(a, ns)
	if err != nil {
		return "", err
	}
	rows := [][]string{}
	for _, r := range rel.Revisions {
		rows = append(rows, []string{strconv.Itoa(r.Revision), r.Updated.Format("Mon Jan _2 15:04:05 2006"), r.Status, r.Chart + "-" + r.ChartVersion, r.AppVersion, r.Description})
	}
	return table([]string{"REVISION", "UPDATED", "STATUS", "CHART", "APP VERSION", "DESCRIPTION"}, rows, false), nil
}

func (c *Cluster) helmGet(a *helmArgs, ns string) (string, error) {
	if len(a.pos) < 2 {
		return "", errf("Error: usage: helm get values|manifest|notes|all RELEASE")
	}
	sub := a.pos[0]
	rel := c.HelmRelease(ns, a.pos[1])
	if rel == nil {
		return "", errf("Error: release: not found")
	}
	rev := rel.last()
	if r := a.get("revision"); r != "" {
		n, _ := strconv.Atoi(r)
		if rev = rel.revision(n); rev == nil {
			return "", errf("Error: release: not found (no revision %s)", r)
		}
	}
	switch sub {
	case "values":
		if a.bools["all"] {
			for i := range helmCharts {
				hc := &helmCharts[i]
				if hc.Name == rev.Chart && hc.Version == rev.ChartVersion {
					defaults, _ := parseYAMLValues(hc.Values, "values.yaml")
					return "COMPUTED VALUES:\n" + valuesYAML(deepMerge(defaults, rev.Values)), nil
				}
			}
		}
		return "USER-SUPPLIED VALUES:\n" + valuesYAML(rev.Values), nil
	case "manifest":
		return rev.Manifest, nil
	case "notes":
		return "NOTES:\n" + rev.Notes, nil
	case "all":
		return c.helmStatusText(rel, rev, true) + "\nUSER-SUPPLIED VALUES:\n" + valuesYAML(rev.Values) + "\n\nMANIFEST:\n" + rev.Manifest, nil
	}
	return "", errf("Error: unknown get subcommand %q (values, manifest, notes, all)", sub)
}

// ---------------------------------------------------------------- view

// ReleaseView summarises a Helm release for the Cluster Explorer.
type ReleaseView struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Revision   int    `json:"revision"`
	Status     string `json:"status"`
	Chart      string `json:"chart"`
	AppVersion string `json:"appVersion"`
}

func (c *Cluster) releaseViews() []ReleaseView {
	out := []ReleaseView{}
	for _, r := range c.HelmReleasesIn("") {
		rev := r.last()
		out = append(out, ReleaseView{r.Name, r.Namespace, rev.Revision, rev.Status, rev.Chart + "-" + rev.ChartVersion, rev.AppVersion})
	}
	return out
}
