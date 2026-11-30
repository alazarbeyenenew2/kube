package simulator

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Advance moves logical time forward one step and reconciles. Status
// transitions (ContainerCreating -> Running, ErrImagePull -> ImagePullBackOff,
// rolling-update steps) happen only on Advance, which keeps every outcome
// deterministic and reproducible.
func (c *Cluster) Advance() {
	c.Tick++
	c.Reconcile()
	c.reconcileHPAs()
	c.Reconcile()
}

// Settle advances time until the cluster stops changing (bounded).
func (c *Cluster) Settle() {
	c.Advance()
	c.Advance()
	for i := 0; i < 12 && !c.IsSettled(); i++ {
		c.Advance()
	}
}

// IsSettled reports whether any resource is still mid-transition. Crash loops
// and image pull back-offs count as settled: they will not fix themselves.
func (c *Cluster) IsSettled() bool {
	for _, p := range c.Pods {
		if p.Spec.NodeName == "" && p.Status.Reason != "Unschedulable" {
			return false
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Reason == "ContainerCreating" || cs.Reason == "ErrImagePull" {
				return false
			}
			if cs.State == "running" && !cs.Ready && p.Status.Reason != "ProbeFailing" {
				return false
			}
			if cs.State == "running" {
				// An app still starting up may yet be killed by its probes.
				for _, ct := range p.Spec.Containers {
					if ct.Name == cs.Name {
						if info, err := LookupImage(ct.Image); err == nil && !containerUp(cs, info, c.Tick) {
							return false
						}
					}
				}
			}
		}
	}
	for _, d := range c.Deployments {
		if c.rolloutInProgress(d) && !c.rolloutStuck(d) {
			return false
		}
	}
	for _, s := range c.StatefulSets {
		if c.statefulSetProgressing(s) && !c.statefulSetStuck(s) {
			return false
		}
	}
	return c.hpaSettled()
}

// Reconcile runs every controller until desired and observed state converge
// for the current tick.
func (c *Cluster) Reconcile() {
	for i := 0; i < 6; i++ {
		changed := false
		for _, d := range c.DeploymentsIn("") {
			if c.reconcileDeployment(d) {
				changed = true
			}
		}
		for _, rs := range c.ReplicaSetsIn("") {
			if c.reconcileReplicaSet(rs) {
				changed = true
			}
		}
		for _, s := range c.StatefulSetsIn("") {
			if c.reconcileStatefulSet(s) {
				changed = true
			}
		}
		if c.reconcileStorage() {
			changed = true
		}
		for _, p := range c.PodsIn("") {
			c.reconcilePod(p)
		}
		c.updateStatuses()
		if !changed {
			break
		}
	}
}

func (c *Cluster) ownedReplicaSets(d *Deployment) []*ReplicaSet {
	out := []*ReplicaSet{}
	for _, rs := range c.ReplicaSetsIn(d.Metadata.Namespace) {
		for _, o := range rs.Metadata.OwnerReferences {
			if o.UID == d.Metadata.UID {
				out = append(out, rs)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Revision < out[j].Revision })
	return out
}

func (c *Cluster) currentReplicaSet(d *Deployment) *ReplicaSet {
	h := templateHash(d.Spec.Template)
	for _, rs := range c.ownedReplicaSets(d) {
		if rs.TemplateHash == h {
			return rs
		}
	}
	return nil
}

func ceilQuarter(n int) int {
	v := (n + 3) / 4
	if v < 1 {
		v = 1
	}
	return v
}

func (c *Cluster) reconcileDeployment(d *Deployment) bool {
	changed := false
	owned := c.ownedReplicaSets(d)
	maxRev := 0
	for _, rs := range owned {
		if rs.Revision > maxRev {
			maxRev = rs.Revision
		}
	}
	newRS := c.currentReplicaSet(d)
	if newRS == nil {
		h := templateHash(d.Spec.Template)
		newRS = &ReplicaSet{Metadata: c.newMeta(d.Metadata.Namespace, d.Metadata.Name+"-"+h)}
		newRS.Metadata.Labels = copyMap(d.Spec.Template.Metadata.Labels)
		if newRS.Metadata.Labels == nil {
			newRS.Metadata.Labels = map[string]string{}
		}
		newRS.Metadata.Labels["pod-template-hash"] = h
		newRS.Metadata.OwnerReferences = []OwnerReference{{Kind: "Deployment", Name: d.Metadata.Name, UID: d.Metadata.UID}}
		newRS.Spec.Selector = LabelSelector{MatchLabels: copyMap(d.Spec.Selector.MatchLabels)}
		newRS.Spec.Template = d.Spec.Template
		newRS.Spec.Template.Spec = deepCopyPodSpec(d.Spec.Template.Spec)
		newRS.Spec.Template.Metadata.Labels = copyMap(newRS.Metadata.Labels)
		newRS.TemplateHash = h
		newRS.Revision = maxRev + 1
		newRS.ChangeCause = d.Metadata.Annotations["kubernetes.io/change-cause"]
		c.ReplicaSets[key(newRS.Metadata.Namespace, newRS.Metadata.Name)] = newRS
		owned = append(owned, newRS)
		changed = true
	} else if newRS.Revision != maxRev {
		// Rolling back to an older template reuses its ReplicaSet with a new revision number.
		newRS.Revision = maxRev + 1
		newRS.ChangeCause = d.Metadata.Annotations["kubernetes.io/change-cause"]
		changed = true
	}
	d.Revision = newRS.Revision

	desired := d.Spec.Replicas
	total := 0
	oldAvailable := 0
	for _, rs := range owned {
		total += rs.Spec.Replicas
		if rs != newRS {
			oldAvailable += rs.Status.AvailableReplicas
		}
	}
	scale := func(rs *ReplicaSet, n int) {
		if rs.Spec.Replicas == n {
			return
		}
		verb := "up"
		if n < rs.Spec.Replicas {
			verb = "down"
		}
		c.event(d.Metadata.Namespace, "Normal", "ScalingReplicaSet", "Deployment", d.Metadata.Name,
			fmt.Sprintf("Scaled %s replica set %s from %d to %d", verb, rs.Metadata.Name, rs.Spec.Replicas, n))
		rs.Spec.Replicas = n
		changed = true
	}

	hasOld := false
	for _, rs := range owned {
		if rs != newRS && rs.Spec.Replicas > 0 {
			hasOld = true
		}
	}
	if !hasOld || d.Spec.Strategy == "Recreate" {
		for _, rs := range owned {
			if rs != newRS {
				scale(rs, 0)
			}
		}
		scale(newRS, desired)
	} else {
		maxSurge := ceilQuarter(desired)
		maxUnavailable := desired / 4
		if newRS.Spec.Replicas < desired {
			room := desired + maxSurge - total
			if room > 0 {
				n := newRS.Spec.Replicas + room
				if n > desired {
					n = desired
				}
				scale(newRS, n)
			}
		} else if newRS.Spec.Replicas > desired {
			scale(newRS, desired)
		}
		available := newRS.Status.AvailableReplicas + oldAvailable
		canRemove := available - (desired - maxUnavailable)
		for _, rs := range owned {
			if rs == newRS || rs.Spec.Replicas == 0 {
				continue
			}
			// Unavailable old pods can always be removed.
			unavailable := rs.Spec.Replicas - rs.Status.AvailableReplicas
			remove := unavailable
			if canRemove > 0 {
				extra := canRemove
				if extra > rs.Status.AvailableReplicas {
					extra = rs.Status.AvailableReplicas
				}
				remove += extra
				canRemove -= extra
			}
			if remove > 0 {
				n := rs.Spec.Replicas - remove
				if n < 0 {
					n = 0
				}
				scale(rs, n)
			}
		}
	}

	// revisionHistoryLimit: keep 10 old ReplicaSets.
	old := []*ReplicaSet{}
	for _, rs := range owned {
		if rs != newRS && rs.Spec.Replicas == 0 && rs.Status.Replicas == 0 {
			old = append(old, rs)
		}
	}
	for len(old) > 10 {
		delete(c.ReplicaSets, key(old[0].Metadata.Namespace, old[0].Metadata.Name))
		old = old[1:]
	}
	return changed
}

func (c *Cluster) ownedPods(uid string) []*Pod {
	out := []*Pod{}
	for _, p := range c.PodsIn("") {
		for _, o := range p.Metadata.OwnerReferences {
			if o.UID == uid {
				out = append(out, p)
			}
		}
	}
	return out
}

func (c *Cluster) reconcileReplicaSet(rs *ReplicaSet) bool {
	changed := false
	// A Pod whose labels no longer match the selector is orphaned (released),
	// and the ReplicaSet creates a replacement — exactly like Kubernetes.
	for _, p := range c.ownedPods(rs.Metadata.UID) {
		if !matchesSelector(rs.Spec.Selector.MatchLabels, p.Metadata.Labels) {
			p.Metadata.OwnerReferences = nil
			c.event(rs.Metadata.Namespace, "Normal", "Released", "ReplicaSet", rs.Metadata.Name,
				"Pod "+p.Metadata.Name+" no longer matches the selector and was released")
			changed = true
		}
	}
	pods := c.ownedPods(rs.Metadata.UID)
	for len(pods) < rs.Spec.Replicas {
		if c.checkCapacity() != nil {
			c.event(rs.Metadata.Namespace, "Warning", "FailedCreate", "ReplicaSet", rs.Metadata.Name, "lab object limit reached")
			break
		}
		p := &Pod{Metadata: c.newMeta(rs.Metadata.Namespace, rs.Metadata.Name+"-"+c.randomSuffix())}
		p.Metadata.Labels = copyMap(rs.Spec.Template.Metadata.Labels)
		p.Metadata.Annotations = copyMap(rs.Spec.Template.Metadata.Annotations)
		p.Metadata.OwnerReferences = []OwnerReference{{Kind: "ReplicaSet", Name: rs.Metadata.Name, UID: rs.Metadata.UID}}
		p.Spec = deepCopyPodSpec(rs.Spec.Template.Spec)
		if p.Spec.RestartPolicy == "" {
			p.Spec.RestartPolicy = "Always"
		}
		// Admission sees the generateName prefix, so repeated failures read the same.
		realName := p.Metadata.Name
		p.Metadata.Name = rs.Metadata.Name + "-"
		err := c.admitPod(p)
		p.Metadata.Name = realName
		if err != nil {
			if rs.CreateError != err.Error() || rs.CreateTick != c.Tick {
				// Report once per tick, like the controller's retry back-off.
				c.event(rs.Metadata.Namespace, "Warning", "FailedCreate", "ReplicaSet", rs.Metadata.Name, "Error creating: "+err.Error())
			}
			if rs.CreateError != err.Error() {
				changed = true
			}
			rs.CreateError, rs.CreateTick = err.Error(), c.Tick
			break
		}
		rs.CreateError = ""
		c.initPodStatus(p)
		c.Pods[key(p.Metadata.Namespace, p.Metadata.Name)] = p
		c.event(rs.Metadata.Namespace, "Normal", "SuccessfulCreate", "ReplicaSet", rs.Metadata.Name, "Created pod: "+p.Metadata.Name)
		pods = append(pods, p)
		changed = true
	}
	if len(pods) > rs.Spec.Replicas {
		// Prefer removing pods that are not ready, then the newest ones.
		sort.SliceStable(pods, func(i, j int) bool {
			if pods[i].Status.Ready != pods[j].Status.Ready {
				return !pods[i].Status.Ready
			}
			return pods[i].Metadata.CreatedTick > pods[j].Metadata.CreatedTick
		})
		for _, p := range pods[:len(pods)-rs.Spec.Replicas] {
			delete(c.Pods, key(p.Metadata.Namespace, p.Metadata.Name))
			c.event(rs.Metadata.Namespace, "Normal", "SuccessfulDelete", "ReplicaSet", rs.Metadata.Name, "Deleted pod: "+p.Metadata.Name)
		}
		changed = true
	}
	return changed
}

func (c *Cluster) initPodStatus(p *Pod) {
	p.Status = PodStatus{Phase: "Pending", LastTick: -1}
	for _, ctr := range p.Spec.Containers {
		p.Status.ContainerStatuses = append(p.Status.ContainerStatuses, ContainerStatus{
			Name: ctr.Name, Image: ctr.Image, State: "waiting", Reason: "ContainerCreating",
		})
	}
}

// parseCPU returns millicores ("500m", "1", "0.5").
func parseCPU(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if strings.HasSuffix(v, "m") {
		n, _ := strconv.Atoi(strings.TrimSuffix(v, "m"))
		return n
	}
	f, _ := strconv.ParseFloat(v, 64)
	return int(f * 1000)
}

// parseMemory returns MiB ("128Mi", "1Gi", "512M").
func parseMemory(v string) int {
	v = strings.TrimSpace(v)
	units := []struct {
		s string
		f float64
	}{{"Ki", 1.0 / 1024}, {"Mi", 1}, {"Gi", 1024}, {"K", 1.0 / 1000}, {"M", 0.954}, {"G", 954}}
	for _, u := range units {
		if strings.HasSuffix(v, u.s) {
			f, _ := strconv.ParseFloat(strings.TrimSuffix(v, u.s), 64)
			return int(f * u.f)
		}
	}
	f, _ := strconv.ParseFloat(v, 64)
	return int(f / (1024 * 1024))
}

// ValidQuantity reports whether a CPU or memory quantity is well-formed.
func ValidQuantity(resource, v string) bool {
	if resource == "cpu" {
		if strings.HasSuffix(v, "m") {
			_, err := strconv.Atoi(strings.TrimSuffix(v, "m"))
			return err == nil
		}
		_, err := strconv.ParseFloat(v, 64)
		return err == nil
	}
	for _, s := range []string{"Ki", "Mi", "Gi", "Ti", "K", "M", "G", "T"} {
		if strings.HasSuffix(v, s) {
			_, err := strconv.ParseFloat(strings.TrimSuffix(v, s), 64)
			return err == nil
		}
	}
	_, err := strconv.ParseFloat(v, 64)
	return err == nil
}

func podRequests(p *Pod) (cpu, mem int) {
	for _, ctr := range p.Spec.Containers {
		cpu += parseCPU(ctr.Resources.Requests["cpu"])
		mem += parseMemory(ctr.Resources.Requests["memory"])
	}
	return
}

func (c *Cluster) nodeUsage(n *Node) (cpu, mem, pods int) {
	for _, p := range c.Pods {
		if p.Spec.NodeName == n.Name {
			pc, pm := podRequests(p)
			cpu += pc
			mem += pm
			pods++
		}
	}
	return
}

func (c *Cluster) schedule(p *Pod) {
	reqCPU, reqMem := podRequests(p)
	unschedulable := func(msg string) {
		p.Status.Phase = "Pending"
		p.Status.Reason = "Unschedulable"
		for i := range p.Status.ContainerStatuses {
			p.Status.ContainerStatuses[i].Reason = "Pending"
		}
		c.event(p.Metadata.Namespace, "Warning", "FailedScheduling", "Pod", p.Metadata.Name, msg)
	}
	onlyNode, volReason := c.volumeScheduling(p)
	if volReason != "" {
		unschedulable(fmt.Sprintf("0/%d nodes are available: %s. preemption: 0/%d nodes are available: %d Preemption is not helpful for scheduling.", len(c.Nodes), volReason, len(c.Nodes), len(c.Nodes)))
		return
	}
	var best *Node
	bestPods := 1 << 30
	insufficientCPU, insufficientMem, volumeConflict, cordoned, notReady, selectorMismatch := 0, 0, 0, 0, 0, 0
	for _, n := range c.Nodes {
		if n.Roles == "control-plane" {
			continue
		}
		if !n.Ready {
			notReady++
			continue
		}
		if !n.Schedulable {
			cordoned++
			continue
		}
		if !nodeSelectorMatches(p.Spec.NodeSelector, n.Labels) {
			selectorMismatch++
			continue
		}
		if onlyNode != "" && n.Name != onlyNode {
			volumeConflict++
			continue
		}
		cpu, mem, pods := c.nodeUsage(n)
		if cpu+reqCPU > n.CPUMilli {
			insufficientCPU++
			continue
		}
		if mem+reqMem > n.MemoryMi {
			insufficientMem++
			continue
		}
		if pods < bestPods {
			best, bestPods = n, pods
		}
	}
	if best == nil {
		parts := []string{"1 node(s) had untolerated taint {node-role.kubernetes.io/control-plane: }"}
		if notReady > 0 {
			parts = append(parts, fmt.Sprintf("%d node(s) had untolerated taint {node.kubernetes.io/not-ready: }", notReady))
		}
		if cordoned > 0 {
			parts = append(parts, fmt.Sprintf("%d node(s) were unschedulable", cordoned))
		}
		if selectorMismatch > 0 {
			parts = append(parts, fmt.Sprintf("%d node(s) didn't match Pod's node affinity/selector", selectorMismatch))
		}
		if insufficientCPU > 0 {
			parts = append(parts, fmt.Sprintf("%d Insufficient cpu", insufficientCPU))
		}
		if insufficientMem > 0 {
			parts = append(parts, fmt.Sprintf("%d Insufficient memory", insufficientMem))
		}
		if volumeConflict > 0 {
			parts = append(parts, fmt.Sprintf("%d node(s) had volume node affinity conflict", volumeConflict))
		}
		unschedulable(fmt.Sprintf("0/%d nodes are available: %s.", len(c.Nodes), strings.Join(parts, ", ")))
		return
	}
	p.Spec.NodeName = best.Name
	c.pinVolumes(p)
	p.Status.Reason = ""
	best.NextIP++
	idx := 0
	for i, n := range c.Nodes {
		if n == best {
			idx = i
		}
	}
	p.Status.PodIP = fmt.Sprintf("10.244.%d.%d", idx, best.NextIP+1)
	p.Status.StartedTick = c.Tick
	for i := range p.Status.ContainerStatuses {
		p.Status.ContainerStatuses[i].Reason = "ContainerCreating"
	}
	c.event(p.Metadata.Namespace, "Normal", "Scheduled", "Pod", p.Metadata.Name,
		fmt.Sprintf("Successfully assigned %s/%s to %s", p.Metadata.Namespace, p.Metadata.Name, best.Name))
	for _, ctr := range p.Spec.Containers {
		c.event(p.Metadata.Namespace, "Normal", "Pulling", "Pod", p.Metadata.Name, fmt.Sprintf("Pulling image %q", ctr.Image))
	}
}

// containerEnv resolves a container's environment; it reports the first
// missing reference so the Pod can show CreateContainerConfigError.
func (c *Cluster) containerEnv(p *Pod, ctr *Container) (map[string]string, string) {
	env := map[string]string{}
	ns := p.Metadata.Namespace
	for _, ef := range ctr.EnvFrom {
		if ef.ConfigMapRef != nil {
			cm := c.ConfigMap(ns, ef.ConfigMapRef.Name)
			if cm == nil {
				return env, fmt.Sprintf("configmap %q not found", ef.ConfigMapRef.Name)
			}
			for k, v := range cm.Data {
				env[k] = v
			}
		}
		if ef.SecretRef != nil {
			s := c.Secret(ns, ef.SecretRef.Name)
			if s == nil {
				return env, fmt.Sprintf("secret %q not found", ef.SecretRef.Name)
			}
			for k, v := range s.Data {
				env[k] = v
			}
		}
	}
	for _, e := range ctr.Env {
		switch {
		case e.ValueFrom != nil && e.ValueFrom.ConfigMapKeyRef != nil:
			r := e.ValueFrom.ConfigMapKeyRef
			cm := c.ConfigMap(ns, r.Name)
			if cm == nil {
				return env, fmt.Sprintf("configmap %q not found", r.Name)
			}
			v, ok := cm.Data[r.Key]
			if !ok {
				return env, fmt.Sprintf("couldn't find key %s in ConfigMap %s/%s", r.Key, ns, r.Name)
			}
			env[e.Name] = v
		case e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil:
			r := e.ValueFrom.SecretKeyRef
			s := c.Secret(ns, r.Name)
			if s == nil {
				return env, fmt.Sprintf("secret %q not found", r.Name)
			}
			v, ok := s.Data[r.Key]
			if !ok {
				return env, fmt.Sprintf("couldn't find key %s in Secret %s/%s", r.Key, ns, r.Name)
			}
			env[e.Name] = v
		default:
			env[e.Name] = e.Value
		}
	}
	return env, ""
}

func (c *Cluster) missingVolume(p *Pod) string {
	for _, v := range p.Spec.Volumes {
		if v.ConfigMap != nil && c.ConfigMap(p.Metadata.Namespace, v.ConfigMap.Name) == nil {
			return fmt.Sprintf("MountVolume.SetUp failed for volume %q : configmap %q not found", v.Name, v.ConfigMap.Name)
		}
		if v.Secret != nil && c.Secret(p.Metadata.Namespace, v.Secret.SecretName) == nil {
			return fmt.Sprintf("MountVolume.SetUp failed for volume %q : secret %q not found", v.Name, v.Secret.SecretName)
		}
	}
	return ""
}

func containerPorts(ctr *Container, info *ImageInfo) map[int]bool {
	ports := map[int]bool{}
	if info != nil && info.DefaultPort > 0 {
		// The process listens on its default port whether or not it is declared.
		ports[info.DefaultPort] = true
	}
	if info != nil {
		for _, p := range info.ExtraPorts {
			ports[p] = true
		}
	}
	return ports
}

func (c *Cluster) reconcilePod(p *Pod) {
	// Time-based transitions happen at most once per tick.
	if p.Status.LastTick == c.Tick {
		return
	}
	p.Status.LastTick = c.Tick
	if p.Spec.NodeName == "" {
		c.schedule(p)
		if p.Spec.NodeName == "" {
			return
		}
	}
	age := c.Tick - p.Status.StartedTick
	ns, name := p.Metadata.Namespace, p.Metadata.Name
	allReady := true
	anyRunning := false
	phase := "Running"
	p.Status.Reason = ""
	for i := range p.Spec.Containers {
		ctr := &p.Spec.Containers[i]
		cs := &p.Status.ContainerStatuses[i]
		prevReason := cs.Reason
		info, err := LookupImage(ctr.Image)
		if err != nil {
			allReady = false
			phase = "Pending"
			cs.State, cs.Ready = "waiting", false
			if age >= 3 {
				cs.Reason, cs.Message = "ImagePullBackOff", fmt.Sprintf("Back-off pulling image %q", ctr.Image)
				c.event(ns, "Warning", "BackOff", "Pod", name, cs.Message)
			} else if age >= 2 {
				cs.Reason, cs.Message = "ErrImagePull", fmt.Sprintf("Failed to pull image %q: %v", ctr.Image, err)
				if prevReason != "ErrImagePull" {
					c.event(ns, "Warning", "Failed", "Pod", name, cs.Message)
					c.event(ns, "Warning", "Failed", "Pod", name, "Error: ErrImagePull")
				}
			}
			continue
		}
		if age < 2 {
			allReady = false
			phase = "Pending"
			continue
		}
		if msg := c.missingVolume(p); msg != "" {
			allReady = false
			phase = "Pending"
			cs.State, cs.Reason, cs.Message = "waiting", "ContainerCreating", msg
			c.event(ns, "Warning", "FailedMount", "Pod", name, msg)
			continue
		}
		env, missing := c.containerEnv(p, ctr)
		secConfig, secExit := securityStart(p, ctr, info)
		if missing == "" {
			missing = secConfig
		}
		if missing != "" {
			allReady = false
			phase = "Pending"
			cs.State, cs.Ready, cs.Reason, cs.Message = "waiting", false, "CreateContainerConfigError", missing
			c.event(ns, "Warning", "Failed", "Pod", name, "Error: "+missing)
			continue
		}
		if cs.Reason == "ContainerCreating" || cs.Reason == "CreateContainerConfigError" || cs.Reason == "ErrImagePull" || cs.Reason == "ImagePullBackOff" {
			c.event(ns, "Normal", "Pulled", "Pod", name, fmt.Sprintf("Successfully pulled image %q", ctr.Image))
			c.event(ns, "Normal", "Created", "Pod", name, "Created container "+ctr.Name)
			c.event(ns, "Normal", "Started", "Pod", name, "Started container "+ctr.Name)
			cs.State, cs.Reason, cs.Message = "running", "", ""
			cs.StartTick, cs.Started, cs.ProbeFailures = c.Tick, false, 0
			c.runStartupScript(p, i)
		}

		// Does the process exit?
		exitMsg := secExit
		for _, req := range info.RequiredEnv {
			if _, ok := env[req]; !ok && exitMsg == "" {
				exitMsg = fmt.Sprintf("required environment variable %s is not set", req)
			}
		}
		if exitMsg == "" {
			exitMsg = crashesOnStart(ctr)
		}
		exitsCleanly := info.ExitsImmediately && len(ctr.Command) == 0 && len(ctr.Args) == 0
		// The kernel kills a process that grows past its memory limit.
		oom := false
		if lim, ok := ctr.Resources.Limits["memory"]; ok && exitMsg == "" && !exitsCleanly && storageBytes(lim) < int64(info.MemoryMi)<<20 {
			oom = true
			exitMsg = fmt.Sprintf("the container exceeded its memory limit of %s and was killed (exit code 137)", lim)
		}
		if exitMsg != "" || exitsCleanly {
			allReady = false
			cs.Ready = false
			termReason, exitCode := "Error", 1
			switch {
			case oom:
				termReason, exitCode = "OOMKilled", 137
			case exitsCleanly:
				termReason, exitCode = "Completed", 0
			}
			if p.Spec.RestartPolicy == "Never" || p.Spec.RestartPolicy == "OnFailure" && exitsCleanly {
				cs.State, cs.Reason, cs.LastState, cs.ExitCode = "terminated", termReason, termReason, exitCode
				phase = "Failed"
				if exitsCleanly {
					phase = "Succeeded"
				} else {
					cs.Message = exitMsg
				}
				if oom && prevReason != "OOMKilled" {
					c.event(ns, "Warning", "OOMKilled", "Pod", name, "Container "+ctr.Name+": "+exitMsg)
				}
				continue
			}
			if cs.Reason == "CrashLoopBackOff" || cs.Reason == "Error" || cs.Reason == "Completed" || cs.Reason == "OOMKilled" {
				cs.RestartCount++
			}
			cs.LastState, cs.ExitCode = termReason, exitCode
			if cs.RestartCount == 0 && cs.Reason != "Error" && cs.Reason != "Completed" && cs.Reason != "OOMKilled" {
				cs.State, cs.Reason = "terminated", termReason
				if !exitsCleanly {
					cs.Message = exitMsg
				}
				if oom {
					c.event(ns, "Warning", "OOMKilled", "Pod", name, "Container "+ctr.Name+": "+exitMsg)
				}
			} else {
				cs.State, cs.Reason = "waiting", "CrashLoopBackOff"
				if exitMsg != "" {
					cs.Message = exitMsg
				} else {
					cs.Message = "container exited with code 0 and restartPolicy is Always"
				}
				c.event(ns, "Warning", "BackOff", "Pod", name, "Back-off restarting failed container "+ctr.Name+" in pod "+name)
			}
			continue
		}
		if cs.ProbeLoop {
			// The kubelet keeps killing it; back-off until the Pod is replaced.
			cs.State, cs.Reason, cs.Ready = "waiting", "CrashLoopBackOff", false
			allReady = false
			continue
		}
		anyRunning = true
		cs.State = "running"
		cs.Reason = ""
		ready, failing := c.probeContainer(p, i, info)
		if cs.State != "running" {
			anyRunning = false
		}
		cs.Ready = ready
		if !ready {
			allReady = false
			if failing {
				p.Status.Reason = "ProbeFailing"
			}
			continue
		}
	}
	if !anyRunning && phase == "Running" {
		allReady = false
	}
	p.Status.Phase = phase
	p.Status.Ready = allReady && phase == "Running"
}

func (c *Cluster) updateStatuses() {
	for _, rs := range c.ReplicaSets {
		pods := c.ownedPods(rs.Metadata.UID)
		rs.Status.Replicas = len(pods)
		ready := 0
		for _, p := range pods {
			if p.Status.Ready {
				ready++
			}
		}
		rs.Status.ReadyReplicas = ready
		rs.Status.AvailableReplicas = ready
	}
	for _, d := range c.Deployments {
		st := DeploymentStatus{ObservedGeneration: d.Metadata.Generation}
		cur := c.currentReplicaSet(d)
		for _, rs := range c.ownedReplicaSets(d) {
			st.Replicas += rs.Status.Replicas
			st.ReadyReplicas += rs.Status.ReadyReplicas
			st.AvailableReplicas += rs.Status.AvailableReplicas
			if rs == cur {
				st.UpdatedReplicas = rs.Status.Replicas
			}
		}
		st.UnavailableReplicas = d.Spec.Replicas - st.AvailableReplicas
		if st.UnavailableReplicas < 0 {
			st.UnavailableReplicas = 0
		}
		d.Status = st
	}
	for _, s := range c.StatefulSets {
		c.updateStatefulSetStatus(s)
	}
}

func (c *Cluster) rolloutInProgress(d *Deployment) bool {
	cur := c.currentReplicaSet(d)
	if cur == nil {
		return true
	}
	if cur.Status.AvailableReplicas < d.Spec.Replicas || cur.Status.Replicas != d.Spec.Replicas {
		return true
	}
	for _, rs := range c.ownedReplicaSets(d) {
		if rs != cur && rs.Status.Replicas > 0 {
			return true
		}
	}
	return false
}

// rolloutStuck reports a rollout whose new Pods cannot become available.
func (c *Cluster) rolloutStuck(d *Deployment) bool {
	cur := c.currentReplicaSet(d)
	if cur == nil {
		return false
	}
	if cur.CreateError != "" {
		return true
	}
	for _, p := range c.ownedPods(cur.Metadata.UID) {
		if podStuck(p) {
			return true
		}
	}
	return false
}

// PodDisplayStatus mirrors the STATUS column of kubectl get pods.
func PodDisplayStatus(p *Pod) string {
	if p.Status.Reason == "Unschedulable" {
		return "Pending"
	}
	for _, cs := range p.Status.ContainerStatuses {
		if cs.State == "waiting" && cs.Reason != "" {
			return cs.Reason
		}
		if cs.State == "terminated" && cs.Reason != "" {
			return cs.Reason
		}
	}
	return p.Status.Phase
}

func podReadyCount(p *Pod) (int, int) {
	ready := 0
	for _, cs := range p.Status.ContainerStatuses {
		if cs.Ready {
			ready++
		}
	}
	return ready, len(p.Status.ContainerStatuses)
}

func podRestarts(p *Pod) int {
	n := 0
	for _, cs := range p.Status.ContainerStatuses {
		n += cs.RestartCount
	}
	return n
}

// nodeSelectorMatches reports whether a node carries every label of a Pod's nodeSelector.
func nodeSelectorMatches(sel, labels map[string]string) bool {
	for k, v := range sel {
		if got, ok := labels[k]; !ok || got != v {
			return false
		}
	}
	return true
}
