package simulator

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// HorizontalPodAutoscaler: a controller that, every tick, compares the
// target's average resource use (from metrics-server, i.e. kubectl top) with
// a target and changes the replica count. Utilization is relative to the
// Pods' requests, so a workload without requests cannot be autoscaled.
//
// Load comes from kubelab/load-generator Pods: each running one sends a
// steady stream of requests to a URL, adding loadMilli of CPU work spread
// across the ready endpoints of the Service it targets.

const (
	loadMilli = 500
	// hpaDownWindow is the scale-down stabilization window in ticks. Real
	// clusters wait 5 minutes; the simulator compresses it to 3 ticks.
	hpaDownWindow = 3
)

type MetricTarget struct {
	Type               string `json:"type" yaml:"type"`
	AverageUtilization *int   `json:"averageUtilization,omitempty" yaml:"averageUtilization,omitempty"`
	AverageValue       string `json:"averageValue,omitempty" yaml:"averageValue,omitempty"`
}

type ResourceMetric struct {
	Name   string       `json:"name" yaml:"name"`
	Target MetricTarget `json:"target" yaml:"target"`
}

type HPAMetric struct {
	Type     string          `json:"type" yaml:"type"`
	Resource *ResourceMetric `json:"resource,omitempty" yaml:"resource,omitempty"`
}

type ScaleTargetRef struct {
	APIVersion string `json:"apiVersion,omitempty" yaml:"apiVersion,omitempty"`
	Kind       string `json:"kind" yaml:"kind"`
	Name       string `json:"name" yaml:"name"`
}

type HPASpec struct {
	ScaleTargetRef ScaleTargetRef `json:"scaleTargetRef" yaml:"scaleTargetRef"`
	MinReplicas    *int           `json:"minReplicas,omitempty" yaml:"minReplicas,omitempty"`
	MaxReplicas    int            `json:"maxReplicas" yaml:"maxReplicas"`
	Metrics        []HPAMetric    `json:"metrics,omitempty" yaml:"metrics,omitempty"`
	Behavior       *struct {
		ScaleDown *struct {
			StabilizationWindowSeconds *int `json:"stabilizationWindowSeconds,omitempty" yaml:"stabilizationWindowSeconds,omitempty"`
		} `json:"scaleDown,omitempty" yaml:"scaleDown,omitempty"`
	} `json:"behavior,omitempty" yaml:"behavior,omitempty"`
}

type HPACondition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type hpaRec struct {
	Tick     int64 `json:"tick"`
	Replicas int   `json:"replicas"`
}

type HPAStatus struct {
	CurrentReplicas int               `json:"currentReplicas"`
	DesiredReplicas int               `json:"desiredReplicas"`
	Current         map[string]string `json:"current,omitempty"`    // metric -> "35%" or "120m"
	CurrentRaw      map[string]string `json:"currentRaw,omitempty"` // metric -> average use, e.g. "35m"
	Conditions      []HPACondition    `json:"conditions,omitempty"`
	Recs            []hpaRec          `json:"recs,omitempty"`
	LastEval        int64             `json:"lastEval"`
	PendingDown     bool              `json:"pendingDown,omitempty"`
}

type HorizontalPodAutoscaler struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     HPASpec    `json:"spec"`
	Status   HPAStatus  `json:"status"`
}

func (h *HorizontalPodAutoscaler) minReplicas() int {
	if h.Spec.MinReplicas != nil {
		return *h.Spec.MinReplicas
	}
	return 1
}

func (c *Cluster) HPA(ns, name string) *HorizontalPodAutoscaler { return c.HPAs[key(ns, name)] }

func (c *Cluster) HPAsIn(ns string) []*HorizontalPodAutoscaler {
	out := []*HorizontalPodAutoscaler{}
	for _, k := range sortedKeys(c.HPAs) {
		if h := c.HPAs[k]; ns == "" || h.Metadata.Namespace == ns {
			out = append(out, h)
		}
	}
	return out
}

func init() {
	registerImage(&ImageInfo{
		MemoryMi: 6, CPUMilli: 20,
		Repo: "kubelab/load-generator", Tags: []string{"1.0", "latest"},
		Description: "Sends a steady stream of HTTP requests to the URL given as its argument (adds ~500m of CPU work to the target)",
		LogsFor: func(c *Cluster, p *Pod, ctr *Container) []string {
			url := loadURL(ctr)
			if url == "" {
				return []string{"usage: load-generator URL", "no target URL given; idling"}
			}
			svc, eps := c.loadTarget(p)
			lines := []string{fmt.Sprintf("load-generator 1.0: sending ~250 requests/s to %s", url)}
			switch {
			case svc == nil:
				lines = append(lines, "error: dial tcp: lookup "+url+": no such host")
			case eps == 0:
				lines = append(lines, "error: connection refused (the Service has no ready endpoints)")
			default:
				lines = append(lines, fmt.Sprintf("last 10s: 2500 requests, 2500 x 200 OK, spread over %d pods", eps))
			}
			return lines
		},
	})
}

func loadURL(ctr *Container) string {
	args := append(append([]string{}, ctr.Command...), ctr.Args...)
	for i := len(args) - 1; i >= 0; i-- {
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

// loadTarget is the Service a load generator Pod sends requests to.
func (c *Cluster) loadTarget(p *Pod) (*Service, int) {
	for _, ct := range p.Spec.Containers {
		if repo, _ := ParseImage(ct.Image); repo != "kubelab/load-generator" {
			continue
		}
		u := loadURL(&ct)
		if u == "" {
			return nil, 0
		}
		host, _ := parseEndpoint(u, 80)
		svc, _ := c.resolve(p.Metadata.Namespace, host)
		if svc == nil {
			return nil, 0
		}
		return svc, len(c.Endpoints(svc))
	}
	return nil, 0
}

// loadShares is the extra CPU (millicores) each Pod spends serving load.
func (c *Cluster) loadShares() map[string]int {
	out := map[string]int{}
	for _, p := range c.PodsIn("") {
		running := false
		for i, ct := range p.Spec.Containers {
			if repo, _ := ParseImage(ct.Image); repo == "kubelab/load-generator" && i < len(p.Status.ContainerStatuses) && p.Status.ContainerStatuses[i].State == "running" {
				running = true
			}
		}
		if !running {
			continue
		}
		svc, _ := c.loadTarget(p)
		if svc == nil {
			continue
		}
		eps := c.Endpoints(svc)
		for _, e := range eps {
			out[key(svc.Metadata.Namespace, e.PodName)] += loadMilli / len(eps)
		}
	}
	return out
}

// ---------------------------------------------------------------- controller

func (c *Cluster) reconcileHPAs() {
	for _, h := range c.HPAsIn("") {
		if h.Status.LastEval != c.Tick {
			h.Status.LastEval = c.Tick
			c.reconcileHPA(h)
		}
	}
}

func (c *Cluster) hpaTarget(h *HorizontalPodAutoscaler) (replicas int, pods []*Pod, set func(int), ok bool) {
	ns := h.Metadata.Namespace
	switch h.Spec.ScaleTargetRef.Kind {
	case "Deployment":
		d := c.Deployment(ns, h.Spec.ScaleTargetRef.Name)
		if d == nil {
			return 0, nil, nil, false
		}
		return d.Spec.Replicas, c.podsForDeployment(d), func(n int) { d.Spec.Replicas = n }, true
	case "StatefulSet":
		s := c.StatefulSet(ns, h.Spec.ScaleTargetRef.Name)
		if s == nil {
			return 0, nil, nil, false
		}
		return s.Spec.Replicas, c.StatefulSetPods(s), func(n int) { s.Spec.Replicas = n }, true
	}
	return 0, nil, nil, false
}

func metricLabel(m HPAMetric) string {
	if m.Resource == nil {
		return m.Type
	}
	return m.Resource.Name
}

func (c *Cluster) reconcileHPA(h *HorizontalPodAutoscaler) {
	ns, name := h.Metadata.Namespace, h.Metadata.Name
	cond := func(t, st, reason, msg string) HPACondition { return HPACondition{t, st, reason, msg} }
	cur, pods, set, ok := c.hpaTarget(h)
	if !ok {
		msg := fmt.Sprintf("the HPA controller was unable to get the target's current scale: %ss.apps %q not found", strings.ToLower(h.Spec.ScaleTargetRef.Kind), h.Spec.ScaleTargetRef.Name)
		h.Status.Conditions = []HPACondition{cond("AbleToScale", "False", "FailedGetScale", msg)}
		c.event(ns, "Warning", "FailedGetScale", "HorizontalPodAutoscaler", name, msg)
		return
	}
	h.Status.CurrentReplicas = cur
	if cur == 0 {
		h.Status.DesiredReplicas = 0
		h.Status.Conditions = []HPACondition{cond("AbleToScale", "True", "SucceededGetScale", "the HPA controller was able to get the target's current scale"),
			cond("ScalingActive", "False", "ScalingDisabled", "scaling is disabled since the replica count of the target is zero")}
		return
	}
	shares := c.loadShares()
	ready := []*Pod{}
	for _, p := range pods {
		if p.Status.Ready {
			ready = append(ready, p)
		}
	}
	h.Status.Current, h.Status.CurrentRaw = map[string]string{}, map[string]string{}
	recs := []int{}
	active := cond("ScalingActive", "True", "ValidMetricFound", "")
	reasons := []string{}
	for _, m := range h.Spec.Metrics {
		if m.Resource == nil {
			continue
		}
		res := m.Resource.Name
		label := metricLabel(m)
		h.Status.Current[label] = "<unknown>"
		missing := ""
		for _, p := range pods {
			for _, ct := range p.Spec.Containers {
				if _, has := ct.Resources.Requests[res]; !has && missing == "" && m.Resource.Target.Type == "Utilization" {
					missing = fmt.Sprintf("failed to get %s utilization: missing request for %s in container %s of Pod %s", res, res, ct.Name, p.Metadata.Name)
				}
			}
		}
		if missing != "" {
			active = cond("ScalingActive", "False", "FailedGetResourceMetric", "the HPA was unable to compute the replica count: "+missing)
			c.event(ns, "Warning", "FailedGetResourceMetric", "HorizontalPodAutoscaler", name, missing)
			continue
		}
		if len(ready) == 0 {
			active = cond("ScalingActive", "False", "FailedGetResourceMetric", fmt.Sprintf("the HPA was unable to compute the replica count: unable to get metrics for resource %s: no metrics returned from resource metrics API", res))
			continue
		}
		var usage, request int64
		for _, p := range ready {
			cpu, mem, _ := c.PodUsage(p, shares)
			if res == "cpu" {
				usage += int64(cpu)
			} else {
				usage += int64(mem) << 20
			}
			request += podCompute(p, "requests", res)
		}
		avg := usage / int64(len(ready))
		if res == "cpu" {
			h.Status.CurrentRaw[label] = fmt.Sprintf("%dm", avg)
		} else {
			h.Status.CurrentRaw[label] = formatQuantity("memory", avg)
		}
		var ratio float64
		t := m.Resource.Target
		if t.Type == "Utilization" && t.AverageUtilization != nil {
			util := 0
			if request > 0 {
				util = int(usage * 100 / request)
			}
			h.Status.Current[label] = fmt.Sprintf("%d%%", util)
			ratio = float64(util) / float64(*t.AverageUtilization)
		} else {
			target := quantity(res, t.AverageValue)
			h.Status.Current[label] = h.Status.CurrentRaw[label]
			if target > 0 {
				ratio = float64(avg) / float64(target)
			}
		}
		rec := len(ready)
		if math.Abs(ratio-1) > 0.1 {
			rec = int(math.Ceil(float64(len(ready)) * ratio))
		} else {
			rec = cur
		}
		if rec > cur {
			reasons = append(reasons, res+" resource utilization (percentage of request) above target")
		}
		recs = append(recs, rec)
		if active.Message == "" {
			active.Message = fmt.Sprintf("the HPA was able to successfully calculate a replica count from %s resource utilization (percentage of request)", res)
		}
	}
	desired := cur
	if len(recs) > 0 {
		desired = recs[0]
		for _, r := range recs[1:] {
			if r > desired {
				desired = r
			}
		}
	}
	min, max := h.minReplicas(), h.Spec.MaxReplicas
	limited := cond("ScalingLimited", "False", "DesiredWithinRange", "the desired count is within the acceptable range")
	if desired > max {
		desired = max
		limited = cond("ScalingLimited", "True", "TooManyReplicas", "the desired replica count is more than the maximum replica count")
	}
	if desired < min {
		desired = min
		limited = cond("ScalingLimited", "True", "TooFewReplicas", "the desired replica count is less than the minimum replica count")
	}
	// Scale-down stabilization: use the highest recommendation in the window.
	window := int64(hpaDownWindow)
	if b := h.Spec.Behavior; b != nil && b.ScaleDown != nil && b.ScaleDown.StabilizationWindowSeconds != nil && *b.ScaleDown.StabilizationWindowSeconds == 0 {
		window = 0
	}
	kept := []hpaRec{}
	for _, r := range h.Status.Recs {
		if r.Tick > c.Tick-window {
			kept = append(kept, r)
		}
	}
	kept = append(kept, hpaRec{c.Tick, desired})
	h.Status.Recs = kept
	h.Status.PendingDown = false
	if desired < cur {
		stable := desired
		for _, r := range kept {
			if r.Replicas > stable {
				stable = r.Replicas
			}
		}
		if stable > desired {
			h.Status.PendingDown = true
		}
		if stable > cur {
			stable = cur
		}
		desired = stable
	}
	able := cond("AbleToScale", "True", "ReadyForNewScale", "recommended size matches current size")
	if h.Status.PendingDown {
		able = cond("AbleToScale", "True", "ScaleDownStabilized", "recent recommendations were higher than current one, applying the highest recent recommendation")
	}
	h.Status.DesiredReplicas = desired
	if desired != cur {
		reason := "All metrics below target"
		switch {
		case cur < min:
			reason = "Current number of replicas below Spec.MinReplicas"
		case cur > max:
			reason = "Current number of replicas above Spec.MaxReplicas"
		case desired > cur && len(reasons) > 0:
			reason = reasons[0]
		}
		set(desired)
		able = cond("AbleToScale", "True", "SucceededRescale", fmt.Sprintf("the HPA controller was able to update the target scale to %d", desired))
		c.event(ns, "Normal", "SuccessfulRescale", "HorizontalPodAutoscaler", name, fmt.Sprintf("New size: %d; reason: %s", desired, reason))
	}
	h.Status.Conditions = []HPACondition{able, active, limited}
}

// hpaSettled reports whether no autoscaler is about to change a replica
// count. It evaluates the autoscalers on a copy of the cluster, so asking
// has no side effects.
func (c *Cluster) hpaSettled() bool {
	if len(c.HPAs) == 0 {
		return true
	}
	for _, h := range c.HPAs {
		if h.Status.PendingDown {
			return false
		}
	}
	snap, err := c.Snapshot()
	if err != nil {
		return true
	}
	cp, err := Load(snap)
	if err != nil {
		return true
	}
	cp.now = c.now
	for _, h := range cp.HPAs {
		h.Status.LastEval = -1
	}
	cp.reconcileHPAs()
	for k, h := range cp.HPAs {
		after, _, _, ok := cp.hpaTarget(h)
		before, _, _, _ := c.hpaTarget(c.HPAs[k])
		if ok && after != before {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- apply

type hpaYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     HPASpec    `yaml:"spec"`
}

func validateHPASpec(name string, s *HPASpec) error {
	inv := func(f string, a ...any) error {
		return errf("The HorizontalPodAutoscaler %q is invalid: %s", name, fmt.Sprintf(f, a...))
	}
	switch s.ScaleTargetRef.Kind {
	case "Deployment", "StatefulSet":
	case "":
		return inv("spec.scaleTargetRef.kind: Required value")
	default:
		return inv("spec.scaleTargetRef.kind: Unsupported value: %q: the simulator autoscales Deployments and StatefulSets", s.ScaleTargetRef.Kind)
	}
	if s.ScaleTargetRef.Name == "" {
		return inv("spec.scaleTargetRef.name: Required value")
	}
	min := 1
	if s.MinReplicas != nil {
		min = *s.MinReplicas
	}
	if min < 1 {
		return inv("spec.minReplicas: Invalid value: %d: must be greater than or equal to 1", min)
	}
	if s.MaxReplicas < min {
		return inv("spec.maxReplicas: Invalid value: %d: must be greater than or equal to `minReplicas`", s.MaxReplicas)
	}
	if s.MaxReplicas > 20 {
		return inv("spec.maxReplicas: Invalid value: %d: the simulated lab allows at most 20 replicas", s.MaxReplicas)
	}
	if len(s.Metrics) == 0 {
		// Like the API server: no metrics means 80% CPU utilization.
		u := 80
		s.Metrics = []HPAMetric{{Type: "Resource", Resource: &ResourceMetric{Name: "cpu", Target: MetricTarget{Type: "Utilization", AverageUtilization: &u}}}}
	}
	for i, m := range s.Metrics {
		if m.Type != "Resource" || m.Resource == nil {
			return inv("spec.metrics[%d].type: Unsupported value: %q: the simulator supports Resource metrics (cpu, memory)", i, m.Type)
		}
		if m.Resource.Name != "cpu" && m.Resource.Name != "memory" {
			return inv("spec.metrics[%d].resource.name: Unsupported value: %q: supported values: \"cpu\", \"memory\"", i, m.Resource.Name)
		}
		t := m.Resource.Target
		switch t.Type {
		case "Utilization":
			if t.AverageUtilization == nil || *t.AverageUtilization < 1 {
				return inv("spec.metrics[%d].resource.target.averageUtilization: Required value: must be greater than 0", i)
			}
		case "AverageValue":
			if t.AverageValue == "" || !validQuantityFor(m.Resource.Name, t.AverageValue) {
				return inv("spec.metrics[%d].resource.target.averageValue: Invalid value: %q", i, t.AverageValue)
			}
		default:
			return inv("spec.metrics[%d].resource.target.type: Unsupported value: %q: supported values: \"AverageValue\", \"Utilization\"", i, t.Type)
		}
	}
	return nil
}

func (c *Cluster) applyHPA(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y hpaYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	if err := validateHPASpec(o.Name, &y.Spec); err != nil {
		return "", err
	}
	if exists {
		h := c.HPA(ns, o.Name)
		if reflect.DeepEqual(jsonNorm(h.Spec), jsonNorm(y.Spec)) && reflect.DeepEqual(h.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		h.Spec, h.Metadata.Labels = y.Spec, y.Metadata.Labels
		h.Status.LastEval = -1
		return ref + " configured", nil
	}
	h := &HorizontalPodAutoscaler{Metadata: c.newMeta(ns, o.Name), Spec: y.Spec}
	h.Metadata.Labels = y.Metadata.Labels
	h.Status.LastEval = -1
	c.HPAs[key(ns, o.Name)] = h
	return ref + " created", nil
}

// cmdAutoscale implements kubectl autoscale deployment NAME --min --max --cpu-percent.
func (c *Cluster) cmdAutoscale(a *Args) (string, error) {
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	if len(names) != 1 {
		return "", errf("error: exactly one resource name is required, e.g. kubectl autoscale deployment web --min=2 --max=10 --cpu-percent=50")
	}
	kind := map[string]string{"deployments": "Deployment", "statefulsets": "StatefulSet"}[res]
	if kind == "" {
		return "", errf("error: cannot autoscale a %s; use a deployment or statefulset", singular(res))
	}
	ns, _ := c.nsFromArgs(a)
	if c.metaOf(res, ns, names[0]) == nil {
		return "", notFound(res, names[0])
	}
	if !a.Has("max") {
		return "", errf("error: --max=MAXPODS is required and must be at least 1, max replicas must not be less than min replicas")
	}
	max, err := a.Int("max", 0)
	if err != nil {
		return "", errf("error: %v", err)
	}
	spec := HPASpec{ScaleTargetRef: ScaleTargetRef{APIVersion: "apps/v1", Kind: kind, Name: names[0]}, MaxReplicas: max}
	if a.Has("min") {
		min, err := a.Int("min", 1)
		if err != nil {
			return "", errf("error: %v", err)
		}
		spec.MinReplicas = &min
	}
	if a.Has("cpu-percent") {
		pct, err := a.Int("cpu-percent", 80)
		if err != nil {
			return "", errf("error: %v", err)
		}
		spec.Metrics = []HPAMetric{{Type: "Resource", Resource: &ResourceMetric{Name: "cpu", Target: MetricTarget{Type: "Utilization", AverageUtilization: &pct}}}}
	}
	name := orDefault(a.Get("name"), names[0])
	if err := validateHPASpec(name, &spec); err != nil {
		return "", err
	}
	h := &HorizontalPodAutoscaler{Metadata: c.newMeta(ns, name), Spec: spec}
	h.Status.LastEval = -1
	dry, err := dryRun(a)
	if err != nil {
		return "", err
	}
	if dry {
		return emit(a, c.HPAManifest(h), "horizontalpodautoscaler.autoscaling/"+name, "autoscaled", true)
	}
	if c.HPA(ns, name) != nil {
		return "", alreadyExists("horizontalpodautoscalers", name)
	}
	if err := c.checkCapacity(); err != nil {
		return "", errf("error: %v", err)
	}
	c.HPAs[key(ns, name)] = h
	return emit(a, c.HPAManifest(h), "horizontalpodautoscaler.autoscaling/"+name, "autoscaled", false)
}

// ---------------------------------------------------------------- render

func (c *Cluster) HPAManifest(h *HorizontalPodAutoscaler) map[string]any {
	conds := []any{}
	for _, cd := range h.Status.Conditions {
		conds = append(conds, map[string]any{"type": cd.Type, "status": cd.Status, "reason": cd.Reason, "message": cd.Message})
	}
	status := map[string]any{"currentReplicas": h.Status.CurrentReplicas, "desiredReplicas": h.Status.DesiredReplicas}
	if len(conds) > 0 {
		status["conditions"] = conds
	}
	cm := []any{}
	for _, m := range h.Spec.Metrics {
		if m.Resource == nil {
			continue
		}
		cur := map[string]any{}
		if v := h.Status.CurrentRaw[m.Resource.Name]; v != "" {
			cur["averageValue"] = v
		}
		if v := strings.TrimSuffix(h.Status.Current[m.Resource.Name], "%"); v != "" && strings.HasSuffix(h.Status.Current[m.Resource.Name], "%") {
			n, _ := strconv.Atoi(v)
			cur["averageUtilization"] = n
		}
		if len(cur) > 0 {
			cm = append(cm, map[string]any{"type": "Resource", "resource": map[string]any{"name": m.Resource.Name, "current": cur}})
		}
	}
	if len(cm) > 0 {
		status["currentMetrics"] = cm
	}
	return map[string]any{"apiVersion": "autoscaling/v2", "kind": "HorizontalPodAutoscaler", "metadata": metaManifest(h.Metadata, true),
		"spec": toPlain(h.Spec), "status": status}
}

func (h *HorizontalPodAutoscaler) targets() string {
	parts := []string{}
	for _, m := range h.Spec.Metrics {
		if m.Resource == nil {
			continue
		}
		cur := orDefault(h.Status.Current[m.Resource.Name], "<unknown>")
		want := m.Resource.Target.AverageValue
		if m.Resource.Target.AverageUtilization != nil {
			want = fmt.Sprintf("%d%%", *m.Resource.Target.AverageUtilization)
		}
		parts = append(parts, fmt.Sprintf("%s: %s/%s", m.Resource.Name, cur, want))
	}
	return strings.Join(parts, ", ")
}

func (c *Cluster) hpaRows(nsFilter string) (headers []string, rows []row) {
	headers = []string{"NAME", "REFERENCE", "TARGETS", "MINPODS", "MAXPODS", "REPLICAS", "AGE"}
	for _, h := range c.HPAsIn(nsFilter) {
		ref := h.Spec.ScaleTargetRef.Kind + "/" + h.Spec.ScaleTargetRef.Name
		rows = append(rows, row{h.Metadata.Namespace, h.Metadata.Name, []string{h.Metadata.Name, ref, h.targets(), fmt.Sprint(h.minReplicas()), fmt.Sprint(h.Spec.MaxReplicas),
			fmt.Sprint(h.Status.CurrentReplicas), c.age(h.Metadata.CreationTimestamp)}, nil, h.Metadata.Labels, c.HPAManifest(h)})
	}
	return
}

func (c *Cluster) describeHPA(ns, name string) (string, error) {
	h := c.HPA(ns, name)
	if h == nil {
		return "", notFound("horizontalpodautoscalers", name)
	}
	var b strings.Builder
	kv := func(k, v string) { fmt.Fprintf(&b, "%-55s%s\n", k+":", v) }
	kv("Name", h.Metadata.Name)
	kv("Namespace", h.Metadata.Namespace)
	kv("Labels", orDefault(labelString(h.Metadata.Labels), "<none>"))
	kv("CreationTimestamp", h.Metadata.CreationTimestamp.UTC().Format("Mon, 02 Jan 2006 15:04:05 -0700"))
	kv("Reference", h.Spec.ScaleTargetRef.Kind+"/"+h.Spec.ScaleTargetRef.Name)
	kv("Metrics", "( current / target )")
	for _, m := range h.Spec.Metrics {
		if m.Resource == nil {
			continue
		}
		cur := orDefault(h.Status.Current[m.Resource.Name], "<unknown>")
		if t := m.Resource.Target; t.AverageUtilization != nil {
			if raw := h.Status.CurrentRaw[m.Resource.Name]; raw != "" {
				cur = fmt.Sprintf("%s (%s)", cur, raw)
			}
			fmt.Fprintf(&b, "  %-53s%s / %d%%\n", fmt.Sprintf("resource %s on pods  (as a percentage of request):", m.Resource.Name), cur, *t.AverageUtilization)
		} else {
			fmt.Fprintf(&b, "  %-53s%s / %s\n", fmt.Sprintf("resource %s on pods:", m.Resource.Name), cur, t.AverageValue)
		}
	}
	kv("Min replicas", fmt.Sprint(h.minReplicas()))
	kv("Max replicas", fmt.Sprint(h.Spec.MaxReplicas))
	cur, _, _, ok := c.hpaTarget(h)
	if ok {
		kv(h.Spec.ScaleTargetRef.Kind+" pods", fmt.Sprintf("%d current / %d desired", cur, h.Status.DesiredReplicas))
	}
	if len(h.Status.Conditions) > 0 {
		b.WriteString("Conditions:\n")
		rows := [][]string{{"  ----", "------", "------", "-------"}}
		for _, cd := range h.Status.Conditions {
			rows = append(rows, []string{"  " + cd.Type, cd.Status, cd.Reason, cd.Message})
		}
		b.WriteString(table([]string{"  Type", "Status", "Reason", "Message"}, rows, false))
		b.WriteString("\n")
	}
	w := &descWriter{}
	c.eventsFor(w, ns, "HorizontalPodAutoscaler", name)
	b.WriteString(w.b.String())
	return b.String(), nil
}
