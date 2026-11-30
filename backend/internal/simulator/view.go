package simulator

import (
	"sort"
	"strings"
)

// View is the read-only snapshot the Cluster Explorer renders. Secret values
// are never included — only key names.
type View struct {
	Tick           int64              `json:"tick"`
	Namespace      string             `json:"namespace"`
	Settled        bool               `json:"settled"`
	Namespaces     []string           `json:"namespaces"`
	Nodes          []NodeView         `json:"nodes"`
	Pods           []PodView          `json:"pods"`
	Deployments    []DeploymentView   `json:"deployments"`
	ReplicaSets    []ReplicaSetView   `json:"replicaSets"`
	Services       []ServiceView      `json:"services"`
	ConfigMaps     []DataView         `json:"configMaps"`
	Secrets        []DataView         `json:"secrets"`
	StatefulSets   []StatefulSetView  `json:"statefulSets"`
	Claims         []ClaimView        `json:"persistentVolumeClaims"`
	Volumes        []VolumeView       `json:"persistentVolumes"`
	StorageClasses []StorageClassView `json:"storageClasses"`
	Events         []Event            `json:"events"`
	Files          []string           `json:"files"`
}

type NodeView struct {
	Name        string `json:"name"`
	Roles       string `json:"roles"`
	Ready       bool   `json:"ready"`
	Schedulable bool   `json:"schedulable"`
	IP          string `json:"ip"`
	CPUUsed     int    `json:"cpuUsed"`
	CPUCap      int    `json:"cpuCap"`
	MemUsed     int    `json:"memUsed"`
	MemCap      int    `json:"memCap"`
}

type PodView struct {
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	Phase      string            `json:"phase"`
	Status     string            `json:"status"`
	Ready      bool              `json:"ready"`
	ReadyText  string            `json:"readyText"`
	Restarts   int               `json:"restarts"`
	Node       string            `json:"node"`
	IP         string            `json:"ip"`
	Labels     map[string]string `json:"labels"`
	Owner      string            `json:"owner"`
	Deployment string            `json:"deployment"`
	Images     []string          `json:"images"`
	Message    string            `json:"message,omitempty"`
	Claims     []string          `json:"claims,omitempty"`
}

type StatefulSetView struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Replicas    int               `json:"replicas"`
	Ready       int               `json:"ready"`
	Updated     int               `json:"updated"`
	ServiceName string            `json:"serviceName"`
	Images      []string          `json:"images"`
	Selector    map[string]string `json:"selector"`
	Claims      []string          `json:"claimTemplates"`
	Progressing bool              `json:"progressing"`
	Stuck       bool              `json:"stuck"`
}

type ClaimView struct {
	Name         string   `json:"name"`
	Namespace    string   `json:"namespace"`
	Status       string   `json:"status"`
	Volume       string   `json:"volume"`
	Request      string   `json:"request"`
	Capacity     string   `json:"capacity"`
	AccessModes  string   `json:"accessModes"`
	StorageClass string   `json:"storageClass"`
	UsedBy       []string `json:"usedBy"`
}

type VolumeView struct {
	Name          string `json:"name"`
	Capacity      string `json:"capacity"`
	AccessModes   string `json:"accessModes"`
	ReclaimPolicy string `json:"reclaimPolicy"`
	Status        string `json:"status"`
	Claim         string `json:"claim"`
	StorageClass  string `json:"storageClass"`
	Node          string `json:"node"`
	Files         int    `json:"files"`
}

type StorageClassView struct {
	Name              string `json:"name"`
	Provisioner       string `json:"provisioner"`
	Default           bool   `json:"default"`
	ReclaimPolicy     string `json:"reclaimPolicy"`
	VolumeBindingMode string `json:"volumeBindingMode"`
}

type DeploymentView struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Replicas    int               `json:"replicas"`
	Ready       int               `json:"ready"`
	Available   int               `json:"available"`
	Updated     int               `json:"updated"`
	Images      []string          `json:"images"`
	Selector    map[string]string `json:"selector"`
	Revision    int               `json:"revision"`
	Progressing bool              `json:"progressing"`
	Stuck       bool              `json:"stuck"`
}

type ReplicaSetView struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Deployment string `json:"deployment"`
	Desired    int    `json:"desired"`
	Current    int    `json:"current"`
	Ready      int    `json:"ready"`
	Revision   int    `json:"revision"`
	Image      string `json:"image"`
}

type ServiceView struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Type      string            `json:"type"`
	ClusterIP string            `json:"clusterIP"`
	Ports     []ServicePort     `json:"ports"`
	Selector  map[string]string `json:"selector"`
	Endpoints []Endpoint        `json:"endpoints"`
	Matching  int               `json:"matching"`
}

type DataView struct {
	Name      string   `json:"name"`
	Namespace string   `json:"namespace"`
	Keys      []string `json:"keys"`
}

func (c *Cluster) View() View {
	v := View{Tick: c.Tick, Namespace: c.CurrentNamespace, Settled: c.IsSettled()}
	v.Namespaces = sortedKeys(c.Namespaces)
	for _, n := range c.Nodes {
		cpu, mem, _ := c.nodeUsage(n)
		v.Nodes = append(v.Nodes, NodeView{n.Name, n.Roles, n.Ready, n.Schedulable, n.InternalIP, cpu, n.CPUMilli, mem, n.MemoryMi})
	}
	rsToDeploy := map[string]string{}
	for _, rs := range c.ReplicaSetsIn("") {
		dep := ""
		if len(rs.Metadata.OwnerReferences) > 0 {
			dep = rs.Metadata.OwnerReferences[0].Name
		}
		rsToDeploy[rs.Metadata.UID] = dep
		img := ""
		if len(rs.Spec.Template.Spec.Containers) > 0 {
			img = rs.Spec.Template.Spec.Containers[0].Image
		}
		v.ReplicaSets = append(v.ReplicaSets, ReplicaSetView{rs.Metadata.Name, rs.Metadata.Namespace, dep, rs.Spec.Replicas, rs.Status.Replicas, rs.Status.ReadyReplicas, rs.Revision, img})
	}
	for _, p := range c.PodsIn("") {
		r, t := podReadyCount(p)
		pv := PodView{Name: p.Metadata.Name, Namespace: p.Metadata.Namespace, Phase: p.Status.Phase, Status: PodDisplayStatus(p),
			Ready: p.Status.Ready, ReadyText: itoa(r) + "/" + itoa(t), Restarts: podRestarts(p), Node: p.Spec.NodeName, IP: p.Status.PodIP,
			Labels: p.Metadata.Labels}
		if len(p.Metadata.OwnerReferences) > 0 {
			o := p.Metadata.OwnerReferences[0]
			pv.Owner = o.Kind + "/" + o.Name
			pv.Deployment = rsToDeploy[o.UID]
		}
		for _, ct := range p.Spec.Containers {
			pv.Images = append(pv.Images, ct.Image)
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Message != "" {
				pv.Message = cs.Message
			}
		}
		pv.Claims = podClaims(p)
		v.Pods = append(v.Pods, pv)
	}
	for _, d := range c.DeploymentsIn("") {
		_, imgs := containerSummary(d.Spec.Template.Spec)
		v.Deployments = append(v.Deployments, DeploymentView{d.Metadata.Name, d.Metadata.Namespace, d.Spec.Replicas, d.Status.ReadyReplicas,
			d.Status.AvailableReplicas, d.Status.UpdatedReplicas, splitComma(imgs), d.Spec.Selector.MatchLabels, d.Revision,
			c.rolloutInProgress(d), c.rolloutStuck(d)})
	}
	for _, s := range c.ServicesIn("") {
		v.Services = append(v.Services, ServiceView{s.Metadata.Name, s.Metadata.Namespace, s.Spec.Type, s.Spec.ClusterIP, s.Spec.Ports,
			s.Spec.Selector, c.Endpoints(s), len(c.MatchingPods(s))})
	}
	for _, cm := range c.ConfigMapsIn("") {
		v.ConfigMaps = append(v.ConfigMaps, DataView{cm.Metadata.Name, cm.Metadata.Namespace, sortedKeys(cm.Data)})
	}
	for _, s := range c.SecretsIn("") {
		v.Secrets = append(v.Secrets, DataView{s.Metadata.Name, s.Metadata.Namespace, sortedKeys(s.Data)})
	}
	for _, s := range c.StatefulSetsIn("") {
		_, imgs := containerSummary(s.Spec.Template.Spec)
		sv := StatefulSetView{Name: s.Metadata.Name, Namespace: s.Metadata.Namespace, Replicas: s.Spec.Replicas, Ready: s.Status.ReadyReplicas,
			Updated: s.Status.UpdatedReplicas, ServiceName: s.Spec.ServiceName, Images: splitComma(imgs), Selector: s.Spec.Selector.MatchLabels,
			Progressing: c.statefulSetProgressing(s), Stuck: c.statefulSetStuck(s)}
		for _, t := range s.Spec.VolumeClaimTemplates {
			sv.Claims = append(sv.Claims, t.Name)
		}
		v.StatefulSets = append(v.StatefulSets, sv)
	}
	for _, pvc := range c.PVCsIn("") {
		cv := ClaimView{Name: pvc.Metadata.Name, Namespace: pvc.Metadata.Namespace, Status: c.claimStatus(pvc), Volume: pvc.Spec.VolumeName,
			Request: pvc.Spec.Request, Capacity: pvc.Status.Capacity, AccessModes: shortModes(pvc.Spec.AccessModes), StorageClass: pvc.className(), UsedBy: []string{}}
		for _, p := range c.ClaimUsers(pvc) {
			cv.UsedBy = append(cv.UsedBy, p.Metadata.Name)
		}
		v.Claims = append(v.Claims, cv)
	}
	for _, pv := range c.PVList() {
		vv := VolumeView{Name: pv.Metadata.Name, Capacity: pv.Spec.Capacity, AccessModes: shortModes(pv.Spec.AccessModes), ReclaimPolicy: pv.Spec.ReclaimPolicy,
			Status: pvStatus(pv), StorageClass: pv.Spec.StorageClassName, Node: pv.Spec.Node}
		if r := pv.Spec.ClaimRef; r != nil {
			vv.Claim = r.Namespace + "/" + r.Name
		}
		for k := range pv.Data {
			if !strings.HasSuffix(k, "/") {
				vv.Files++
			}
		}
		v.Volumes = append(v.Volumes, vv)
	}
	for _, sc := range c.StorageClassList() {
		v.StorageClasses = append(v.StorageClasses, StorageClassView{sc.Metadata.Name, sc.Provisioner, sc.IsDefault(), sc.ReclaimPolicy, sc.VolumeBindingMode})
	}
	evs := c.Events
	if len(evs) > 60 {
		evs = evs[len(evs)-60:]
	}
	v.Events = append([]Event{}, evs...)
	v.Files = sortedKeys(c.Files)
	sort.Strings(v.Files)
	return v
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	b := []byte{}
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func splitComma(s string) []string {
	out := []string{}
	cur := ""
	for _, r := range s {
		if r == ',' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// SaveFile stores a file in the lab's virtual filesystem.
func (c *Cluster) SaveFile(name, content string) error {
	if !dnsSubdomain.MatchString(name) && !fileName.MatchString(name) {
		return errf("invalid file name %q (use letters, digits, '-', '_' and '.', e.g. pod.yaml)", name)
	}
	if len(content) > 64*1024 {
		return errf("file is too large (max 64 KiB)")
	}
	if _, exists := c.Files[name]; !exists && len(c.Files) >= 30 {
		return errf("too many files in this lab (max 30)")
	}
	c.Files[name] = content
	return nil
}

func (c *Cluster) DeleteFile(name string) { delete(c.Files, name) }
