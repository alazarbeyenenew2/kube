package simulator

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type descWriter struct{ b strings.Builder }

func (w *descWriter) kv(indent int, k string, v any) {
	pad := strings.Repeat("  ", indent)
	key := k + ":"
	width := 20 - len(pad)
	if width < len(key)+1 {
		width = len(key) + 1
	}
	fmt.Fprintf(&w.b, "%s%-*s%v\n", pad, width, key, v)
}

func (w *descWriter) line(indent int, s string) {
	fmt.Fprintf(&w.b, "%s%s\n", strings.Repeat("  ", indent), s)
}

func (w *descWriter) labels(indent int, name string, m map[string]string) {
	if len(m) == 0 {
		w.kv(indent, name, "<none>")
		return
	}
	for i, k := range sortedKeys(m) {
		label := ""
		if i == 0 {
			label = name
		}
		pad := strings.Repeat("  ", indent)
		if label != "" {
			fmt.Fprintf(&w.b, "%s%-*s%s=%s\n", pad, 20-len(pad), label+":", k, m[k])
		} else {
			fmt.Fprintf(&w.b, "%s%-*s%s=%s\n", pad, 20-len(pad), "", k, m[k])
		}
	}
}

func (c *Cluster) eventsFor(w *descWriter, ns, kind, name string) {
	rows := [][]string{}
	for _, e := range c.Events {
		if e.Namespace == ns && e.Kind == kind && e.Name == name {
			age := c.age(e.Time)
			if e.Count > 1 {
				age = fmt.Sprintf("%s (x%d)", age, e.Count)
			}
			rows = append(rows, []string{"  " + e.Type, e.Reason, age, eventSource(e.Kind, e.Reason), e.Message})
		}
	}
	if len(rows) == 0 {
		w.kv(0, "Events", "<none>")
		return
	}
	w.line(0, "Events:")
	if len(rows) > 15 {
		rows = rows[len(rows)-15:]
	}
	w.b.WriteString(table([]string{"  Type", "Reason", "Age", "From", "Message"}, append([][]string{{"  ----", "------", "----", "----", "-------"}}, rows...), false))
	w.b.WriteString("\n")
}

func eventSource(kind, reason string) string {
	switch kind {
	case "StatefulSet":
		return "statefulset-controller"
	case "HorizontalPodAutoscaler":
		return "horizontal-pod-autoscaler"
	case "Ingress":
		return "nginx-ingress-controller"
	case "PersistentVolumeClaim", "PersistentVolume":
		if reason == "Provisioning" || reason == "ProvisioningSucceeded" {
			return localPathProvisioner + "_local-path-provisioner"
		}
		if reason == "FileSystemResizeSuccessful" {
			return "kubelet"
		}
		return "persistentvolume-controller"
	}
	switch reason {
	case "Scheduled", "FailedScheduling":
		return "default-scheduler"
	case "ScalingReplicaSet":
		return "deployment-controller"
	case "SuccessfulCreate", "SuccessfulDelete", "Released", "FailedCreate":
		return "replicaset-controller"
	}
	return "kubelet"
}

func (c *Cluster) cmdDescribe(a *Args) (string, error) {
	res, names, err := splitTypeName(a.Pos)
	if err != nil {
		return "", err
	}
	ns, _ := c.nsFromArgs(a)
	if len(names) == 0 {
		names = c.namesOf(res, ns)
		if res == "nodes" {
			for _, n := range c.Nodes {
				names = append(names, n.Name)
			}
		}
		if len(names) == 0 {
			return c.noResources(ns, false), nil
		}
	}
	out := []string{}
	for _, name := range names {
		var s string
		var err error
		switch res {
		case "pods":
			s, err = c.describePod(ns, name)
		case "deployments":
			s, err = c.describeDeployment(ns, name)
		case "replicasets":
			s, err = c.describeReplicaSet(ns, name)
		case "services":
			s, err = c.describeService(ns, name)
		case "configmaps":
			s, err = c.describeConfigMap(ns, name)
		case "secrets":
			s, err = c.describeSecret(ns, name)
		case "nodes":
			s, err = c.describeNode(name)
		case "statefulsets":
			s, err = c.describeStatefulSet(ns, name)
		case "persistentvolumeclaims":
			s, err = c.describePVC(ns, name)
		case "persistentvolumes":
			s, err = c.describePV(name)
		case "storageclasses":
			s, err = c.describeStorageClass(name)
		case "resourcequotas":
			s, err = c.describeQuota(ns, name)
		case "limitranges":
			s, err = c.describeLimitRange(ns, name)
		case "namespaces":
			s, err = c.describeNamespace(name)
		case "horizontalpodautoscalers":
			s, err = c.describeHPA(ns, name)
		case "ingresses":
			s, err = c.describeIngress(ns, name)
		case "ingressclasses":
			s, err = c.describeIngressClass(name)
		case "networkpolicies":
			s, err = c.describeNetworkPolicy(ns, name)
		case "serviceaccounts", "roles", "clusterroles", "rolebindings", "clusterrolebindings":
			s, err = c.describeRBAC(res, ns, name)
		default:
			err = errf("error: describe is not supported for %s in the simulator", res)
		}
		if err != nil {
			return strings.Join(out, "\n\n"), err
		}
		out = append(out, strings.TrimRight(s, "\n"))
	}
	return strings.Join(out, "\n\n\n"), nil
}

func (c *Cluster) describeContainers(w *descWriter, spec PodSpec, statuses []ContainerStatus, ns string) {
	w.line(0, "Containers:")
	for i, ct := range spec.Containers {
		w.line(1, ct.Name+":")
		w.kv(2, "Image", ct.Image)
		if len(ct.Ports) > 0 {
			ps := []string{}
			for _, p := range ct.Ports {
				ps = append(ps, fmt.Sprintf("%d/%s", p.ContainerPort, orDefault(p.Protocol, "TCP")))
			}
			w.kv(2, "Port", strings.Join(ps, ", "))
		} else {
			w.kv(2, "Port", "<none>")
		}
		if len(ct.Command) > 0 {
			w.kv(2, "Command", strings.Join(ct.Command, " "))
		}
		if len(ct.Args) > 0 {
			w.kv(2, "Args", strings.Join(ct.Args, " "))
		}
		if statuses != nil && i < len(statuses) {
			cs := statuses[i]
			switch cs.State {
			case "running":
				w.kv(2, "State", "Running")
			case "terminated":
				w.kv(2, "State", "Terminated")
				w.kv(3, "Reason", cs.Reason)
				w.kv(3, "Exit Code", cs.ExitCode)
			default:
				w.kv(2, "State", "Waiting")
				w.kv(3, "Reason", orDefault(cs.Reason, "ContainerCreating"))
				if cs.Message != "" && cs.LastState != "OOMKilled" {
					w.kv(3, "Message", cs.Message)
				}
			}
			if cs.RestartCount > 0 && cs.LastState != "" {
				w.kv(2, "Last State", "Terminated")
				w.kv(3, "Reason", cs.LastState)
				w.kv(3, "Exit Code", cs.ExitCode)
			}
			w.kv(2, "Ready", boolStr(cs.Ready))
			w.kv(2, "Restart Count", cs.RestartCount)
			if cs.State == "running" && ct.StartupProbe != nil {
				w.kv(2, "Started", boolStr(cs.Started))
			}
		}
		if len(ct.Resources.Limits) > 0 {
			w.line(2, "Limits:")
			for _, k := range sortedKeys(ct.Resources.Limits) {
				w.kv(3, k, ct.Resources.Limits[k])
			}
		}
		if len(ct.Resources.Requests) > 0 {
			w.line(2, "Requests:")
			for _, k := range sortedKeys(ct.Resources.Requests) {
				w.kv(3, k, ct.Resources.Requests[k])
			}
		}
		if ct.LivenessProbe != nil {
			w.kv(2, "Liveness", probeString(ct.LivenessProbe))
		}
		if ct.ReadinessProbe != nil {
			w.kv(2, "Readiness", probeString(ct.ReadinessProbe))
		}
		if ct.StartupProbe != nil {
			w.kv(2, "Startup", probeString(ct.StartupProbe))
		}
		if len(ct.Env) == 0 && len(ct.EnvFrom) == 0 {
			w.kv(2, "Environment", "<none>")
		} else {
			if len(ct.EnvFrom) > 0 {
				w.line(2, "Environment Variables from:")
				for _, ef := range ct.EnvFrom {
					if ef.ConfigMapRef != nil {
						w.line(3, ef.ConfigMapRef.Name+"  ConfigMap  Optional: false")
					}
					if ef.SecretRef != nil {
						w.line(3, ef.SecretRef.Name+"  Secret  Optional: false")
					}
				}
			}
			if len(ct.Env) > 0 {
				w.line(2, "Environment:")
				for _, e := range ct.Env {
					switch {
					case e.ValueFrom != nil && e.ValueFrom.ConfigMapKeyRef != nil:
						r := e.ValueFrom.ConfigMapKeyRef
						w.line(3, fmt.Sprintf("%s:  <set to the key '%s' of config map '%s'>  Optional: false", e.Name, r.Key, r.Name))
					case e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil:
						r := e.ValueFrom.SecretKeyRef
						w.line(3, fmt.Sprintf("%s:  <set to the key '%s' in secret '%s'>  Optional: false", e.Name, r.Key, r.Name))
					default:
						w.line(3, fmt.Sprintf("%s:  %s", e.Name, e.Value))
					}
				}
			}
		}
		if len(ct.VolumeMounts) > 0 {
			w.line(2, "Mounts:")
			for _, m := range ct.VolumeMounts {
				ro := "rw"
				if m.ReadOnly {
					ro = "ro"
				}
				w.line(3, fmt.Sprintf("%s from %s (%s)", m.MountPath, m.Name, ro))
			}
		}
	}
	if len(spec.Volumes) > 0 {
		w.line(0, "Volumes:")
		for _, v := range spec.Volumes {
			w.line(1, v.Name+":")
			switch {
			case v.ConfigMap != nil:
				w.kv(2, "Type", "ConfigMap (a volume populated by a ConfigMap)")
				w.kv(2, "Name", v.ConfigMap.Name)
			case v.Secret != nil:
				w.kv(2, "Type", "Secret (a volume populated by a Secret)")
				w.kv(2, "SecretName", v.Secret.SecretName)
			case v.PersistentVolumeClaim != nil:
				w.kv(2, "Type", "PersistentVolumeClaim (a reference to a PersistentVolumeClaim in the same namespace)")
				w.kv(2, "ClaimName", v.PersistentVolumeClaim.ClaimName)
				w.kv(2, "ReadOnly", boolStr(v.PersistentVolumeClaim.ReadOnly))
			default:
				w.kv(2, "Type", "EmptyDir (a temporary directory that shares a pod's lifetime)")
			}
		}
	}
}

func probeString(p *Probe) string {
	s := ""
	switch {
	case p.HTTPGet != nil:
		s = fmt.Sprintf("http-get http://:%d%s", p.HTTPGet.Port, orDefault(p.HTTPGet.Path, "/"))
	case p.TCPSocket != nil:
		s = fmt.Sprintf("tcp-socket :%d", p.TCPSocket.Port)
	case p.Exec != nil:
		s = "exec [" + strings.Join(p.Exec.Command, " ") + "]"
	}
	return fmt.Sprintf("%s delay=%ds timeout=%ds period=%ds #success=1 #failure=%d", s, p.InitialDelaySeconds, orInt(p.TimeoutSeconds, 1), probePeriod(p), probeThreshold(p))
}

func (c *Cluster) describePod(ns, name string) (string, error) {
	p := c.Pod(ns, name)
	if p == nil {
		return "", notFound("pods", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", p.Metadata.Name)
	w.kv(0, "Namespace", p.Metadata.Namespace)
	if p.Spec.NodeName != "" {
		w.kv(0, "Node", fmt.Sprintf("%s/%s", p.Spec.NodeName, c.node(p.Spec.NodeName).InternalIP))
	} else {
		w.kv(0, "Node", "<none>")
	}
	w.kv(0, "Start Time", p.Metadata.CreationTimestamp.Format(time.RFC1123Z))
	w.labels(0, "Labels", p.Metadata.Labels)
	w.labels(0, "Annotations", p.Metadata.Annotations)
	w.kv(0, "Status", p.Status.Phase)
	w.kv(0, "IP", orDefault(p.Status.PodIP, ""))
	if len(p.Metadata.OwnerReferences) > 0 {
		o := p.Metadata.OwnerReferences[0]
		w.kv(0, "Controlled By", o.Kind+"/"+o.Name)
	}
	w.kv(0, "Service Account", orDefault(p.Spec.ServiceAccountName, "default"))
	c.describeContainers(w, p.Spec, p.Status.ContainerStatuses, ns)
	w.line(0, "Conditions:")
	w.line(1, "Type              Status")
	scheduled := p.Spec.NodeName != ""
	initialised := scheduled
	w.line(1, "PodScheduled      "+boolStr(scheduled))
	w.line(1, "Initialized       "+boolStr(initialised))
	w.line(1, "Ready             "+boolStr(p.Status.Ready))
	w.line(1, "ContainersReady   "+boolStr(p.Status.Ready))
	w.kv(0, "QoS Class", qosClass(p))
	w.kv(0, "Node-Selectors", orDefault(labelString(p.Spec.NodeSelector), "<none>"))
	w.kv(0, "Tolerations", "node.kubernetes.io/not-ready:NoExecute op=Exists for 300s")
	c.eventsFor(w, ns, "Pod", name)
	return w.b.String(), nil
}

func qosClass(p *Pod) string {
	allGuaranteed, any := true, false
	for _, ct := range p.Spec.Containers {
		if len(ct.Resources.Requests) > 0 || len(ct.Resources.Limits) > 0 {
			any = true
		}
		if ct.Resources.Limits["cpu"] == "" || ct.Resources.Limits["memory"] == "" {
			allGuaranteed = false
			continue
		}
		for _, r := range []string{"cpu", "memory"} {
			if req, ok := ct.Resources.Requests[r]; ok && req != ct.Resources.Limits[r] {
				allGuaranteed = false
			}
		}
	}
	switch {
	case !any:
		return "BestEffort"
	case allGuaranteed:
		return "Guaranteed"
	}
	return "Burstable"
}

func (c *Cluster) describeDeployment(ns, name string) (string, error) {
	d := c.Deployment(ns, name)
	if d == nil {
		return "", notFound("deployments", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", d.Metadata.Name)
	w.kv(0, "Namespace", d.Metadata.Namespace)
	w.kv(0, "CreationTimestamp", d.Metadata.CreationTimestamp.Format(time.RFC1123Z))
	w.labels(0, "Labels", d.Metadata.Labels)
	ann := copyMap(d.Metadata.Annotations)
	if ann == nil {
		ann = map[string]string{}
	}
	ann["deployment.kubernetes.io/revision"] = fmt.Sprint(d.Revision)
	w.labels(0, "Annotations", ann)
	w.kv(0, "Selector", labelString(d.Spec.Selector.MatchLabels))
	w.kv(0, "Replicas", fmt.Sprintf("%d desired | %d updated | %d total | %d available | %d unavailable",
		d.Spec.Replicas, d.Status.UpdatedReplicas, d.Status.Replicas, d.Status.AvailableReplicas, d.Status.UnavailableReplicas))
	strategy := orDefault(d.Spec.Strategy, "RollingUpdate")
	w.kv(0, "StrategyType", strategy)
	if strategy == "RollingUpdate" {
		w.kv(0, "RollingUpdateStrategy", "25% max unavailable, 25% max surge")
	}
	w.line(0, "Pod Template:")
	w.labels(1, "Labels", d.Spec.Template.Metadata.Labels)
	sub := &descWriter{}
	c.describeContainers(sub, d.Spec.Template.Spec, nil, ns)
	for _, l := range strings.Split(strings.TrimRight(sub.b.String(), "\n"), "\n") {
		w.line(1, l)
	}
	w.line(0, "Conditions:")
	w.line(1, "Type           Status  Reason")
	w.line(1, "----           ------  ------")
	avail := d.Status.AvailableReplicas >= d.Spec.Replicas-d.Spec.Replicas/4
	reason := "MinimumReplicasAvailable"
	if !avail {
		reason = "MinimumReplicasUnavailable"
	}
	w.line(1, fmt.Sprintf("Available      %-7s %s", boolStr(avail), reason))
	prog, preason := "True", "NewReplicaSetAvailable"
	if c.rolloutInProgress(d) {
		preason = "ReplicaSetUpdated"
		if c.rolloutStuck(d) {
			prog, preason = "False", "ProgressDeadlineExceeded"
		}
	}
	w.line(1, fmt.Sprintf("Progressing    %-7s %s", prog, preason))
	cur := c.currentReplicaSet(d)
	if cur != nil && cur.CreateError != "" {
		w.line(1, fmt.Sprintf("ReplicaFailure %-7s %s", "True", "FailedCreate"))
	}
	old := []string{}
	for _, rs := range c.ownedReplicaSets(d) {
		if rs != cur && rs.Spec.Replicas > 0 {
			old = append(old, fmt.Sprintf("%s (%d/%d replicas created)", rs.Metadata.Name, rs.Status.Replicas, rs.Spec.Replicas))
		}
	}
	w.kv(0, "OldReplicaSets", orDefault(strings.Join(old, ", "), "<none>"))
	if cur != nil {
		w.kv(0, "NewReplicaSet", fmt.Sprintf("%s (%d/%d replicas created)", cur.Metadata.Name, cur.Status.Replicas, cur.Spec.Replicas))
	}
	c.eventsFor(w, ns, "Deployment", name)
	return w.b.String(), nil
}

func (c *Cluster) describeReplicaSet(ns, name string) (string, error) {
	rs := c.ReplicaSets[key(ns, name)]
	if rs == nil {
		return "", notFound("replicasets", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", rs.Metadata.Name)
	w.kv(0, "Namespace", rs.Metadata.Namespace)
	w.kv(0, "Selector", labelString(rs.Spec.Selector.MatchLabels))
	w.labels(0, "Labels", rs.Metadata.Labels)
	if len(rs.Metadata.OwnerReferences) > 0 {
		w.kv(0, "Controlled By", "Deployment/"+rs.Metadata.OwnerReferences[0].Name)
	}
	w.kv(0, "Replicas", fmt.Sprintf("%d current / %d desired", rs.Status.Replicas, rs.Spec.Replicas))
	running, waiting := 0, 0
	for _, p := range c.ownedPods(rs.Metadata.UID) {
		if p.Status.Phase == "Running" {
			running++
		} else {
			waiting++
		}
	}
	w.kv(0, "Pods Status", fmt.Sprintf("%d Running / %d Waiting / 0 Succeeded / 0 Failed", running, waiting))
	w.line(0, "Pod Template:")
	w.labels(1, "Labels", rs.Spec.Template.Metadata.Labels)
	sub := &descWriter{}
	c.describeContainers(sub, rs.Spec.Template.Spec, nil, ns)
	for _, l := range strings.Split(strings.TrimRight(sub.b.String(), "\n"), "\n") {
		w.line(1, l)
	}
	if rs.CreateError != "" {
		w.line(0, "Conditions:")
		w.line(1, "Type             Status  Reason")
		w.line(1, "----             ------  ------")
		w.line(1, "ReplicaFailure   True    FailedCreate")
	}
	c.eventsFor(w, ns, "ReplicaSet", name)
	return w.b.String(), nil
}

func (c *Cluster) describeService(ns, name string) (string, error) {
	s := c.Service(ns, name)
	if s == nil {
		return "", notFound("services", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", s.Metadata.Name)
	w.kv(0, "Namespace", s.Metadata.Namespace)
	w.labels(0, "Labels", s.Metadata.Labels)
	w.kv(0, "Annotations", "<none>")
	w.kv(0, "Selector", labelString(s.Spec.Selector))
	w.kv(0, "Type", s.Spec.Type)
	w.kv(0, "IP Family Policy", "SingleStack")
	w.kv(0, "IP", s.Spec.ClusterIP)
	if s.ExternalIP != "" {
		w.kv(0, "LoadBalancer Ingress", s.ExternalIP)
	}
	eps := []string{}
	for _, e := range c.Endpoints(s) {
		eps = append(eps, fmt.Sprintf("%s:%d", e.IP, e.Port))
	}
	if s.Metadata.Name == "kubernetes" {
		eps = []string{"172.18.0.2:6443"}
	}
	for _, p := range s.Spec.Ports {
		w.kv(0, "Port", fmt.Sprintf("%s  %d/%s", orDefault(p.Name, "<unset>"), p.Port, orDefault(p.Protocol, "TCP")))
		w.kv(0, "TargetPort", fmt.Sprintf("%d/%s", orInt(p.TargetPort, p.Port), orDefault(p.Protocol, "TCP")))
		if p.NodePort > 0 {
			w.kv(0, "NodePort", fmt.Sprintf("%s  %d/TCP", orDefault(p.Name, "<unset>"), p.NodePort))
		}
		w.kv(0, "Endpoints", orDefault(strings.Join(eps, ","), "<none>"))
	}
	w.kv(0, "Session Affinity", "None")
	if len(eps) == 0 && s.Metadata.Name != "kubernetes" {
		matching := c.MatchingPods(s)
		if len(matching) > 0 {
			w.line(0, fmt.Sprintf("# kubelab note: %d pod(s) match the selector but none are Ready yet.", len(matching)))
		} else {
			w.line(0, "# kubelab note: no pods match this selector. Compare it with: kubectl get pods --show-labels")
		}
	}
	c.eventsFor(w, ns, "Service", name)
	return w.b.String(), nil
}

func (c *Cluster) describeConfigMap(ns, name string) (string, error) {
	cm := c.ConfigMap(ns, name)
	if cm == nil {
		return "", notFound("configmaps", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", cm.Metadata.Name)
	w.kv(0, "Namespace", cm.Metadata.Namespace)
	w.labels(0, "Labels", cm.Metadata.Labels)
	w.kv(0, "Annotations", "<none>")
	w.line(0, "")
	w.line(0, "Data")
	w.line(0, "====")
	for _, k := range sortedKeys(cm.Data) {
		w.line(0, k+":")
		w.line(0, "----")
		w.line(0, cm.Data[k])
		w.line(0, "")
	}
	w.line(0, "BinaryData")
	w.line(0, "====")
	w.line(0, "")
	w.line(0, "Events:  <none>")
	return w.b.String(), nil
}

func (c *Cluster) describeSecret(ns, name string) (string, error) {
	s := c.Secret(ns, name)
	if s == nil {
		return "", notFound("secrets", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", s.Metadata.Name)
	w.kv(0, "Namespace", s.Metadata.Namespace)
	w.labels(0, "Labels", s.Metadata.Labels)
	w.kv(0, "Annotations", "<none>")
	w.line(0, "")
	w.kv(0, "Type", s.Type)
	w.line(0, "")
	w.line(0, "Data")
	w.line(0, "====")
	for _, k := range sortedKeys(s.Data) {
		w.line(0, fmt.Sprintf("%s:  %d bytes", k, len(s.Data[k])))
	}
	return w.b.String(), nil
}

func (c *Cluster) describeNode(name string) (string, error) {
	n := c.node(name)
	if n == nil {
		return "", notFound("nodes", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", n.Name)
	w.kv(0, "Roles", n.Roles)
	w.labels(0, "Labels", n.Labels)
	if n.Roles == "control-plane" {
		w.kv(0, "Taints", "node-role.kubernetes.io/control-plane:NoSchedule")
	} else {
		w.kv(0, "Taints", "<none>")
	}
	w.kv(0, "Unschedulable", !n.Schedulable && n.Roles != "control-plane")
	w.line(0, "Conditions:")
	w.line(1, "Type             Status")
	w.line(1, "MemoryPressure   False")
	w.line(1, "DiskPressure     False")
	w.line(1, "PIDPressure      False")
	w.line(1, "Ready            "+boolStr(n.Ready))
	w.line(0, "Addresses:")
	w.kv(1, "InternalIP", n.InternalIP)
	w.kv(1, "Hostname", n.Name)
	w.line(0, "Capacity:")
	w.kv(1, "cpu", n.CPUMilli/1000)
	w.kv(1, "memory", fmt.Sprintf("%dMi", n.MemoryMi))
	w.kv(1, "pods", 110)
	w.line(0, "System Info:")
	w.kv(1, "Kubelet Version", n.Version)
	w.kv(1, "Container Runtime", "containerd://1.7.22")
	w.kv(0, "PodCIDR", n.PodCIDR)
	pods := []*Pod{}
	for _, p := range c.PodsIn("") {
		if p.Spec.NodeName == n.Name {
			pods = append(pods, p)
		}
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Metadata.Name < pods[j].Metadata.Name })
	w.line(0, fmt.Sprintf("Non-terminated Pods:          (%d in total)", len(pods)))
	if len(pods) > 0 {
		rows := [][]string{}
		for _, p := range pods {
			cpu, mem := podRequests(p)
			rows = append(rows, []string{"  " + p.Metadata.Namespace, p.Metadata.Name, fmt.Sprintf("%dm", cpu), fmt.Sprintf("%dMi", mem), c.age(p.Metadata.CreationTimestamp)})
		}
		w.b.WriteString(table([]string{"  Namespace", "Name", "CPU Requests", "Memory Requests", "Age"}, rows, false) + "\n")
	}
	cpu, mem, _ := c.nodeUsage(n)
	w.line(0, "Allocated resources:")
	w.line(1, fmt.Sprintf("cpu      %dm (%d%%)", cpu, cpu*100/n.CPUMilli))
	w.line(1, fmt.Sprintf("memory   %dMi (%d%%)", mem, mem*100/n.MemoryMi))
	w.line(0, "Events:              <none>")
	return w.b.String(), nil
}
