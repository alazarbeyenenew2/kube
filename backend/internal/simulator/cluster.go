package simulator

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"time"
)

const (
	KubernetesVersion = "v1.31.2"
	maxEvents         = 200
	maxObjects        = 400
)

// Cluster is the complete virtual cluster state. It is serialisable so a lab
// session can be persisted and restored after a browser refresh.
type Cluster struct {
	Tick                   int64                               `json:"tick"`
	Seq                    int64                               `json:"seq"`
	CurrentNamespace       string                              `json:"currentNamespace"`
	Nodes                  []*Node                             `json:"nodes"`
	Namespaces             map[string]*Namespace               `json:"namespaces"`
	Pods                   map[string]*Pod                     `json:"pods"`
	Deployments            map[string]*Deployment              `json:"deployments"`
	ReplicaSets            map[string]*ReplicaSet              `json:"replicaSets"`
	Services               map[string]*Service                 `json:"services"`
	ConfigMaps             map[string]*ConfigMap               `json:"configMaps"`
	Secrets                map[string]*Secret                  `json:"secrets"`
	StatefulSets           map[string]*StatefulSet             `json:"statefulSets"`
	PersistentVolumeClaims map[string]*PersistentVolumeClaim   `json:"persistentVolumeClaims"`
	PersistentVolumes      map[string]*PersistentVolume        `json:"persistentVolumes"`
	StorageClasses         map[string]*StorageClass            `json:"storageClasses"`
	ResourceQuotas         map[string]*ResourceQuota           `json:"resourceQuotas"`
	LimitRanges            map[string]*LimitRange              `json:"limitRanges"`
	HPAs                   map[string]*HorizontalPodAutoscaler `json:"horizontalPodAutoscalers"`
	Ingresses              map[string]*Ingress                 `json:"ingresses"`
	IngressClasses         map[string]*IngressClass            `json:"ingressClasses"`
	ServiceAccounts        map[string]*ServiceAccount          `json:"serviceAccounts"`
	Roles                  map[string]*Role                    `json:"roles"`
	ClusterRoles           map[string]*Role                    `json:"clusterRoles"`
	RoleBindings           map[string]*RoleBinding             `json:"roleBindings"`
	ClusterRoleBindings    map[string]*RoleBinding             `json:"clusterRoleBindings"`
	NetworkPolicies        map[string]*NetworkPolicy           `json:"networkPolicies"`
	HelmReleases           map[string]*HelmRelease             `json:"helmReleases"`
	HelmRepos              map[string]string                   `json:"helmRepos"`
	Events                 []Event                             `json:"events"`
	Files                  map[string]string                   `json:"files"`
	ServiceIPCounter       int                                 `json:"serviceIPCounter"`
	NodePortCounter        int                                 `json:"nodePortCounter"`
	CommandCount           int                                 `json:"commandCount"`

	now func() time.Time
}

// NewCluster creates a cluster with one control-plane node, two workers and
// the standard namespaces.
func NewCluster() *Cluster {
	c := &Cluster{
		CurrentNamespace:       "default",
		Namespaces:             map[string]*Namespace{},
		Pods:                   map[string]*Pod{},
		Deployments:            map[string]*Deployment{},
		ReplicaSets:            map[string]*ReplicaSet{},
		Services:               map[string]*Service{},
		ConfigMaps:             map[string]*ConfigMap{},
		Secrets:                map[string]*Secret{},
		Files:                  map[string]string{},
		StatefulSets:           map[string]*StatefulSet{},
		PersistentVolumeClaims: map[string]*PersistentVolumeClaim{},
		PersistentVolumes:      map[string]*PersistentVolume{},
		StorageClasses:         map[string]*StorageClass{},
		ResourceQuotas:         map[string]*ResourceQuota{},
		LimitRanges:            map[string]*LimitRange{},
		ServiceIPCounter:       1,
		NodePortCounter:        30000,
		now:                    time.Now,
	}
	c.initMaps()
	start := c.now().Add(-72 * time.Hour)
	c.Nodes = []*Node{
		{Name: "control-plane", Roles: "control-plane", InternalIP: "172.18.0.2", PodCIDR: "10.244.0.0/24", CPUMilli: 2000, MemoryMi: 4096, Schedulable: false, Ready: true},
		{Name: "worker-1", Roles: "<none>", InternalIP: "172.18.0.3", PodCIDR: "10.244.1.0/24", CPUMilli: 2000, MemoryMi: 4096, Schedulable: true, Ready: true},
		{Name: "worker-2", Roles: "<none>", InternalIP: "172.18.0.4", PodCIDR: "10.244.2.0/24", CPUMilli: 2000, MemoryMi: 4096, Schedulable: true, Ready: true},
	}
	for _, n := range c.Nodes {
		n.Version = KubernetesVersion
		n.CreationTime = start
		n.Labels = map[string]string{"kubernetes.io/hostname": n.Name, "kubernetes.io/os": "linux"}
		if n.Roles == "control-plane" {
			n.Labels["node-role.kubernetes.io/control-plane"] = ""
		}
	}
	for _, ns := range []string{"default", "kube-system", "kube-public", "kube-node-lease"} {
		c.Namespaces[ns] = &Namespace{Metadata: ObjectMeta{Name: ns, UID: c.uid(), CreationTimestamp: start}}
	}
	svc := &Service{Metadata: ObjectMeta{Name: "kubernetes", Namespace: "default", UID: c.uid(), CreationTimestamp: start,
		Labels: map[string]string{"component": "apiserver", "provider": "kubernetes"}}}
	svc.Spec.Type = "ClusterIP"
	svc.Spec.ClusterIP = "10.96.0.1"
	svc.Spec.Ports = []ServicePort{{Name: "https", Protocol: "TCP", Port: 443, TargetPort: 6443}}
	c.Services[key("default", "kubernetes")] = svc
	c.addDefaultStorageClass(start)
	return c
}

// Load restores a cluster from its JSON snapshot.
func Load(data []byte) (*Cluster, error) {
	c := &Cluster{}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, err
	}
	c.now = time.Now
	if c.Files == nil {
		c.Files = map[string]string{}
	}
	// Snapshots saved before storage support was added have no storage state.
	if c.StatefulSets == nil {
		c.StatefulSets = map[string]*StatefulSet{}
	}
	if c.PersistentVolumeClaims == nil {
		c.PersistentVolumeClaims = map[string]*PersistentVolumeClaim{}
	}
	if c.PersistentVolumes == nil {
		c.PersistentVolumes = map[string]*PersistentVolume{}
	}
	if c.ResourceQuotas == nil {
		c.ResourceQuotas = map[string]*ResourceQuota{}
	}
	if c.LimitRanges == nil {
		c.LimitRanges = map[string]*LimitRange{}
	}
	if c.StorageClasses == nil {
		c.StorageClasses = map[string]*StorageClass{}
		c.addDefaultStorageClass(c.now().Add(-72 * time.Hour))
	}
	c.initMaps()
	return c, nil
}

// initMaps creates the maps that snapshots from older versions lack.
func (c *Cluster) initMaps() {
	if c.HPAs == nil {
		c.HPAs = map[string]*HorizontalPodAutoscaler{}
	}
	if c.Ingresses == nil {
		c.Ingresses = map[string]*Ingress{}
	}
	if c.IngressClasses == nil {
		c.IngressClasses = map[string]*IngressClass{}
	}
	if c.ServiceAccounts == nil {
		c.ServiceAccounts = map[string]*ServiceAccount{}
	}
	if c.Roles == nil {
		c.Roles = map[string]*Role{}
	}
	if c.ClusterRoles == nil {
		c.ClusterRoles = map[string]*Role{}
	}
	if c.RoleBindings == nil {
		c.RoleBindings = map[string]*RoleBinding{}
	}
	if c.ClusterRoleBindings == nil {
		c.ClusterRoleBindings = map[string]*RoleBinding{}
	}
	if c.NetworkPolicies == nil {
		c.NetworkPolicies = map[string]*NetworkPolicy{}
	}
	if c.HelmReleases == nil {
		c.HelmReleases = map[string]*HelmRelease{}
	}
	if c.HelmRepos == nil {
		c.HelmRepos = map[string]string{}
	}
	c.addBuiltinRBAC()
}

// Snapshot serialises the full state.
func (c *Cluster) Snapshot() ([]byte, error) { return json.Marshal(c) }

// SetClock overrides the wall clock (used by tests).
func (c *Cluster) SetClock(now func() time.Time) { c.now = now }

func key(ns, name string) string { return ns + "/" + name }

const suffixAlphabet = "bcdfghjklmnpqrstvwxz2456789"

func hashString(s string, n int) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	v := h.Sum64()
	out := make([]byte, n)
	for i := range out {
		out[i] = suffixAlphabet[v%uint64(len(suffixAlphabet))]
		v /= uint64(len(suffixAlphabet))
		if v == 0 {
			v = h.Sum64() + uint64(i)*7919
		}
	}
	return string(out)
}

func (c *Cluster) nextSeq() int64 { c.Seq++; return c.Seq }

func (c *Cluster) uid() string {
	s := c.nextSeq()
	h := hashString(fmt.Sprintf("uid-%d", s), 12)
	return fmt.Sprintf("%s-%04d-%s", h[:8], s%10000, h[8:])
}

func (c *Cluster) randomSuffix() string { return hashString(fmt.Sprintf("pod-%d", c.nextSeq()), 5) }

func (c *Cluster) newMeta(ns, name string) ObjectMeta {
	return ObjectMeta{Name: name, Namespace: ns, UID: c.uid(), CreationTimestamp: c.now(), CreatedTick: c.Tick}
}

func (c *Cluster) objectCount() int {
	return len(c.Pods) + len(c.Deployments) + len(c.ReplicaSets) + len(c.Services) + len(c.ConfigMaps) + len(c.Secrets) + len(c.Namespaces) +
		len(c.StatefulSets) + len(c.PersistentVolumeClaims) + len(c.PersistentVolumes) + len(c.StorageClasses) +
		len(c.ResourceQuotas) + len(c.LimitRanges) + len(c.HPAs) + len(c.Ingresses) + len(c.IngressClasses) +
		len(c.ServiceAccounts) + len(c.Roles) + len(c.ClusterRoles) + len(c.RoleBindings) + len(c.ClusterRoleBindings) + len(c.NetworkPolicies)
}

func (c *Cluster) checkCapacity() error {
	if c.objectCount() >= maxObjects {
		return fmt.Errorf("lab resource limit reached (%d objects); delete resources or reset the lab", maxObjects)
	}
	return nil
}

func (c *Cluster) event(ns, typ, reason, kind, name, msg string) {
	// Collapse repeated identical events like Kubernetes does.
	for i := len(c.Events) - 1; i >= 0 && i >= len(c.Events)-30; i-- {
		e := &c.Events[i]
		if e.Namespace == ns && e.Reason == reason && e.Kind == kind && e.Name == name && e.Message == msg {
			e.Count++
			e.Tick = c.Tick
			e.Time = c.now()
			return
		}
	}
	c.Events = append(c.Events, Event{Tick: c.Tick, Time: c.now(), Namespace: ns, Type: typ, Reason: reason, Kind: kind, Name: name, Message: msg, Count: 1})
	if len(c.Events) > maxEvents {
		c.Events = c.Events[len(c.Events)-maxEvents:]
	}
}

func (c *Cluster) namespaceExists(ns string) bool { _, ok := c.Namespaces[ns]; return ok }

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// PodsIn returns pods in a namespace ("" = all) sorted by namespace/name.
func (c *Cluster) PodsIn(ns string) []*Pod {
	out := []*Pod{}
	for _, k := range sortedKeys(c.Pods) {
		p := c.Pods[k]
		if ns == "" || p.Metadata.Namespace == ns {
			out = append(out, p)
		}
	}
	return out
}

func (c *Cluster) DeploymentsIn(ns string) []*Deployment {
	out := []*Deployment{}
	for _, k := range sortedKeys(c.Deployments) {
		if d := c.Deployments[k]; ns == "" || d.Metadata.Namespace == ns {
			out = append(out, d)
		}
	}
	return out
}

func (c *Cluster) ReplicaSetsIn(ns string) []*ReplicaSet {
	out := []*ReplicaSet{}
	for _, k := range sortedKeys(c.ReplicaSets) {
		if r := c.ReplicaSets[k]; ns == "" || r.Metadata.Namespace == ns {
			out = append(out, r)
		}
	}
	return out
}

func (c *Cluster) ServicesIn(ns string) []*Service {
	out := []*Service{}
	for _, k := range sortedKeys(c.Services) {
		if s := c.Services[k]; ns == "" || s.Metadata.Namespace == ns {
			out = append(out, s)
		}
	}
	return out
}

func (c *Cluster) ConfigMapsIn(ns string) []*ConfigMap {
	out := []*ConfigMap{}
	for _, k := range sortedKeys(c.ConfigMaps) {
		if s := c.ConfigMaps[k]; ns == "" || s.Metadata.Namespace == ns {
			out = append(out, s)
		}
	}
	return out
}

func (c *Cluster) SecretsIn(ns string) []*Secret {
	out := []*Secret{}
	for _, k := range sortedKeys(c.Secrets) {
		if s := c.Secrets[k]; ns == "" || s.Metadata.Namespace == ns {
			out = append(out, s)
		}
	}
	return out
}

func (c *Cluster) Pod(ns, name string) *Pod               { return c.Pods[key(ns, name)] }
func (c *Cluster) Deployment(ns, name string) *Deployment { return c.Deployments[key(ns, name)] }
func (c *Cluster) Service(ns, name string) *Service       { return c.Services[key(ns, name)] }
func (c *Cluster) ConfigMap(ns, name string) *ConfigMap   { return c.ConfigMaps[key(ns, name)] }
func (c *Cluster) Secret(ns, name string) *Secret         { return c.Secrets[key(ns, name)] }

func (c *Cluster) node(name string) *Node {
	for _, n := range c.Nodes {
		if n.Name == name {
			return n
		}
	}
	return nil
}

func matchesSelector(selector, labels map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}

// Endpoints computes the ready Pods a Service currently selects.
func (c *Cluster) Endpoints(s *Service) []Endpoint {
	out := []Endpoint{}
	if len(s.Spec.Selector) == 0 {
		return out
	}
	for _, p := range c.PodsIn(s.Metadata.Namespace) {
		if !matchesSelector(s.Spec.Selector, p.Metadata.Labels) || !p.Status.Ready {
			continue
		}
		port := 0
		if len(s.Spec.Ports) > 0 {
			port = s.Spec.Ports[0].TargetPort
			if port == 0 {
				port = s.Spec.Ports[0].Port
			}
		}
		out = append(out, Endpoint{PodName: p.Metadata.Name, IP: p.Status.PodIP, Port: port, Node: p.Spec.NodeName})
	}
	return out
}

// MatchingPods returns all pods (ready or not) matching a service selector.
func (c *Cluster) MatchingPods(s *Service) []*Pod {
	out := []*Pod{}
	if len(s.Spec.Selector) == 0 {
		return out
	}
	for _, p := range c.PodsIn(s.Metadata.Namespace) {
		if matchesSelector(s.Spec.Selector, p.Metadata.Labels) {
			out = append(out, p)
		}
	}
	return out
}

func copyMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func deepCopyPodSpec(s PodSpec) PodSpec {
	b, _ := json.Marshal(s)
	var out PodSpec
	_ = json.Unmarshal(b, &out)
	return out
}

func templateHash(t PodTemplate) string {
	b, _ := json.Marshal(struct {
		Labels map[string]string
		Spec   PodSpec
	}{t.Metadata.Labels, t.Spec})
	return hashString(string(b), 10)
}

// NamespaceExists reports whether a namespace exists.
func (c *Cluster) NamespaceExists(ns string) bool { return c.namespaceExists(ns) }

// DeploymentPods returns every Pod owned (through ReplicaSets) by a Deployment.
func (c *Cluster) DeploymentPods(d *Deployment) []*Pod { return c.podsForDeployment(d) }

// RolloutStuck reports whether a Deployment's newest Pods cannot become available.
func (c *Cluster) RolloutStuck(d *Deployment) bool { return c.rolloutStuck(d) }

// CurrentReplicaSet returns the ReplicaSet for a Deployment's current template.
func (c *Cluster) CurrentReplicaSet(d *Deployment) *ReplicaSet { return c.currentReplicaSet(d) }

// PodEnv resolves the environment of a Pod's first container.
func (c *Cluster) PodEnv(p *Pod) map[string]string {
	if len(p.Spec.Containers) == 0 {
		return map[string]string{}
	}
	env, _ := c.containerEnv(p, &p.Spec.Containers[0])
	return env
}
