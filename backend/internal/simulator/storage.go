package simulator

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// Storage is simulated the way a local cluster (kind, k3s) does it: a default
// "standard" StorageClass backed by the local-path provisioner, which creates
// a node-local PersistentVolume for each claim once a Pod needs it. Files
// written into a PVC-backed mount live on the PersistentVolume object, so they
// survive Pod replacement and disappear only when the volume is deleted.

const (
	defaultClassAnnotation = "storageclass.kubernetes.io/is-default-class"
	localPathProvisioner   = "rancher.io/local-path"
	noProvisioner          = "kubernetes.io/no-provisioner"
)

type StorageClass struct {
	Metadata             ObjectMeta        `json:"metadata"`
	Provisioner          string            `json:"provisioner"`
	ReclaimPolicy        string            `json:"reclaimPolicy"`
	VolumeBindingMode    string            `json:"volumeBindingMode"`
	AllowVolumeExpansion *bool             `json:"allowVolumeExpansion,omitempty"`
	Parameters           map[string]string `json:"parameters,omitempty"`
}

func (sc *StorageClass) IsDefault() bool {
	return sc.Metadata.Annotations[defaultClassAnnotation] == "true"
}

func (sc *StorageClass) canExpand() bool {
	return sc.AllowVolumeExpansion != nil && *sc.AllowVolumeExpansion
}

type ClaimRef struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	UID       string `json:"uid,omitempty"`
}

type PersistentVolume struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     struct {
		Capacity         string    `json:"capacity"`
		AccessModes      []string  `json:"accessModes"`
		ReclaimPolicy    string    `json:"reclaimPolicy"`
		StorageClassName string    `json:"storageClassName"`
		HostPath         string    `json:"hostPath"`
		ClaimRef         *ClaimRef `json:"claimRef,omitempty"`
		// Node pins a node-local volume to the node where it was first used.
		Node string `json:"node,omitempty"`
	} `json:"spec"`
	Status struct {
		Phase string `json:"phase"` // Available | Bound | Released
	} `json:"status"`
	Dynamic     bool              `json:"dynamic"`
	Terminating bool              `json:"terminating,omitempty"`
	Data        map[string]string `json:"data,omitempty"` // files on the volume, relative to its root
}

type PersistentVolumeClaim struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     struct {
		AccessModes      []string `json:"accessModes"`
		StorageClassName *string  `json:"storageClassName,omitempty"`
		Request          string   `json:"request"`
		VolumeName       string   `json:"volumeName,omitempty"`
	} `json:"spec"`
	Status struct {
		Phase    string `json:"phase"` // Pending | Bound | Lost
		Capacity string `json:"capacity,omitempty"`
		LastTick int64  `json:"lastTick"`
	} `json:"status"`
	Terminating bool `json:"terminating,omitempty"`
	// DefaultedClass records that the class was filled in by the default
	// StorageClass admission, so re-applying a manifest without one is a no-op.
	DefaultedClass bool `json:"defaultedClass,omitempty"`
}

func (pvc *PersistentVolumeClaim) className() string {
	if pvc.Spec.StorageClassName == nil {
		return ""
	}
	return *pvc.Spec.StorageClassName
}

func (c *Cluster) addDefaultStorageClass(created time.Time) {
	sc := &StorageClass{Metadata: ObjectMeta{Name: "standard", UID: c.uid(), CreationTimestamp: created,
		Annotations: map[string]string{defaultClassAnnotation: "true"}},
		Provisioner: localPathProvisioner, ReclaimPolicy: "Delete", VolumeBindingMode: "WaitForFirstConsumer"}
	c.StorageClasses[sc.Metadata.Name] = sc
}

// ---------------------------------------------------------------- quantities

var storageUnits = []struct {
	suffix string
	mult   float64
}{{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40}, {"k", 1e3}, {"K", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12}}

// storageBytes parses a storage quantity ("1Gi", "500Mi", "2G"); -1 if invalid.
func storageBytes(v string) int64 {
	v = strings.TrimSpace(v)
	for _, u := range storageUnits {
		if strings.HasSuffix(v, u.suffix) {
			f, err := strconv.ParseFloat(strings.TrimSuffix(v, u.suffix), 64)
			if err != nil || f < 0 {
				return -1
			}
			return int64(f * u.mult)
		}
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 {
		return -1
	}
	return int64(f)
}

func validStorage(v string) bool { return storageBytes(v) > 0 }

// StorageBytes parses a storage quantity such as "1Gi"; -1 if invalid.
func StorageBytes(v string) int64 { return storageBytes(v) }

var accessModeShort = map[string]string{"ReadWriteOnce": "RWO", "ReadOnlyMany": "ROX", "ReadWriteMany": "RWX", "ReadWriteOncePod": "RWOP"}

func shortModes(modes []string) string {
	out := []string{}
	for _, m := range modes {
		out = append(out, orDefault(accessModeShort[m], m))
	}
	return strings.Join(out, ",")
}

func hasMode(modes []string, m string) bool {
	for _, x := range modes {
		if x == m {
			return true
		}
	}
	return false
}

func modesSubset(want, have []string) bool {
	for _, m := range want {
		if !hasMode(have, m) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- accessors

func (c *Cluster) PVC(ns, name string) *PersistentVolumeClaim {
	return c.PersistentVolumeClaims[key(ns, name)]
}

func (c *Cluster) PV(name string) *PersistentVolume { return c.PersistentVolumes[name] }

func (c *Cluster) StorageClass(name string) *StorageClass { return c.StorageClasses[name] }

// BoundVolume returns the PersistentVolume a claim is bound to, if any.
func (c *Cluster) BoundVolume(pvc *PersistentVolumeClaim) *PersistentVolume {
	if pvc == nil || pvc.Status.Phase != "Bound" {
		return nil
	}
	return c.PersistentVolumes[pvc.Spec.VolumeName]
}

func (c *Cluster) PVCsIn(ns string) []*PersistentVolumeClaim {
	out := []*PersistentVolumeClaim{}
	for _, k := range sortedKeys(c.PersistentVolumeClaims) {
		if p := c.PersistentVolumeClaims[k]; ns == "" || p.Metadata.Namespace == ns {
			out = append(out, p)
		}
	}
	return out
}

func (c *Cluster) PVList() []*PersistentVolume {
	out := []*PersistentVolume{}
	for _, k := range sortedKeys(c.PersistentVolumes) {
		out = append(out, c.PersistentVolumes[k])
	}
	return out
}

func (c *Cluster) StorageClassList() []*StorageClass {
	out := []*StorageClass{}
	for _, k := range sortedKeys(c.StorageClasses) {
		out = append(out, c.StorageClasses[k])
	}
	return out
}

func (c *Cluster) defaultStorageClass() *StorageClass {
	for _, sc := range c.StorageClassList() {
		if sc.IsDefault() {
			return sc
		}
	}
	return nil
}

// PodClaims lists the PersistentVolumeClaims a Pod references.
func PodClaims(p *Pod) []string { return podClaims(p) }

func podClaims(p *Pod) []string {
	out := []string{}
	for _, v := range p.Spec.Volumes {
		if v.PersistentVolumeClaim != nil {
			out = append(out, v.PersistentVolumeClaim.ClaimName)
		}
	}
	return out
}

func podUsesClaim(p *Pod, claim string) bool {
	for _, n := range podClaims(p) {
		if n == claim {
			return true
		}
	}
	return false
}

func podTerminal(p *Pod) bool { return p.Status.Phase == "Succeeded" || p.Status.Phase == "Failed" }

// ClaimUsers lists the non-terminated Pods that reference a claim.
func (c *Cluster) ClaimUsers(pvc *PersistentVolumeClaim) []*Pod {
	out := []*Pod{}
	for _, p := range c.PodsIn(pvc.Metadata.Namespace) {
		if !podTerminal(p) && podUsesClaim(p, pvc.Metadata.Name) {
			out = append(out, p)
		}
	}
	return out
}

// claimInUse mirrors the pvc-protection controller: only scheduled Pods block deletion.
func (c *Cluster) claimInUse(pvc *PersistentVolumeClaim) bool {
	for _, p := range c.ClaimUsers(pvc) {
		if p.Spec.NodeName != "" {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- controllers

func (c *Cluster) newClaim(ns, name string, labels map[string]string, modes []string, class *string, request string) *PersistentVolumeClaim {
	pvc := &PersistentVolumeClaim{Metadata: c.newMeta(ns, name)}
	pvc.Metadata.Labels = labels
	pvc.Spec.AccessModes = append([]string{}, modes...)
	pvc.Spec.Request = request
	if class != nil {
		v := *class
		pvc.Spec.StorageClassName = &v
	} else if sc := c.defaultStorageClass(); sc != nil {
		// The DefaultStorageClass admission plugin fills in the class at creation.
		v := sc.Metadata.Name
		pvc.Spec.StorageClassName = &v
		pvc.DefaultedClass = true
	}
	pvc.Status.Phase = "Pending"
	pvc.Status.LastTick = -1
	c.PersistentVolumeClaims[key(ns, name)] = pvc
	return pvc
}

// reconcileStorage binds claims, provisions volumes and reclaims released ones.
func (c *Cluster) reconcileStorage() bool {
	changed := false
	for _, pvc := range c.PVCsIn("") {
		ns, name := pvc.Metadata.Namespace, pvc.Metadata.Name
		if pvc.Terminating && !c.claimInUse(pvc) {
			delete(c.PersistentVolumeClaims, key(ns, name))
			changed = true
			continue
		}
		switch pvc.Status.Phase {
		case "Bound":
			if c.PersistentVolumes[pvc.Spec.VolumeName] == nil {
				pvc.Status.Phase = "Lost"
				c.event(ns, "Warning", "ClaimLost", "PersistentVolumeClaim", name, fmt.Sprintf("Bound claim has lost its PersistentVolume %q. Data on the volume is lost!", pvc.Spec.VolumeName))
				changed = true
			}
		case "Pending":
			if c.bindClaim(pvc) {
				changed = true
			}
		}
	}
	for _, pv := range c.PVList() {
		if pv.Status.Phase == "Bound" {
			ref := pv.Spec.ClaimRef
			claim := c.PVC(ref.Namespace, ref.Name)
			if claim == nil || claim.Metadata.UID != ref.UID {
				pv.Status.Phase = "Released"
				changed = true
			}
		}
		if pv.Status.Phase == "Released" && pv.Spec.ReclaimPolicy == "Delete" || pv.Terminating && pv.Status.Phase != "Bound" {
			delete(c.PersistentVolumes, pv.Metadata.Name)
			changed = true
		}
	}
	return changed
}

func (c *Cluster) bindClaim(pvc *PersistentVolumeClaim) bool {
	ns, name := pvc.Metadata.Namespace, pvc.Metadata.Name
	// Pending reasons are reported once per tick, like a real controller resync.
	report := pvc.Status.LastTick != c.Tick
	pvc.Status.LastTick = c.Tick
	note := func(typ, reason, msg string) {
		if report {
			c.event(ns, typ, reason, "PersistentVolumeClaim", name, msg)
		}
	}
	class := pvc.className()
	if pv := c.findVolume(pvc, class); pv != nil {
		c.bind(pvc, pv)
		return true
	}
	if pvc.Spec.VolumeName != "" {
		note("Normal", "FailedBinding", fmt.Sprintf("volume %q not found or already bound to another claim", pvc.Spec.VolumeName))
		return false
	}
	if class == "" {
		note("Normal", "FailedBinding", "no persistent volumes available for this claim and no storage class is set")
		return false
	}
	sc := c.StorageClasses[class]
	if sc == nil {
		note("Warning", "ProvisioningFailed", fmt.Sprintf("storageclass.storage.k8s.io %q not found", class))
		return false
	}
	if sc.Provisioner == noProvisioner {
		note("Normal", "FailedBinding", fmt.Sprintf("no persistent volumes available for this claim (StorageClass %q has no provisioner: create a matching PersistentVolume by hand)", class))
		return false
	}
	if sc.VolumeBindingMode == "WaitForFirstConsumer" && len(c.ClaimUsers(pvc)) == 0 {
		note("Normal", "WaitForFirstConsumer", "waiting for first consumer to be created before binding")
		return false
	}
	if sc.Provisioner == localPathProvisioner {
		for _, m := range pvc.Spec.AccessModes {
			if m != "ReadWriteOnce" && m != "ReadWriteOncePod" {
				note("Warning", "ProvisioningFailed", fmt.Sprintf("failed to provision volume with StorageClass %q: NodePath only supports ReadWriteOnce and ReadWriteOncePod (1.22+) access modes", class))
				return false
			}
		}
	}
	pvName := "pvc-" + pvc.Metadata.UID
	pv := &PersistentVolume{Metadata: c.newMeta("", pvName), Dynamic: true}
	pv.Metadata.Annotations = map[string]string{"pv.kubernetes.io/provisioned-by": sc.Provisioner}
	pv.Spec.Capacity = pvc.Spec.Request
	pv.Spec.AccessModes = append([]string{}, pvc.Spec.AccessModes...)
	pv.Spec.ReclaimPolicy = orDefault(sc.ReclaimPolicy, "Delete")
	pv.Spec.StorageClassName = class
	pv.Spec.HostPath = fmt.Sprintf("/var/local-path-provisioner/%s_%s_%s", pvName, ns, name)
	pv.Status.Phase = "Available"
	c.PersistentVolumes[pvName] = pv
	c.event(ns, "Normal", "Provisioning", "PersistentVolumeClaim", name, fmt.Sprintf("External provisioner is provisioning volume for claim %q", ns+"/"+name))
	c.event(ns, "Normal", "ProvisioningSucceeded", "PersistentVolumeClaim", name, "Successfully provisioned volume "+pvName)
	c.bind(pvc, pv)
	return true
}

// findVolume picks the smallest Available PersistentVolume that satisfies a claim.
func (c *Cluster) findVolume(pvc *PersistentVolumeClaim, class string) *PersistentVolume {
	want := storageBytes(pvc.Spec.Request)
	var best *PersistentVolume
	for _, pv := range c.PVList() {
		if pv.Status.Phase != "Available" || pv.Terminating {
			continue
		}
		if pvc.Spec.VolumeName != "" && pv.Metadata.Name != pvc.Spec.VolumeName {
			continue
		}
		if ref := pv.Spec.ClaimRef; ref != nil && (ref.Name != pvc.Metadata.Name || orDefault(ref.Namespace, "default") != pvc.Metadata.Namespace) {
			continue // pre-bound to a different claim
		}
		if pv.Spec.StorageClassName != class || storageBytes(pv.Spec.Capacity) < want || !modesSubset(pvc.Spec.AccessModes, pv.Spec.AccessModes) {
			continue
		}
		if best == nil || storageBytes(pv.Spec.Capacity) < storageBytes(best.Spec.Capacity) {
			best = pv
		}
	}
	return best
}

func (c *Cluster) bind(pvc *PersistentVolumeClaim, pv *PersistentVolume) {
	pv.Spec.ClaimRef = &ClaimRef{Namespace: pvc.Metadata.Namespace, Name: pvc.Metadata.Name, UID: pvc.Metadata.UID}
	pv.Status.Phase = "Bound"
	pvc.Spec.VolumeName = pv.Metadata.Name
	pvc.Status.Phase = "Bound"
	pvc.Status.Capacity = pv.Spec.Capacity
	if pvc.Metadata.Annotations == nil {
		pvc.Metadata.Annotations = map[string]string{}
	}
	pvc.Metadata.Annotations["pv.kubernetes.io/bind-completed"] = "yes"
}

// volumeScheduling checks a Pod's claims before it can be placed. It returns
// the only node the Pod may use ("" = any) or a FailedScheduling reason.
func (c *Cluster) volumeScheduling(p *Pod) (node string, reason string) {
	ns := p.Metadata.Namespace
	for _, claim := range podClaims(p) {
		pvc := c.PVC(ns, claim)
		switch {
		case pvc == nil:
			return "", fmt.Sprintf("persistentvolumeclaim %q not found", claim)
		case pvc.Terminating:
			return "", fmt.Sprintf("persistentvolumeclaim %q is being deleted", claim)
		case pvc.Status.Phase != "Bound":
			return "", "pod has unbound immediate PersistentVolumeClaims"
		}
		if hasMode(pvc.Spec.AccessModes, "ReadWriteOncePod") {
			for _, other := range c.ClaimUsers(pvc) {
				if other != p && other.Spec.NodeName != "" {
					return "", "node(s) unavailable due to one or more pods using the same ReadWriteOncePod PersistentVolumeClaim"
				}
			}
		}
		if pv := c.BoundVolume(pvc); pv != nil && pv.Spec.Node != "" {
			if node != "" && node != pv.Spec.Node {
				return "", "node(s) had volume node affinity conflict"
			}
			node = pv.Spec.Node
		}
	}
	return node, ""
}

// pinVolumes records the node of every node-local volume a scheduled Pod uses.
func (c *Cluster) pinVolumes(p *Pod) {
	for _, claim := range podClaims(p) {
		if pv := c.BoundVolume(c.PVC(p.Metadata.Namespace, claim)); pv != nil && pv.Spec.Node == "" {
			pv.Spec.Node = p.Spec.NodeName
		}
	}
}

// ---------------------------------------------------------------- apply

type claimSpecYAML struct {
	AccessModes      []string `yaml:"accessModes"`
	StorageClassName *string  `yaml:"storageClassName"`
	VolumeName       string   `yaml:"volumeName"`
	Resources        struct {
		Requests map[string]string `yaml:"requests"`
	} `yaml:"resources"`
}

type pvcYAML struct {
	Metadata ObjectMeta    `yaml:"metadata"`
	Spec     claimSpecYAML `yaml:"spec"`
}

type pvYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Capacity      map[string]string `yaml:"capacity"`
		AccessModes   []string          `yaml:"accessModes"`
		ReclaimPolicy string            `yaml:"persistentVolumeReclaimPolicy"`
		StorageClass  string            `yaml:"storageClassName"`
		HostPath      *struct {
			Path string `yaml:"path"`
		} `yaml:"hostPath"`
		Local *struct {
			Path string `yaml:"path"`
		} `yaml:"local"`
		ClaimRef *ClaimRef `yaml:"claimRef"`
	} `yaml:"spec"`
}

type scYAML struct {
	Metadata             ObjectMeta        `yaml:"metadata"`
	Provisioner          string            `yaml:"provisioner"`
	ReclaimPolicy        string            `yaml:"reclaimPolicy"`
	VolumeBindingMode    string            `yaml:"volumeBindingMode"`
	AllowVolumeExpansion *bool             `yaml:"allowVolumeExpansion"`
	Parameters           map[string]string `yaml:"parameters"`
}

// checkClaimSpec validates the parts of a claim spec Kubernetes checks on admission.
func checkClaimSpec(kind, name, prefix string, s *claimSpecYAML) error {
	if len(s.AccessModes) == 0 {
		return errf("The %s %q is invalid: %s.accessModes: Required value: at least 1 access mode is required", kind, name, prefix)
	}
	if hasMode(s.AccessModes, "ReadWriteOncePod") && len(s.AccessModes) > 1 {
		return errf("The %s %q is invalid: %s.accessModes: Forbidden: may not use ReadWriteOncePod with other access modes", kind, name, prefix)
	}
	req, ok := s.Resources.Requests["storage"]
	if !ok {
		return errf("The %s %q is invalid: %s.resources.requests.storage: Required value", kind, name, prefix)
	}
	if !validStorage(req) {
		return errf("The %s %q is invalid: %s.resources.requests.storage: Invalid value: %q: must be a positive quantity such as 1Gi or 500Mi", kind, name, prefix, req)
	}
	for k := range s.Resources.Requests {
		if k != "storage" {
			return errf("The %s %q is invalid: %s.resources.requests.%s: Unsupported value: claims only request \"storage\"", kind, name, prefix, k)
		}
	}
	return nil
}

func (c *Cluster) applyPVC(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y pvcYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	if err := checkClaimSpec("PersistentVolumeClaim", o.Name, "spec", &y.Spec); err != nil {
		return "", err
	}
	if err := validateLabels(y.Metadata.Labels); err != nil {
		return "", err
	}
	req := y.Spec.Resources.Requests["storage"]
	if exists {
		pvc := c.PVC(ns, o.Name)
		if pvc.Terminating {
			return "", errf("Error from server (Forbidden): persistentvolumeclaims %q is forbidden: object is being deleted", o.Name)
		}
		sameClass := y.Spec.StorageClassName != nil && *y.Spec.StorageClassName == pvc.className() ||
			y.Spec.StorageClassName == nil && (pvc.DefaultedClass || pvc.Spec.StorageClassName == nil)
		if !reflect.DeepEqual(pvc.Spec.AccessModes, y.Spec.AccessModes) || !sameClass || (y.Spec.VolumeName != "" && y.Spec.VolumeName != pvc.Spec.VolumeName) {
			return "", errf("The PersistentVolumeClaim %q is invalid: spec: Forbidden: spec is immutable after creation except resources.requests and volumeAttributesClassName for bound claims\nTip: a claim's access modes and storage class can't change. Delete the claim (and the Pods that use it) and create it again.", o.Name)
		}
		labelsChanged := !reflect.DeepEqual(pvc.Metadata.Labels, y.Metadata.Labels)
		pvc.Metadata.Labels = y.Metadata.Labels
		if storageBytes(req) == storageBytes(pvc.Spec.Request) {
			if labelsChanged {
				return ref + " configured", nil
			}
			return ref + " unchanged", nil
		}
		if storageBytes(req) < storageBytes(pvc.Spec.Request) {
			return "", errf("The PersistentVolumeClaim %q is invalid: spec.resources.requests.storage: Forbidden: field can not be less than previous value (%s)", o.Name, pvc.Spec.Request)
		}
		sc := c.StorageClasses[pvc.className()]
		pv := c.BoundVolume(pvc)
		if pv == nil || !pv.Dynamic || sc == nil || !sc.canExpand() {
			return "", errf("error: persistentvolumeclaims %q is forbidden: only dynamically provisioned pvc can be resized and the storageclass that provisions the pvc must support resize", o.Name)
		}
		pvc.Spec.Request = req
		pv.Spec.Capacity = req
		pvc.Status.Capacity = req
		c.event(ns, "Normal", "FileSystemResizeSuccessful", "PersistentVolumeClaim", o.Name, "MountVolume.NodeExpandVolume succeeded for volume "+pv.Metadata.Name)
		return ref + " configured", nil
	}
	if err := c.admitClaim(ns, o.Name, req); err != nil {
		return "", errf("Error from server (Forbidden): %v", err)
	}
	pvc := c.newClaim(ns, o.Name, y.Metadata.Labels, y.Spec.AccessModes, y.Spec.StorageClassName, req)
	pvc.Metadata.Annotations = y.Metadata.Annotations
	pvc.Spec.VolumeName = y.Spec.VolumeName
	return ref + " created", nil
}

func (c *Cluster) applyPV(o ParsedObject, ref string, exists bool) (string, error) {
	var y pvYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	capStr, ok := y.Spec.Capacity["storage"]
	if !ok || !validStorage(capStr) {
		return "", errf("The PersistentVolume %q is invalid: spec.capacity.storage: Invalid value: %q: must be a positive quantity such as 1Gi", o.Name, capStr)
	}
	if len(y.Spec.AccessModes) == 0 {
		return "", errf("The PersistentVolume %q is invalid: spec.accessModes: Required value", o.Name)
	}
	path := ""
	switch {
	case y.Spec.HostPath != nil:
		path = y.Spec.HostPath.Path
	case y.Spec.Local != nil:
		path = y.Spec.Local.Path
	default:
		return "", errf("The PersistentVolume %q is invalid: spec: Required value: must specify a volume type (the simulator supports hostPath and local)", o.Name)
	}
	if !strings.HasPrefix(path, "/") {
		return "", errf("The PersistentVolume %q is invalid: spec.hostPath.path: Invalid value: %q: must be an absolute path", o.Name, path)
	}
	reclaim := orDefault(y.Spec.ReclaimPolicy, "Retain")
	if exists {
		pv := c.PV(o.Name)
		if pv.Spec.StorageClassName != y.Spec.StorageClass || pv.Spec.HostPath != path || !reflect.DeepEqual(pv.Spec.AccessModes, y.Spec.AccessModes) {
			return "", errf("The PersistentVolume %q is invalid: spec.persistentvolumesource: Forbidden: spec.persistentvolumesource is immutable after creation", o.Name)
		}
		if pv.Spec.ReclaimPolicy == reclaim && pv.Spec.Capacity == capStr && reflect.DeepEqual(pv.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		pv.Spec.ReclaimPolicy, pv.Spec.Capacity, pv.Metadata.Labels = reclaim, capStr, y.Metadata.Labels
		return ref + " configured", nil
	}
	pv := &PersistentVolume{Metadata: c.newMeta("", o.Name)}
	pv.Metadata.Labels, pv.Metadata.Annotations = y.Metadata.Labels, y.Metadata.Annotations
	pv.Spec.Capacity = capStr
	pv.Spec.AccessModes = y.Spec.AccessModes
	pv.Spec.ReclaimPolicy = reclaim
	pv.Spec.StorageClassName = y.Spec.StorageClass
	pv.Spec.HostPath = path
	if y.Spec.ClaimRef != nil {
		pv.Spec.ClaimRef = &ClaimRef{Namespace: orDefault(y.Spec.ClaimRef.Namespace, "default"), Name: y.Spec.ClaimRef.Name}
	}
	pv.Status.Phase = "Available"
	c.PersistentVolumes[o.Name] = pv
	return ref + " created", nil
}

func (c *Cluster) applyStorageClass(o ParsedObject, ref string, exists bool) (string, error) {
	var y scYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	if strings.TrimSpace(y.Provisioner) == "" {
		return "", errf("The StorageClass %q is invalid: provisioner: Required value", o.Name)
	}
	reclaim := orDefault(y.ReclaimPolicy, "Delete")
	mode := orDefault(y.VolumeBindingMode, "Immediate")
	if exists {
		sc := c.StorageClass(o.Name)
		if sc.Provisioner != y.Provisioner || sc.ReclaimPolicy != reclaim || sc.VolumeBindingMode != mode || !reflect.DeepEqual(sc.Parameters, y.Parameters) {
			return "", errf("The StorageClass %q is invalid: parameters, provisioner, reclaimPolicy, volumeBindingMode: Forbidden: updates to these fields are forbidden\nTip: delete the StorageClass and create it again (existing volumes keep working).", o.Name)
		}
		if reflect.DeepEqual(sc.AllowVolumeExpansion, y.AllowVolumeExpansion) && reflect.DeepEqual(sc.Metadata.Annotations, y.Metadata.Annotations) && reflect.DeepEqual(sc.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		sc.AllowVolumeExpansion, sc.Metadata.Annotations, sc.Metadata.Labels = y.AllowVolumeExpansion, y.Metadata.Annotations, y.Metadata.Labels
		return ref + " configured", nil
	}
	sc := &StorageClass{Metadata: c.newMeta("", o.Name), Provisioner: y.Provisioner, ReclaimPolicy: reclaim,
		VolumeBindingMode: mode, AllowVolumeExpansion: y.AllowVolumeExpansion, Parameters: y.Parameters}
	sc.Metadata.Labels, sc.Metadata.Annotations = y.Metadata.Labels, y.Metadata.Annotations
	c.StorageClasses[o.Name] = sc
	return ref + " created", nil
}

// ---------------------------------------------------------------- delete

func (c *Cluster) deleteClaim(ns, name string) error {
	pvc := c.PVC(ns, name)
	if pvc == nil {
		return notFound("persistentvolumeclaims", name)
	}
	if c.claimInUse(pvc) {
		// The kubernetes.io/pvc-protection finalizer keeps it until no Pod uses it.
		pvc.Terminating = true
		return nil
	}
	delete(c.PersistentVolumeClaims, key(ns, name))
	return nil
}

func (c *Cluster) deleteVolume(name string) error {
	pv := c.PV(name)
	if pv == nil {
		return notFound("persistentvolumes", name)
	}
	if pv.Status.Phase == "Bound" {
		pv.Terminating = true // kubernetes.io/pv-protection
		return nil
	}
	delete(c.PersistentVolumes, name)
	return nil
}

// ---------------------------------------------------------------- render

func (c *Cluster) claimStatus(pvc *PersistentVolumeClaim) string {
	if pvc.Terminating {
		return "Terminating"
	}
	return pvc.Status.Phase
}

func pvStatus(pv *PersistentVolume) string {
	if pv.Terminating {
		return "Terminating"
	}
	return pv.Status.Phase
}

func (c *Cluster) PVCManifest(pvc *PersistentVolumeClaim) map[string]any {
	md := metaManifest(pvc.Metadata, true)
	md["finalizers"] = []any{"kubernetes.io/pvc-protection"}
	spec := map[string]any{"accessModes": pvc.Spec.AccessModes, "resources": map[string]any{"requests": map[string]any{"storage": pvc.Spec.Request}}, "volumeMode": "Filesystem"}
	if pvc.Spec.StorageClassName != nil {
		spec["storageClassName"] = *pvc.Spec.StorageClassName
	}
	if pvc.Spec.VolumeName != "" {
		spec["volumeName"] = pvc.Spec.VolumeName
	}
	status := map[string]any{"phase": pvc.Status.Phase}
	if pvc.Status.Phase == "Bound" {
		status["accessModes"] = pvc.Spec.AccessModes
		status["capacity"] = map[string]any{"storage": pvc.Status.Capacity}
	}
	return map[string]any{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": md, "spec": spec, "status": status}
}

func (c *Cluster) PVManifest(pv *PersistentVolume) map[string]any {
	md := metaManifest(pv.Metadata, false)
	md["finalizers"] = []any{"kubernetes.io/pv-protection"}
	spec := map[string]any{"capacity": map[string]any{"storage": pv.Spec.Capacity}, "accessModes": pv.Spec.AccessModes,
		"persistentVolumeReclaimPolicy": pv.Spec.ReclaimPolicy, "volumeMode": "Filesystem",
		"hostPath": map[string]any{"path": pv.Spec.HostPath, "type": "DirectoryOrCreate"}}
	if pv.Spec.StorageClassName != "" {
		spec["storageClassName"] = pv.Spec.StorageClassName
	}
	if r := pv.Spec.ClaimRef; r != nil {
		ref := map[string]any{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "namespace": r.Namespace, "name": r.Name}
		if r.UID != "" {
			ref["uid"] = r.UID
		}
		spec["claimRef"] = ref
	}
	if pv.Spec.Node != "" {
		spec["nodeAffinity"] = map[string]any{"required": map[string]any{"nodeSelectorTerms": []any{map[string]any{"matchExpressions": []any{
			map[string]any{"key": "kubernetes.io/hostname", "operator": "In", "values": []any{pv.Spec.Node}}}}}}}
	}
	return map[string]any{"apiVersion": "v1", "kind": "PersistentVolume", "metadata": md, "spec": spec, "status": map[string]any{"phase": pv.Status.Phase}}
}

func (c *Cluster) StorageClassManifest(sc *StorageClass) map[string]any {
	out := map[string]any{"apiVersion": "storage.k8s.io/v1", "kind": "StorageClass", "metadata": metaManifest(sc.Metadata, false),
		"provisioner": sc.Provisioner, "reclaimPolicy": sc.ReclaimPolicy, "volumeBindingMode": sc.VolumeBindingMode}
	if sc.AllowVolumeExpansion != nil {
		out["allowVolumeExpansion"] = *sc.AllowVolumeExpansion
	}
	if len(sc.Parameters) > 0 {
		out["parameters"] = sc.Parameters
	}
	return out
}

func (c *Cluster) storageRows(res, nsFilter string) (headers, wide []string, rows []row) {
	switch res {
	case "persistentvolumeclaims":
		headers = []string{"NAME", "STATUS", "VOLUME", "CAPACITY", "ACCESS MODES", "STORAGECLASS", "VOLUMEATTRIBUTESCLASS", "AGE"}
		wide = []string{"VOLUMEMODE"}
		for _, pvc := range c.PVCsIn(nsFilter) {
			capacity, modes := "", ""
			if pvc.Status.Phase == "Bound" {
				capacity, modes = pvc.Status.Capacity, shortModes(pvc.Spec.AccessModes)
			}
			rows = append(rows, row{pvc.Metadata.Namespace, pvc.Metadata.Name,
				[]string{pvc.Metadata.Name, c.claimStatus(pvc), pvc.Spec.VolumeName, capacity, modes, orDefault(pvc.className(), "<unset>"), "<unset>", c.age(pvc.Metadata.CreationTimestamp)},
				[]string{"Filesystem"}, pvc.Metadata.Labels, c.PVCManifest(pvc)})
		}
	case "persistentvolumes":
		headers = []string{"NAME", "CAPACITY", "ACCESS MODES", "RECLAIM POLICY", "STATUS", "CLAIM", "STORAGECLASS", "VOLUMEATTRIBUTESCLASS", "REASON", "AGE"}
		wide = []string{"VOLUMEMODE"}
		for _, pv := range c.PVList() {
			claim := ""
			if r := pv.Spec.ClaimRef; r != nil {
				claim = r.Namespace + "/" + r.Name
			}
			rows = append(rows, row{"", pv.Metadata.Name,
				[]string{pv.Metadata.Name, pv.Spec.Capacity, shortModes(pv.Spec.AccessModes), pv.Spec.ReclaimPolicy, pvStatus(pv), claim, pv.Spec.StorageClassName, "<unset>", "", c.age(pv.Metadata.CreationTimestamp)},
				[]string{"Filesystem"}, pv.Metadata.Labels, c.PVManifest(pv)})
		}
	case "storageclasses":
		headers = []string{"NAME", "PROVISIONER", "RECLAIMPOLICY", "VOLUMEBINDINGMODE", "ALLOWVOLUMEEXPANSION", "AGE"}
		for _, sc := range c.StorageClassList() {
			name := sc.Metadata.Name
			if sc.IsDefault() {
				name += " (default)"
			}
			rows = append(rows, row{"", sc.Metadata.Name,
				[]string{name, sc.Provisioner, sc.ReclaimPolicy, sc.VolumeBindingMode, fmt.Sprint(sc.canExpand()), c.age(sc.Metadata.CreationTimestamp)},
				nil, sc.Metadata.Labels, c.StorageClassManifest(sc)})
		}
	}
	return
}

// ---------------------------------------------------------------- describe

func (c *Cluster) describePVC(ns, name string) (string, error) {
	pvc := c.PVC(ns, name)
	if pvc == nil {
		return "", notFound("persistentvolumeclaims", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", pvc.Metadata.Name)
	w.kv(0, "Namespace", pvc.Metadata.Namespace)
	w.kv(0, "StorageClass", pvc.className())
	w.kv(0, "Status", c.claimStatus(pvc))
	w.kv(0, "Volume", pvc.Spec.VolumeName)
	w.labels(0, "Labels", pvc.Metadata.Labels)
	w.labels(0, "Annotations", pvc.Metadata.Annotations)
	w.kv(0, "Finalizers", "[kubernetes.io/pvc-protection]")
	if pvc.Status.Phase == "Bound" {
		w.kv(0, "Capacity", pvc.Status.Capacity)
		w.kv(0, "Access Modes", shortModes(pvc.Spec.AccessModes))
	} else {
		w.kv(0, "Capacity", "")
		w.kv(0, "Access Modes", "")
	}
	w.kv(0, "VolumeMode", "Filesystem")
	users := []string{}
	for _, p := range c.ClaimUsers(pvc) {
		users = append(users, p.Metadata.Name)
	}
	w.kv(0, "Used By", orDefault(strings.Join(users, "\n               "), "<none>"))
	c.eventsFor(w, ns, "PersistentVolumeClaim", name)
	return w.b.String(), nil
}

func (c *Cluster) describePV(name string) (string, error) {
	pv := c.PV(name)
	if pv == nil {
		return "", notFound("persistentvolumes", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", pv.Metadata.Name)
	w.labels(0, "Labels", pv.Metadata.Labels)
	w.labels(0, "Annotations", pv.Metadata.Annotations)
	w.kv(0, "Finalizers", "[kubernetes.io/pv-protection]")
	w.kv(0, "StorageClass", pv.Spec.StorageClassName)
	w.kv(0, "Status", pvStatus(pv))
	claim := ""
	if r := pv.Spec.ClaimRef; r != nil {
		claim = r.Namespace + "/" + r.Name
	}
	w.kv(0, "Claim", claim)
	w.kv(0, "Reclaim Policy", pv.Spec.ReclaimPolicy)
	w.kv(0, "Access Modes", shortModes(pv.Spec.AccessModes))
	w.kv(0, "VolumeMode", "Filesystem")
	w.kv(0, "Capacity", pv.Spec.Capacity)
	if pv.Spec.Node != "" {
		w.line(0, "Node Affinity:")
		w.line(1, "Required Terms:")
		w.kv(2, "Term 0", "kubernetes.io/hostname in ["+pv.Spec.Node+"]")
	} else {
		w.kv(0, "Node Affinity", "<none>")
	}
	w.kv(0, "Message", "")
	w.line(0, "Source:")
	w.kv(1, "Type", "HostPath (bare host directory volume)")
	w.kv(1, "Path", pv.Spec.HostPath)
	w.kv(1, "HostPathType", "DirectoryOrCreate")
	c.eventsFor(w, "", "PersistentVolume", name)
	return w.b.String(), nil
}

func (c *Cluster) describeStorageClass(name string) (string, error) {
	sc := c.StorageClass(name)
	if sc == nil {
		return "", notFound("storageclasses", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", sc.Metadata.Name)
	w.kv(0, "IsDefaultClass", map[bool]string{true: "Yes", false: "No"}[sc.IsDefault()])
	w.labels(0, "Annotations", sc.Metadata.Annotations)
	w.kv(0, "Provisioner", sc.Provisioner)
	w.labels(0, "Parameters", sc.Parameters)
	exp := "<unset>"
	if sc.AllowVolumeExpansion != nil {
		exp = map[bool]string{true: "True", false: "False"}[*sc.AllowVolumeExpansion]
	}
	w.kv(0, "AllowVolumeExpansion", exp)
	w.kv(0, "MountOptions", "<none>")
	w.kv(0, "ReclaimPolicy", sc.ReclaimPolicy)
	w.kv(0, "VolumeBindingMode", sc.VolumeBindingMode)
	w.kv(0, "Events", "<none>")
	return w.b.String(), nil
}
