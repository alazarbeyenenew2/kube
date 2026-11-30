package simulator

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// ClaimTemplate is one entry of spec.volumeClaimTemplates.
type ClaimTemplate struct {
	Name             string            `json:"name"`
	Labels           map[string]string `json:"labels,omitempty"`
	AccessModes      []string          `json:"accessModes"`
	StorageClassName *string           `json:"storageClassName,omitempty"`
	Request          string            `json:"request"`
}

type StatefulSet struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     struct {
		Replicas             int             `json:"replicas"`
		ServiceName          string          `json:"serviceName"`
		Selector             LabelSelector   `json:"selector"`
		Template             PodTemplate     `json:"template"`
		VolumeClaimTemplates []ClaimTemplate `json:"volumeClaimTemplates,omitempty"`
		PodManagementPolicy  string          `json:"podManagementPolicy"` // OrderedReady | Parallel
		UpdateStrategy       string          `json:"updateStrategy"`      // RollingUpdate | OnDelete
		Partition            int             `json:"partition,omitempty"`
		WhenDeleted          string          `json:"whenDeleted"` // Retain | Delete
		WhenScaled           string          `json:"whenScaled"`
	} `json:"spec"`
	Status struct {
		Replicas        int    `json:"replicas"`
		ReadyReplicas   int    `json:"readyReplicas"`
		CurrentReplicas int    `json:"currentReplicas"`
		UpdatedReplicas int    `json:"updatedReplicas"`
		CurrentRevision string `json:"currentRevision"`
		UpdateRevision  string `json:"updateRevision"`
	} `json:"status"`
	// ScaledTick paces OrderedReady scale-down to one Pod per tick.
	ScaledTick int64 `json:"scaledTick"`
	// CreateError is the last reason a Pod or claim was rejected on creation.
	CreateError string `json:"createError,omitempty"`
	CreateTick  int64  `json:"createTick,omitempty"`
}

const (
	revisionLabel = "controller-revision-hash"
	podNameLabel  = "statefulset.kubernetes.io/pod-name"
	podIndexLabel = "apps.kubernetes.io/pod-index"
)

func (c *Cluster) StatefulSet(ns, name string) *StatefulSet { return c.StatefulSets[key(ns, name)] }

func (c *Cluster) StatefulSetsIn(ns string) []*StatefulSet {
	out := []*StatefulSet{}
	for _, k := range sortedKeys(c.StatefulSets) {
		if s := c.StatefulSets[k]; ns == "" || s.Metadata.Namespace == ns {
			out = append(out, s)
		}
	}
	return out
}

func (s *StatefulSet) updateRevision() string {
	return s.Metadata.Name + "-" + templateHash(s.Spec.Template)
}

func claimName(t ClaimTemplate, s *StatefulSet, ordinal int) string {
	return fmt.Sprintf("%s-%s-%d", t.Name, s.Metadata.Name, ordinal)
}

func podOrdinal(s *StatefulSet, p *Pod) int {
	n, err := strconv.Atoi(strings.TrimPrefix(p.Metadata.Name, s.Metadata.Name+"-"))
	if err != nil {
		return -1
	}
	return n
}

// StatefulSetPods returns a StatefulSet's Pods ordered by ordinal.
func (c *Cluster) StatefulSetPods(s *StatefulSet) []*Pod {
	pods := c.ownedPods(s.Metadata.UID)
	sort.Slice(pods, func(i, j int) bool { return podOrdinal(s, pods[i]) < podOrdinal(s, pods[j]) })
	return pods
}

func (c *Cluster) reconcileStatefulSet(s *StatefulSet) bool {
	ns, name := s.Metadata.Namespace, s.Metadata.Name
	rev := s.updateRevision()
	s.Status.UpdateRevision = rev
	byOrdinal := map[int]*Pod{}
	for _, p := range c.ownedPods(s.Metadata.UID) {
		byOrdinal[podOrdinal(s, p)] = p
	}
	parallel := s.Spec.PodManagementPolicy == "Parallel"
	changed := false

	// Create missing Pods in ordinal order; OrderedReady waits for each one to be Ready.
	for i := 0; i < s.Spec.Replicas; i++ {
		p := byOrdinal[i]
		if p == nil {
			if c.checkCapacity() != nil {
				c.event(ns, "Warning", "FailedCreate", "StatefulSet", name, "lab object limit reached")
				break
			}
			p, err := c.createStatefulPod(s, i, rev)
			if err != nil {
				if s.CreateError != err.Error() || s.CreateTick != c.Tick {
					c.event(ns, "Warning", "FailedCreate", "StatefulSet", name, fmt.Sprintf("create Pod %s-%d in StatefulSet %s failed error: %v", name, i, name, err))
				}
				if s.CreateError != err.Error() {
					changed = true
				}
				s.CreateError, s.CreateTick = err.Error(), c.Tick
				break
			}
			s.CreateError = ""
			byOrdinal[i] = p
			changed = true
			if !parallel {
				break
			}
			continue
		}
		if !parallel && !p.Status.Ready {
			break
		}
	}

	// Scale down from the highest ordinal.
	over := []int{}
	for ord := range byOrdinal {
		if ord >= s.Spec.Replicas {
			over = append(over, ord)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(over)))
	if len(over) > 0 && (parallel || s.ScaledTick != c.Tick) {
		if !parallel {
			over = over[:1]
			s.ScaledTick = c.Tick
		}
		for _, ord := range over {
			p := byOrdinal[ord]
			delete(c.Pods, key(ns, p.Metadata.Name))
			delete(byOrdinal, ord)
			c.event(ns, "Normal", "SuccessfulDelete", "StatefulSet", name, fmt.Sprintf("delete Pod %s in StatefulSet %s successful", p.Metadata.Name, name))
			if s.Spec.WhenScaled == "Delete" {
				for _, t := range s.Spec.VolumeClaimTemplates {
					_ = c.deleteClaim(ns, claimName(t, s, ord))
				}
			}
		}
		changed = true
	}

	// Rolling update: replace one outdated Pod at a time, highest ordinal first,
	// once every Pod is Ready.
	if s.Spec.UpdateStrategy != "OnDelete" {
		allReady := true
		for i := 0; i < s.Spec.Replicas; i++ {
			if p := byOrdinal[i]; p == nil || !p.Status.Ready {
				allReady = false
			}
		}
		if allReady {
			for i := s.Spec.Replicas - 1; i >= s.Spec.Partition && i >= 0; i-- {
				if p := byOrdinal[i]; p.Metadata.Labels[revisionLabel] != rev {
					delete(c.Pods, key(ns, p.Metadata.Name))
					c.event(ns, "Normal", "SuccessfulDelete", "StatefulSet", name, fmt.Sprintf("delete Pod %s in StatefulSet %s successful", p.Metadata.Name, name))
					changed = true
					break
				}
			}
		}
	}
	return changed
}

func (c *Cluster) ensureClaims(s *StatefulSet, ordinal int) error {
	ns := s.Metadata.Namespace
	for _, t := range s.Spec.VolumeClaimTemplates {
		n := claimName(t, s, ordinal)
		if c.PVC(ns, n) != nil {
			continue
		}
		if err := c.admitClaim(ns, n, t.Request); err != nil {
			return err
		}
		labels := copyMap(t.Labels)
		if labels == nil {
			labels = map[string]string{}
		}
		for k, v := range s.Spec.Selector.MatchLabels {
			labels[k] = v
		}
		c.newClaim(ns, n, labels, t.AccessModes, t.StorageClassName, t.Request)
		c.event(ns, "Normal", "SuccessfulCreate", "StatefulSet", s.Metadata.Name,
			fmt.Sprintf("create Claim %s Pod %s-%d in StatefulSet %s success", n, s.Metadata.Name, ordinal, s.Metadata.Name))
	}
	return nil
}

// createStatefulPod admits and creates one ordinal's claims and Pod.
func (c *Cluster) createStatefulPod(s *StatefulSet, ordinal int, rev string) (*Pod, error) {
	ns := s.Metadata.Namespace
	name := fmt.Sprintf("%s-%d", s.Metadata.Name, ordinal)
	p := &Pod{Metadata: c.newMeta(ns, name)}
	labels := copyMap(s.Spec.Template.Metadata.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[revisionLabel] = rev
	labels[podNameLabel] = name
	labels[podIndexLabel] = strconv.Itoa(ordinal)
	p.Metadata.Labels = labels
	p.Metadata.Annotations = copyMap(s.Spec.Template.Metadata.Annotations)
	p.Metadata.OwnerReferences = []OwnerReference{{Kind: "StatefulSet", Name: s.Metadata.Name, UID: s.Metadata.UID}}
	p.Spec = deepCopyPodSpec(s.Spec.Template.Spec)
	for _, t := range s.Spec.VolumeClaimTemplates {
		v := Volume{Name: t.Name, PersistentVolumeClaim: &PVCVolumeSource{ClaimName: claimName(t, s, ordinal)}}
		replaced := false
		for i := range p.Spec.Volumes {
			if p.Spec.Volumes[i].Name == t.Name {
				p.Spec.Volumes[i] = v
				replaced = true
			}
		}
		if !replaced {
			p.Spec.Volumes = append(p.Spec.Volumes, v)
		}
	}
	if p.Spec.RestartPolicy == "" {
		p.Spec.RestartPolicy = "Always"
	}
	if err := c.admitPod(p); err != nil {
		return nil, err
	}
	if err := c.ensureClaims(s, ordinal); err != nil {
		return nil, err
	}
	c.initPodStatus(p)
	c.Pods[key(ns, name)] = p
	c.event(ns, "Normal", "SuccessfulCreate", "StatefulSet", s.Metadata.Name, fmt.Sprintf("create Pod %s in StatefulSet %s successful", name, s.Metadata.Name))
	return p, nil
}

func (c *Cluster) updateStatefulSetStatus(s *StatefulSet) {
	rev := s.updateRevision()
	pods := c.ownedPods(s.Metadata.UID)
	s.Status.Replicas = len(pods)
	s.Status.ReadyReplicas, s.Status.UpdatedReplicas = 0, 0
	for _, p := range pods {
		if p.Status.Ready {
			s.Status.ReadyReplicas++
		}
		if p.Metadata.Labels[revisionLabel] == rev {
			s.Status.UpdatedReplicas++
		}
	}
	s.Status.UpdateRevision = rev
	if s.Status.UpdatedReplicas == len(pods) {
		s.Status.CurrentRevision = rev
	}
	s.Status.CurrentReplicas = len(pods) - s.Status.UpdatedReplicas
	if s.Status.CurrentRevision == rev {
		s.Status.CurrentReplicas = len(pods)
	}
}

func (c *Cluster) statefulSetProgressing(s *StatefulSet) bool {
	return s.Status.Replicas != s.Spec.Replicas || s.Status.ReadyReplicas != s.Spec.Replicas || s.Status.UpdatedReplicas < s.Spec.Replicas-s.Spec.Partition
}

func (c *Cluster) statefulSetStuck(s *StatefulSet) bool {
	if s.CreateError != "" {
		return true
	}
	for _, p := range c.ownedPods(s.Metadata.UID) {
		if podStuck(p) {
			return true
		}
	}
	return false
}

// podStuck reports a Pod that will not become Ready without a change.
func podStuck(p *Pod) bool {
	if p.Status.Reason == "Unschedulable" || p.Status.Reason == "ProbeFailing" {
		return true
	}
	for _, cs := range p.Status.ContainerStatuses {
		switch cs.Reason {
		case "ImagePullBackOff", "CrashLoopBackOff", "CreateContainerConfigError", "Error":
			return true
		}
		if cs.Reason == "ContainerCreating" && cs.Message != "" {
			return true // FailedMount
		}
	}
	return false
}

// ---------------------------------------------------------------- apply

type statefulSetYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Replicas             *int          `yaml:"replicas"`
		ServiceName          string        `yaml:"serviceName"`
		Selector             LabelSelector `yaml:"selector"`
		Template             PodTemplate   `yaml:"template"`
		PodManagementPolicy  string        `yaml:"podManagementPolicy"`
		VolumeClaimTemplates []struct {
			Metadata struct {
				Name   string            `yaml:"name"`
				Labels map[string]string `yaml:"labels"`
			} `yaml:"metadata"`
			Spec claimSpecYAML `yaml:"spec"`
		} `yaml:"volumeClaimTemplates"`
		UpdateStrategy struct {
			Type          string `yaml:"type"`
			RollingUpdate struct {
				Partition int `yaml:"partition"`
			} `yaml:"rollingUpdate"`
		} `yaml:"updateStrategy"`
		Retention struct {
			WhenDeleted string `yaml:"whenDeleted"`
			WhenScaled  string `yaml:"whenScaled"`
		} `yaml:"persistentVolumeClaimRetentionPolicy"`
	} `yaml:"spec"`
}

func (c *Cluster) applyStatefulSet(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y statefulSetYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	templates := []ClaimTemplate{}
	extra := []string{}
	for i, t := range y.Spec.VolumeClaimTemplates {
		if err := validateName("PersistentVolumeClaim", t.Metadata.Name); err != nil {
			return "", errf("The StatefulSet %q is invalid: spec.volumeClaimTemplates[%d].metadata.name: %v", o.Name, i, err)
		}
		spec := t.Spec
		if err := checkClaimSpec("StatefulSet", o.Name, fmt.Sprintf("spec.volumeClaimTemplates[%d].spec", i), &spec); err != nil {
			return "", err
		}
		templates = append(templates, ClaimTemplate{Name: t.Metadata.Name, Labels: t.Metadata.Labels, AccessModes: spec.AccessModes,
			StorageClassName: spec.StorageClassName, Request: spec.Resources.Requests["storage"]})
		extra = append(extra, t.Metadata.Name)
	}
	if err := semanticPodSpec(&y.Spec.Template.Spec, "spec.template.spec", extra...); err != nil {
		return "", errf("The StatefulSet %q is invalid: %v", o.Name, err)
	}
	sel := y.Spec.Selector.MatchLabels
	if len(sel) == 0 {
		return "", errf("The StatefulSet %q is invalid: spec.selector: Invalid value: empty selector is invalid for statefulset", o.Name)
	}
	if !matchesSelector(sel, y.Spec.Template.Metadata.Labels) {
		return "", errf("The StatefulSet %q is invalid: spec.template.metadata.labels: Invalid value: %s: `selector` does not match template `labels`", o.Name, labelString(y.Spec.Template.Metadata.Labels))
	}
	if err := validateLabels(y.Spec.Template.Metadata.Labels); err != nil {
		return "", err
	}
	replicas := 1
	if y.Spec.Replicas != nil {
		replicas = *y.Spec.Replicas
	}
	if replicas < 0 || replicas > 20 {
		return "", errf("The StatefulSet %q is invalid: spec.replicas: the simulator supports 0 to 20 replicas", o.Name)
	}
	policy := orDefault(y.Spec.PodManagementPolicy, "OrderedReady")
	strategy := orDefault(y.Spec.UpdateStrategy.Type, "RollingUpdate")
	whenDeleted := orDefault(y.Spec.Retention.WhenDeleted, "Retain")
	whenScaled := orDefault(y.Spec.Retention.WhenScaled, "Retain")
	if exists {
		s := c.StatefulSet(ns, o.Name)
		if !reflect.DeepEqual(s.Spec.Selector.MatchLabels, sel) || s.Spec.ServiceName != y.Spec.ServiceName || s.Spec.PodManagementPolicy != policy ||
			!reflect.DeepEqual(jsonNorm(s.Spec.VolumeClaimTemplates), jsonNorm(templates)) {
			return "", errf("The StatefulSet %q is invalid: spec: Forbidden: updates to statefulset spec for fields other than 'replicas', 'ordinals', 'template', 'updateStrategy', 'persistentVolumeClaimRetentionPolicy' and 'minReadySeconds' are forbidden\nTip: delete the StatefulSet (its PersistentVolumeClaims are kept) and apply it again.", o.Name)
		}
		tmplChanged := templateHash(y.Spec.Template) != templateHash(s.Spec.Template) || !reflect.DeepEqual(y.Spec.Template.Metadata.Annotations, s.Spec.Template.Metadata.Annotations)
		if !tmplChanged && s.Spec.Replicas == replicas && s.Spec.UpdateStrategy == strategy && s.Spec.Partition == y.Spec.UpdateStrategy.RollingUpdate.Partition &&
			s.Spec.WhenDeleted == whenDeleted && s.Spec.WhenScaled == whenScaled && reflect.DeepEqual(s.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		s.Spec.Replicas, s.Spec.UpdateStrategy, s.Spec.Partition = replicas, strategy, y.Spec.UpdateStrategy.RollingUpdate.Partition
		s.Spec.WhenDeleted, s.Spec.WhenScaled, s.Metadata.Labels = whenDeleted, whenScaled, y.Metadata.Labels
		if tmplChanged {
			s.Spec.Template = y.Spec.Template
			s.Metadata.Generation++
		}
		return ref + " configured", nil
	}
	s := &StatefulSet{Metadata: c.newMeta(ns, o.Name), ScaledTick: -1}
	s.Metadata.Generation = 1
	s.Metadata.Labels, s.Metadata.Annotations = y.Metadata.Labels, y.Metadata.Annotations
	s.Spec.Replicas = replicas
	s.Spec.ServiceName = y.Spec.ServiceName
	s.Spec.Selector.MatchLabels = sel
	s.Spec.Template = y.Spec.Template
	s.Spec.VolumeClaimTemplates = templates
	s.Spec.PodManagementPolicy, s.Spec.UpdateStrategy, s.Spec.Partition = policy, strategy, y.Spec.UpdateStrategy.RollingUpdate.Partition
	s.Spec.WhenDeleted, s.Spec.WhenScaled = whenDeleted, whenScaled
	c.StatefulSets[key(ns, o.Name)] = s
	return ref + " created", nil
}

func (c *Cluster) deleteStatefulSet(s *StatefulSet) {
	ns := s.Metadata.Namespace
	for _, p := range c.StatefulSetPods(s) {
		delete(c.Pods, key(ns, p.Metadata.Name))
		if s.Spec.WhenDeleted == "Delete" {
			for _, t := range s.Spec.VolumeClaimTemplates {
				_ = c.deleteClaim(ns, claimName(t, s, podOrdinal(s, p)))
			}
		}
	}
	delete(c.StatefulSets, key(ns, s.Metadata.Name))
}

// ---------------------------------------------------------------- rollout

func (c *Cluster) rolloutStatefulSet(sub string, s *StatefulSet) (string, error) {
	name := s.Metadata.Name
	switch sub {
	case "status":
		lines := []string{}
		last := ""
		for i := 0; i < 30; i++ {
			c.Reconcile()
			if !c.statefulSetProgressing(s) {
				lines = append(lines, fmt.Sprintf("statefulset rolling update complete %d pods at revision %s...", s.Spec.Replicas, s.Status.UpdateRevision))
				return strings.Join(lines, "\n"), nil
			}
			msg := ""
			if s.Status.ReadyReplicas < s.Spec.Replicas || s.Status.Replicas != s.Spec.Replicas {
				msg = fmt.Sprintf("Waiting for %d pods to be ready...", max(s.Spec.Replicas-s.Status.ReadyReplicas, 1))
			} else {
				msg = fmt.Sprintf("Waiting for partitioned roll out to finish: %d out of %d new pods have been updated...", s.Status.UpdatedReplicas, s.Spec.Replicas)
			}
			if msg != last {
				lines = append(lines, msg)
				last = msg
			}
			if c.statefulSetStuck(s) && i >= 3 {
				return "", errf("%s\nerror: the rollout is not progressing: a Pod of statefulset %q can't become Ready.\nHint: inspect it with 'kubectl get pods' and 'kubectl describe pod %s-<ordinal>'.", strings.Join(lines, "\n"), name, name)
			}
			c.Advance()
		}
		return strings.Join(lines, "\n"), nil
	case "restart":
		if s.Spec.Template.Metadata.Annotations == nil {
			s.Spec.Template.Metadata.Annotations = map[string]string{}
		}
		s.Spec.Template.Metadata.Annotations["kubectl.kubernetes.io/restartedAt"] = c.now().UTC().Format("2006-01-02T15:04:05Z")
		s.Metadata.Generation++
		return "statefulset.apps/" + name + " restarted", nil
	}
	return "", errf("error: rollout %s is not supported for statefulsets in the simulator (use status or restart)", sub)
}

// ---------------------------------------------------------------- render & describe

func (c *Cluster) StatefulSetManifest(s *StatefulSet) map[string]any {
	vcts := []any{}
	for _, t := range s.Spec.VolumeClaimTemplates {
		md := map[string]any{"name": t.Name}
		if len(t.Labels) > 0 {
			md["labels"] = t.Labels
		}
		spec := map[string]any{"accessModes": t.AccessModes, "resources": map[string]any{"requests": map[string]any{"storage": t.Request}}, "volumeMode": "Filesystem"}
		if t.StorageClassName != nil {
			spec["storageClassName"] = *t.StorageClassName
		}
		vcts = append(vcts, map[string]any{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": md, "spec": spec})
	}
	strategy := map[string]any{"type": s.Spec.UpdateStrategy}
	if s.Spec.UpdateStrategy == "RollingUpdate" {
		strategy["rollingUpdate"] = map[string]any{"partition": s.Spec.Partition}
	}
	spec := map[string]any{
		"replicas": s.Spec.Replicas, "selector": map[string]any{"matchLabels": s.Spec.Selector.MatchLabels},
		"template": templateManifest(s.Spec.Template), "podManagementPolicy": s.Spec.PodManagementPolicy, "updateStrategy": strategy,
		"persistentVolumeClaimRetentionPolicy": map[string]any{"whenDeleted": s.Spec.WhenDeleted, "whenScaled": s.Spec.WhenScaled},
	}
	if s.Spec.ServiceName != "" {
		spec["serviceName"] = s.Spec.ServiceName
	}
	if len(vcts) > 0 {
		spec["volumeClaimTemplates"] = vcts
	}
	return map[string]any{"apiVersion": "apps/v1", "kind": "StatefulSet", "metadata": metaManifest(s.Metadata, true), "spec": spec,
		"status": map[string]any{"replicas": s.Status.Replicas, "readyReplicas": s.Status.ReadyReplicas, "currentReplicas": s.Status.CurrentReplicas,
			"updatedReplicas": s.Status.UpdatedReplicas, "currentRevision": s.Status.CurrentRevision, "updateRevision": s.Status.UpdateRevision,
			"observedGeneration": s.Metadata.Generation}}
}

func (c *Cluster) describeStatefulSet(ns, name string) (string, error) {
	s := c.StatefulSet(ns, name)
	if s == nil {
		return "", notFound("statefulsets", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", s.Metadata.Name)
	w.kv(0, "Namespace", s.Metadata.Namespace)
	w.kv(0, "CreationTimestamp", s.Metadata.CreationTimestamp.Format("Mon, 02 Jan 2006 15:04:05 -0700"))
	w.kv(0, "Selector", labelString(s.Spec.Selector.MatchLabels))
	w.labels(0, "Labels", s.Metadata.Labels)
	w.labels(0, "Annotations", s.Metadata.Annotations)
	w.kv(0, "Replicas", fmt.Sprintf("%d desired | %d total", s.Spec.Replicas, s.Status.Replicas))
	w.kv(0, "Update Strategy", s.Spec.UpdateStrategy)
	if s.Spec.UpdateStrategy == "RollingUpdate" {
		w.kv(1, "Partition", s.Spec.Partition)
	}
	running, waiting, succeeded, failed := 0, 0, 0, 0
	for _, p := range c.ownedPods(s.Metadata.UID) {
		switch p.Status.Phase {
		case "Running":
			running++
		case "Succeeded":
			succeeded++
		case "Failed":
			failed++
		default:
			waiting++
		}
	}
	w.kv(0, "Pods Status", fmt.Sprintf("%d Running / %d Waiting / %d Succeeded / %d Failed", running, waiting, succeeded, failed))
	w.line(0, "Pod Template:")
	w.labels(1, "Labels", s.Spec.Template.Metadata.Labels)
	sub := &descWriter{}
	c.describeContainers(sub, s.Spec.Template.Spec, nil, ns)
	for _, l := range strings.Split(strings.TrimRight(sub.b.String(), "\n"), "\n") {
		w.line(1, l)
	}
	if len(s.Spec.VolumeClaimTemplates) == 0 {
		w.kv(0, "Volume Claims", "<none>")
	} else {
		w.line(0, "Volume Claims:")
		for _, t := range s.Spec.VolumeClaimTemplates {
			class := "<default>"
			if t.StorageClassName != nil {
				class = *t.StorageClassName
			}
			w.kv(1, "Name", t.Name)
			w.kv(1, "StorageClass", class)
			w.labels(1, "Labels", t.Labels)
			w.kv(1, "Capacity", t.Request)
			w.kv(1, "Access Modes", strings.Join(t.AccessModes, ", "))
		}
	}
	c.eventsFor(w, ns, "StatefulSet", name)
	return w.b.String(), nil
}
