package simulator

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Admission mirrors the API server plugins that matter for resource
// management: LimitRanger fills in default requests and limits and enforces
// min/max, then ResourceQuota rejects objects that would exceed a
// namespace's budget. Both run when an object is created, so a Deployment
// whose Pods are rejected keeps running its old Pods and reports FailedCreate.

type LimitRangeItem struct {
	Type                 string            `json:"type"` // Container | Pod | PersistentVolumeClaim
	Default              map[string]string `json:"default,omitempty"`
	DefaultRequest       map[string]string `json:"defaultRequest,omitempty"`
	Min                  map[string]string `json:"min,omitempty"`
	Max                  map[string]string `json:"max,omitempty"`
	MaxLimitRequestRatio map[string]string `json:"maxLimitRequestRatio,omitempty"`
}

type LimitRange struct {
	Metadata ObjectMeta       `json:"metadata"`
	Limits   []LimitRangeItem `json:"limits"`
}

type ResourceQuota struct {
	Metadata ObjectMeta        `json:"metadata"`
	Hard     map[string]string `json:"hard"`
}

// quotaCounts maps object-count quota keys to the resource they count.
var quotaCounts = map[string]string{
	"pods": "pods", "services": "services", "configmaps": "configmaps", "secrets": "secrets",
	"persistentvolumeclaims": "persistentvolumeclaims",
	"count/pods":             "pods", "count/services": "services", "count/configmaps": "configmaps", "count/secrets": "secrets",
	"count/persistentvolumeclaims": "persistentvolumeclaims", "count/deployments.apps": "deployments",
	"count/replicasets.apps": "replicasets", "count/statefulsets.apps": "statefulsets",
}

var quotaCompute = map[string]bool{
	"requests.cpu": true, "requests.memory": true, "limits.cpu": true, "limits.memory": true,
	"cpu": true, "memory": true, "requests.storage": true,
}

func validQuotaKey(k string) bool { _, ok := quotaCounts[k]; return ok || quotaCompute[k] }

// quantity converts a resource value to an integer in base units:
// millicores for cpu, bytes for memory and storage, a plain count otherwise.
func quantity(resource, v string) int64 {
	switch {
	case strings.HasSuffix(resource, "cpu"):
		return int64(parseCPU(v))
	case strings.HasSuffix(resource, "memory") || strings.HasSuffix(resource, "storage"):
		return storageBytes(v)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

func validQuantityFor(resource, v string) bool {
	switch {
	case strings.HasSuffix(resource, "cpu"):
		return ValidQuantity("cpu", v) && parseCPU(v) >= 0
	case strings.HasSuffix(resource, "memory") || strings.HasSuffix(resource, "storage"):
		return storageBytes(v) >= 0
	}
	return quantity(resource, v) >= 0
}

// formatQuantity renders base units the way kubectl prints them.
func formatQuantity(resource string, n int64) string {
	switch {
	case strings.HasSuffix(resource, "cpu"):
		if n%1000 == 0 {
			return strconv.FormatInt(n/1000, 10)
		}
		return fmt.Sprintf("%dm", n)
	case strings.HasSuffix(resource, "memory") || strings.HasSuffix(resource, "storage"):
		switch {
		case n == 0:
			return "0"
		case n%(1<<30) == 0:
			return fmt.Sprintf("%dGi", n>>30)
		case n%(1<<20) == 0:
			return fmt.Sprintf("%dMi", n>>20)
		case n%(1<<10) == 0:
			return fmt.Sprintf("%dKi", n>>10)
		}
	}
	return strconv.FormatInt(n, 10)
}

func (c *Cluster) LimitRangesIn(ns string) []*LimitRange {
	out := []*LimitRange{}
	for _, k := range sortedKeys(c.LimitRanges) {
		if l := c.LimitRanges[k]; ns == "" || l.Metadata.Namespace == ns {
			out = append(out, l)
		}
	}
	return out
}

func (c *Cluster) QuotasIn(ns string) []*ResourceQuota {
	out := []*ResourceQuota{}
	for _, k := range sortedKeys(c.ResourceQuotas) {
		if q := c.ResourceQuotas[k]; ns == "" || q.Metadata.Namespace == ns {
			out = append(out, q)
		}
	}
	return out
}

func (c *Cluster) Quota(ns, name string) *ResourceQuota { return c.ResourceQuotas[key(ns, name)] }

func (c *Cluster) LimitRange(ns, name string) *LimitRange { return c.LimitRanges[key(ns, name)] }

// ---------------------------------------------------------------- usage

// podCompute returns a Pod's total requests or limits for one resource (base units).
func podCompute(p *Pod, kind, resource string) int64 {
	var sum int64
	for _, ct := range p.Spec.Containers {
		m := ct.Resources.Requests
		if kind == "limits" {
			m = ct.Resources.Limits
		}
		if v, ok := m[resource]; ok {
			sum += quantity(resource, v)
		}
	}
	return sum
}

// quotaUsage computes current usage for one quota key in a namespace.
func (c *Cluster) quotaUsage(ns, k string) int64 {
	if res, ok := quotaCounts[k]; ok {
		if res == "pods" {
			n := 0
			for _, p := range c.PodsIn(ns) {
				if !podTerminal(p) {
					n++
				}
			}
			return int64(n)
		}
		return int64(len(c.namesOf(res, ns)))
	}
	if k == "requests.storage" {
		var sum int64
		for _, pvc := range c.PVCsIn(ns) {
			sum += storageBytes(pvc.Spec.Request)
		}
		return sum
	}
	kind, res := quotaKind(k)
	var sum int64
	for _, p := range c.PodsIn(ns) {
		if !podTerminal(p) {
			sum += podCompute(p, kind, res)
		}
	}
	return sum
}

// quotaKind splits "limits.cpu" into ("limits", "cpu"); "cpu" means requests.cpu.
func quotaKind(k string) (string, string) {
	if kind, res, ok := strings.Cut(k, "."); ok {
		return kind, res
	}
	return "requests", k
}

// checkQuota rejects an object whose usage (delta per quota key) would exceed
// any quota in the namespace. what is e.g. `pods "web"`.
func (c *Cluster) checkQuota(ns, what string, delta map[string]int64) error {
	for _, q := range c.QuotasIn(ns) {
		for _, k := range sortedKeys(q.Hard) {
			d, ok := delta[k]
			if !ok || d == 0 {
				continue
			}
			hard := quantity(k, q.Hard[k])
			used := c.quotaUsage(ns, k)
			if used+d > hard {
				return fmt.Errorf("%s is forbidden: exceeded quota: %s, requested: %s=%s, used: %s=%s, limited: %s=%s",
					what, q.Metadata.Name, k, formatQuantity(k, d), k, formatQuantity(k, used), k, formatQuantity(k, hard))
			}
		}
	}
	return nil
}

// admitCount checks object-count quotas for a new object of a resource type.
func (c *Cluster) admitCount(ns, res, name string) error {
	delta := map[string]int64{}
	for k, r := range quotaCounts {
		if r == res {
			delta[k] = 1
		}
	}
	if len(delta) == 0 {
		return nil
	}
	if err := c.checkQuota(ns, fmt.Sprintf("%s %q", res, name), delta); err != nil {
		return errf("Error from server (Forbidden): %v", err)
	}
	return nil
}

// ---------------------------------------------------------------- pods

// admitPod applies LimitRange defaults and validation, Kubernetes' own
// request defaulting, and ResourceQuota checks to a Pod about to be created.
// It mutates the Pod's resources. The error text is the API server's reason.
func (c *Cluster) admitPod(p *Pod) error {
	ns := p.Metadata.Namespace
	what := fmt.Sprintf("pods %q", p.Metadata.Name)
	if err := c.admitServiceAccount(p); err != nil {
		return err
	}
	for i := range p.Spec.Containers {
		ct := &p.Spec.Containers[i]
		if ct.Resources.Requests == nil {
			ct.Resources.Requests = map[string]string{}
		}
		if ct.Resources.Limits == nil {
			ct.Resources.Limits = map[string]string{}
		}
	}
	for _, lr := range c.LimitRangesIn(ns) {
		for _, item := range lr.Limits {
			if item.Type != "Container" {
				continue
			}
			for i := range p.Spec.Containers {
				ct := &p.Spec.Containers[i]
				for r, v := range item.Default {
					if _, ok := ct.Resources.Limits[r]; !ok {
						ct.Resources.Limits[r] = v
					}
				}
				for r, v := range item.DefaultRequest {
					if _, ok := ct.Resources.Requests[r]; !ok {
						ct.Resources.Requests[r] = v
					}
				}
			}
		}
	}
	// A limit without a request means request = limit.
	for i := range p.Spec.Containers {
		ct := &p.Spec.Containers[i]
		for r, v := range ct.Resources.Limits {
			if _, ok := ct.Resources.Requests[r]; !ok {
				ct.Resources.Requests[r] = v
			}
		}
	}
	for _, lr := range c.LimitRangesIn(ns) {
		for _, item := range lr.Limits {
			switch item.Type {
			case "Container":
				for _, ct := range p.Spec.Containers {
					if err := checkRange("Container", item, ct.Resources.Requests, ct.Resources.Limits); err != nil {
						return fmt.Errorf("%s is forbidden: %v", what, err)
					}
				}
			case "Pod":
				req, lim := map[string]string{}, map[string]string{}
				for _, r := range []string{"cpu", "memory"} {
					if v := podCompute(p, "requests", r); v > 0 {
						req[r] = formatQuantity(r, v)
					}
					if v := podCompute(p, "limits", r); v > 0 {
						lim[r] = formatQuantity(r, v)
					}
				}
				if err := checkRange("Pod", item, req, lim); err != nil {
					return fmt.Errorf("%s is forbidden: %v", what, err)
				}
			}
		}
	}
	for i := range p.Spec.Containers {
		ct := &p.Spec.Containers[i]
		if len(ct.Resources.Requests) == 0 {
			ct.Resources.Requests = nil
		}
		if len(ct.Resources.Limits) == 0 {
			ct.Resources.Limits = nil
		}
	}
	if err := c.admitPodSecurity(p); err != nil {
		return err
	}
	// Quotas on compute resources require every container to declare them.
	for _, q := range c.QuotasIn(ns) {
		missing := []string{}
		for _, k := range sortedKeys(q.Hard) {
			if !quotaCompute[k] || k == "requests.storage" {
				continue
			}
			kind, res := quotaKind(k)
			for _, ct := range p.Spec.Containers {
				m := ct.Resources.Requests
				if kind == "limits" {
					m = ct.Resources.Limits
				}
				if _, ok := m[res]; !ok {
					missing = append(missing, fmt.Sprintf("%s.%s for: %s", kind, res, ct.Name))
				}
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("%s is forbidden: failed quota: %s: must specify %s", what, q.Metadata.Name, strings.Join(missing, "; "))
		}
	}
	delta := map[string]int64{"pods": 1, "count/pods": 1}
	for k := range quotaCompute {
		if k != "requests.storage" {
			kind, res := quotaKind(k)
			delta[k] = podCompute(p, kind, res)
		}
	}
	return c.checkQuota(ns, what, delta)
}

// checkRange enforces a LimitRange item's min, max and ratio.
func checkRange(scope string, item LimitRangeItem, req, lim map[string]string) error {
	for _, r := range sortedKeys(item.Min) {
		min := quantity(r, item.Min[r])
		v, ok := req[r]
		if !ok {
			return fmt.Errorf("minimum %s usage per %s is %s.  No request is specified", r, scope, item.Min[r])
		}
		if quantity(r, v) < min {
			return fmt.Errorf("minimum %s usage per %s is %s, but request is %s", r, scope, item.Min[r], v)
		}
	}
	for _, r := range sortedKeys(item.Max) {
		max := quantity(r, item.Max[r])
		v, ok := lim[r]
		if !ok {
			return fmt.Errorf("maximum %s usage per %s is %s.  No limit is specified", r, scope, item.Max[r])
		}
		if quantity(r, v) > max {
			return fmt.Errorf("maximum %s usage per %s is %s, but limit is %s", r, scope, item.Max[r], v)
		}
	}
	for _, r := range sortedKeys(item.MaxLimitRequestRatio) {
		ratio, _ := strconv.ParseFloat(item.MaxLimitRequestRatio[r], 64)
		l, r1 := quantity(r, lim[r]), quantity(r, req[r])
		if l > 0 && r1 > 0 && float64(l)/float64(r1) > ratio {
			return fmt.Errorf("%s max limit to request ratio per %s is %s, but provided ratio is %.6f", r, scope, item.MaxLimitRequestRatio[r], float64(l)/float64(r1))
		}
	}
	return nil
}

// admitClaim applies PersistentVolumeClaim LimitRanges and storage quotas.
func (c *Cluster) admitClaim(ns, name, request string) error {
	what := fmt.Sprintf("persistentvolumeclaims %q", name)
	for _, lr := range c.LimitRangesIn(ns) {
		for _, item := range lr.Limits {
			if item.Type != "PersistentVolumeClaim" {
				continue
			}
			if err := checkRange("PersistentVolumeClaim", item, map[string]string{"storage": request}, map[string]string{"storage": request}); err != nil {
				return fmt.Errorf("%s is forbidden: %v", what, err)
			}
		}
	}
	delta := map[string]int64{"persistentvolumeclaims": 1, "count/persistentvolumeclaims": 1, "requests.storage": storageBytes(request)}
	return c.checkQuota(ns, what, delta)
}

// ---------------------------------------------------------------- apply

type limitRangeYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Limits []struct {
			Type                 string            `yaml:"type"`
			Default              map[string]string `yaml:"default"`
			DefaultRequest       map[string]string `yaml:"defaultRequest"`
			Min                  map[string]string `yaml:"min"`
			Max                  map[string]string `yaml:"max"`
			MaxLimitRequestRatio map[string]string `yaml:"maxLimitRequestRatio"`
		} `yaml:"limits"`
	} `yaml:"spec"`
}

type quotaYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Hard map[string]string `yaml:"hard"`
	} `yaml:"spec"`
}

func (c *Cluster) applyLimitRange(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y limitRangeYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	items := []LimitRangeItem{}
	for i, l := range y.Spec.Limits {
		item := LimitRangeItem{Type: l.Type, Default: l.Default, DefaultRequest: l.DefaultRequest, Min: l.Min, Max: l.Max, MaxLimitRequestRatio: l.MaxLimitRequestRatio}
		allowed := []string{"cpu", "memory"}
		if l.Type == "PersistentVolumeClaim" {
			allowed = []string{"storage"}
			if len(l.Default)+len(l.DefaultRequest)+len(l.MaxLimitRequestRatio) > 0 {
				return "", errf("The LimitRange %q is invalid: spec.limits[%d]: PersistentVolumeClaim limits only support min and max", o.Name, i)
			}
		}
		if l.Type == "Pod" && len(l.Default)+len(l.DefaultRequest) > 0 {
			return "", errf("The LimitRange %q is invalid: spec.limits[%d].default: Forbidden: may not be specified when `type` is 'Pod'", o.Name, i)
		}
		for field, m := range map[string]map[string]string{"default": l.Default, "defaultRequest": l.DefaultRequest, "min": l.Min, "max": l.Max, "maxLimitRequestRatio": l.MaxLimitRequestRatio} {
			for r, v := range m {
				ok := false
				for _, a := range allowed {
					ok = ok || a == r
				}
				if !ok {
					return "", errf("The LimitRange %q is invalid: spec.limits[%d].%s[%s]: Unsupported value: %q: supported values: %s", o.Name, i, field, r, r, strings.Join(allowed, ", "))
				}
				valid := validQuantityFor(r, v)
				if field == "maxLimitRequestRatio" {
					_, err := strconv.ParseFloat(v, 64)
					valid = err == nil
				}
				if !valid {
					return "", errf("The LimitRange %q is invalid: spec.limits[%d].%s[%s]: Invalid value: %q: must be a valid quantity", o.Name, i, field, r, v)
				}
			}
		}
		for r, dv := range item.Default {
			if mx, ok := item.Max[r]; ok && quantity(r, dv) > quantity(r, mx) {
				return "", errf("The LimitRange %q is invalid: spec.limits[%d].default[%s]: Invalid value: %q: default value %s is greater than max value %s", o.Name, i, r, dv, dv, mx)
			}
			if dr, ok := item.DefaultRequest[r]; ok && quantity(r, dr) > quantity(r, dv) {
				return "", errf("The LimitRange %q is invalid: spec.limits[%d].defaultRequest[%s]: Invalid value: %q: default request value %s is greater than default limit value %s", o.Name, i, r, dr, dr, dv)
			}
		}
		// Like the API server: a default limit without a default request defaults the request too.
		if item.Type == "Container" {
			for r, v := range item.Default {
				if item.DefaultRequest == nil {
					item.DefaultRequest = map[string]string{}
				}
				if _, ok := item.DefaultRequest[r]; !ok {
					item.DefaultRequest[r] = v
				}
			}
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return "", errf("The LimitRange %q is invalid: spec.limits: Required value", o.Name)
	}
	if exists {
		lr := c.LimitRange(ns, o.Name)
		if reflect.DeepEqual(jsonNorm(lr.Limits), jsonNorm(items)) && reflect.DeepEqual(lr.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		lr.Limits, lr.Metadata.Labels = items, y.Metadata.Labels
		return ref + " configured", nil
	}
	lr := &LimitRange{Metadata: c.newMeta(ns, o.Name), Limits: items}
	lr.Metadata.Labels = y.Metadata.Labels
	c.LimitRanges[key(ns, o.Name)] = lr
	return ref + " created", nil
}

func (c *Cluster) checkHard(kind, name string, hard map[string]string) error {
	if len(hard) == 0 {
		return errf("The %s %q is invalid: spec.hard: Required value: list at least one resource, e.g. pods: \"10\"", kind, name)
	}
	for _, k := range sortedKeys(hard) {
		if !validQuotaKey(k) {
			return errf("The %s %q is invalid: spec.hard[%s]: Unsupported value: the simulator supports pods, requests.cpu, requests.memory, limits.cpu, limits.memory, requests.storage, services, configmaps, secrets, persistentvolumeclaims and count/<resource>", kind, name, k)
		}
		if !validQuantityFor(k, hard[k]) {
			return errf("The %s %q is invalid: spec.hard[%s]: Invalid value: %q: must be a valid quantity", kind, name, k, hard[k])
		}
	}
	return nil
}

func (c *Cluster) applyQuota(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y quotaYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	if err := c.checkHard("ResourceQuota", o.Name, y.Spec.Hard); err != nil {
		return "", err
	}
	if exists {
		q := c.Quota(ns, o.Name)
		if reflect.DeepEqual(q.Hard, y.Spec.Hard) && reflect.DeepEqual(q.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		q.Hard, q.Metadata.Labels = y.Spec.Hard, y.Metadata.Labels
		return ref + " configured", nil
	}
	q := &ResourceQuota{Metadata: c.newMeta(ns, o.Name), Hard: y.Spec.Hard}
	q.Metadata.Labels = y.Metadata.Labels
	c.ResourceQuotas[key(ns, o.Name)] = q
	return ref + " created", nil
}

// ---------------------------------------------------------------- render

func (c *Cluster) QuotaManifest(q *ResourceQuota) map[string]any {
	used := map[string]string{}
	for k := range q.Hard {
		used[k] = formatQuantity(k, c.quotaUsage(q.Metadata.Namespace, k))
	}
	return map[string]any{"apiVersion": "v1", "kind": "ResourceQuota", "metadata": metaManifest(q.Metadata, true),
		"spec": map[string]any{"hard": q.Hard}, "status": map[string]any{"hard": q.Hard, "used": used}}
}

func (c *Cluster) LimitRangeManifest(lr *LimitRange) map[string]any {
	return map[string]any{"apiVersion": "v1", "kind": "LimitRange", "metadata": metaManifest(lr.Metadata, true),
		"spec": map[string]any{"limits": toPlain(lr.Limits)}}
}

func (c *Cluster) quotaRows(q *ResourceQuota) (request, limit string) {
	reqs, lims := []string{}, []string{}
	for _, k := range sortedKeys(q.Hard) {
		s := fmt.Sprintf("%s: %s/%s", k, formatQuantity(k, c.quotaUsage(q.Metadata.Namespace, k)), q.Hard[k])
		if strings.HasPrefix(k, "limits.") {
			lims = append(lims, s)
		} else {
			reqs = append(reqs, s)
		}
	}
	return strings.Join(reqs, ", "), strings.Join(lims, ", ")
}

func (c *Cluster) quotaTable(q *ResourceQuota, indent string) string {
	rows := [][]string{{indent + "--------", "----", "----"}}
	for _, k := range sortedKeys(q.Hard) {
		rows = append(rows, []string{indent + k, formatQuantity(k, c.quotaUsage(q.Metadata.Namespace, k)), q.Hard[k]})
	}
	return table([]string{indent + "Resource", "Used", "Hard"}, rows, false)
}

func limitRangeTable(lr *LimitRange, indent string) string {
	rows := [][]string{{indent + "----", "--------", "---", "---", "---------------", "-------------", "-----------------------"}}
	dash := func(m map[string]string, r string) string { return orDefault(m[r], "-") }
	for _, item := range lr.Limits {
		res := map[string]bool{}
		for _, m := range []map[string]string{item.Default, item.DefaultRequest, item.Min, item.Max, item.MaxLimitRequestRatio} {
			for r := range m {
				res[r] = true
			}
		}
		for _, r := range sortedKeys(res) {
			rows = append(rows, []string{indent + item.Type, r, dash(item.Min, r), dash(item.Max, r), dash(item.DefaultRequest, r), dash(item.Default, r), dash(item.MaxLimitRequestRatio, r)})
		}
	}
	return table([]string{indent + "Type", "Resource", "Min", "Max", "Default Request", "Default Limit", "Max Limit/Request Ratio"}, rows, false)
}

func (c *Cluster) admissionRows(res, nsFilter string) (headers []string, rows []row) {
	switch res {
	case "resourcequotas":
		headers = []string{"NAME", "AGE", "REQUEST", "LIMIT"}
		for _, q := range c.QuotasIn(nsFilter) {
			req, lim := c.quotaRows(q)
			rows = append(rows, row{q.Metadata.Namespace, q.Metadata.Name, []string{q.Metadata.Name, c.age(q.Metadata.CreationTimestamp), req, lim}, nil, q.Metadata.Labels, c.QuotaManifest(q)})
		}
	case "limitranges":
		headers = []string{"NAME", "CREATED AT"}
		for _, lr := range c.LimitRangesIn(nsFilter) {
			rows = append(rows, row{lr.Metadata.Namespace, lr.Metadata.Name, []string{lr.Metadata.Name, lr.Metadata.CreationTimestamp.UTC().Format("2006-01-02T15:04:05Z")}, nil, lr.Metadata.Labels, c.LimitRangeManifest(lr)})
		}
	}
	return
}

func (c *Cluster) describeQuota(ns, name string) (string, error) {
	q := c.Quota(ns, name)
	if q == nil {
		return "", notFound("resourcequotas", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", q.Metadata.Name)
	w.kv(0, "Namespace", q.Metadata.Namespace)
	w.b.WriteString(c.quotaTable(q, ""))
	return w.b.String(), nil
}

func (c *Cluster) describeLimitRange(ns, name string) (string, error) {
	lr := c.LimitRange(ns, name)
	if lr == nil {
		return "", notFound("limitranges", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", lr.Metadata.Name)
	w.kv(0, "Namespace", lr.Metadata.Namespace)
	w.b.WriteString(limitRangeTable(lr, ""))
	return w.b.String(), nil
}

func (c *Cluster) describeNamespace(name string) (string, error) {
	if !c.namespaceExists(name) {
		return "", notFound("namespaces", name)
	}
	var b strings.Builder
	labels := c.namespaceLabels(name)
	fmt.Fprintf(&b, "Name:         %s\n", name)
	for i, k := range sortedKeys(labels) {
		lbl := ""
		if i == 0 {
			lbl = "Labels:"
		}
		fmt.Fprintf(&b, "%-14s%s=%s\n", lbl, k, labels[k])
	}
	b.WriteString("Annotations:  <none>\nStatus:       Active\n")
	qs := c.QuotasIn(name)
	if len(qs) == 0 {
		b.WriteString("\nNo resource quota.\n")
	} else {
		b.WriteString("\nResource Quotas\n")
		for _, q := range qs {
			fmt.Fprintf(&b, "  Name:    %s\n%s\n", q.Metadata.Name, strings.TrimRight(c.quotaTable(q, "  "), "\n"))
		}
	}
	lrs := c.LimitRangesIn(name)
	if len(lrs) == 0 {
		b.WriteString("\nNo LimitRange resource.")
	} else {
		b.WriteString("\nResource Limits\n")
		for _, lr := range lrs {
			b.WriteString(strings.TrimRight(limitRangeTable(lr, " "), "\n") + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// cmdCreateQuota implements `kubectl create quota NAME --hard=pods=10,cpu=1`.
func (c *Cluster) cmdCreateQuota(a *Args, ns string, dry bool) (string, error) {
	if len(a.Pos) < 2 {
		return "", errf("error: usage: kubectl create quota NAME --hard=pods=10,requests.cpu=1,requests.memory=1Gi")
	}
	name := a.Pos[1]
	if err := validateName("ResourceQuota", name); err != nil {
		return "", err
	}
	hard := map[string]string{}
	if h := a.Get("hard"); h != "" {
		m, err := parseKV(h)
		if err != nil {
			return "", errf("error: %v", err)
		}
		hard = m
	}
	if err := c.checkHard("ResourceQuota", name, hard); err != nil {
		return "", err
	}
	q := &ResourceQuota{Metadata: c.newMeta(ns, name), Hard: hard}
	if dry {
		return emit(a, c.QuotaManifest(q), "resourcequota/"+name, "created", true)
	}
	if err := c.requireNamespace(ns); err != nil {
		return "", err
	}
	if c.Quota(ns, name) != nil {
		return "", alreadyExists("resourcequotas", name)
	}
	c.ResourceQuotas[key(ns, name)] = q
	return emit(a, c.QuotaManifest(q), "resourcequota/"+name, "created", false)
}

// quotaSummary is used by the Cluster Explorer.
func (c *Cluster) quotaSummary(q *ResourceQuota) []QuotaItemView {
	out := []QuotaItemView{}
	keys := sortedKeys(q.Hard)
	sort.Strings(keys)
	for _, k := range keys {
		hard := quantity(k, q.Hard[k])
		used := c.quotaUsage(q.Metadata.Namespace, k)
		out = append(out, QuotaItemView{Resource: k, Used: formatQuantity(k, used), Hard: q.Hard[k], Full: hard > 0 && used >= hard})
	}
	return out
}

// SameQuantity reports whether two quantities of a resource are equal ("1" cpu == "1000m").
func SameQuantity(resource, a, b string) bool { return quantity(resource, a) == quantity(resource, b) }

// QOSClass is the Pod's quality-of-service class: Guaranteed, Burstable or BestEffort.
func QOSClass(p *Pod) string { return qosClass(p) }
