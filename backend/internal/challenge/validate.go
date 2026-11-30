package challenge

import (
	"fmt"
	"strings"

	sim "kubelab/internal/simulator"
)

// Describe produces a human-readable acceptance criterion.
func (r Requirement) Describe() string {
	if r.Description != "" {
		return r.Description
	}
	exp := 0
	if r.Expected != nil {
		exp = *r.Expected
	}
	ns := ""
	if r.Namespace != "" && r.Namespace != "default" {
		ns = fmt.Sprintf(" in namespace `%s`", r.Namespace)
	}
	switch r.Type {
	case "pod_exists":
		return fmt.Sprintf("A Pod named `%s` exists%s", r.Name, ns)
	case "pod_image":
		return fmt.Sprintf("Pod `%s` runs the image `%s`", r.Name, r.Image)
	case "pod_running":
		return fmt.Sprintf("Pod `%s` is Running", r.Name)
	case "pod_ready":
		return fmt.Sprintf("Pod `%s` is Ready", r.Name)
	case "pod_container_port":
		return fmt.Sprintf("Pod `%s` declares container port %d", r.Name, r.Port)
	case "pod_label":
		return fmt.Sprintf("Pod `%s` has the labels %s", r.Name, labelList(r.Labels))
	case "deployment_exists":
		return fmt.Sprintf("A Deployment named `%s` exists%s", r.Name, ns)
	case "deployment_image":
		return fmt.Sprintf("Deployment `%s` uses the image `%s`", r.Name, r.Image)
	case "deployment_replicas":
		return fmt.Sprintf("Deployment `%s` requests %d replicas", r.Name, exp)
	case "available_replicas":
		return fmt.Sprintf("Deployment `%s` has %d available replicas", r.Name, exp)
	case "deployment_revision_min":
		return fmt.Sprintf("Deployment `%s` has been rolled out at least %d times (revision ≥ %d)", r.Name, r.Min, r.Min)
	case "deployment_healthy":
		return fmt.Sprintf("Every Pod of Deployment `%s` is Running and Ready", r.Name)
	case "deployment_env_configmap":
		return fmt.Sprintf("Deployment `%s` reads configuration from ConfigMap `%s`", r.Name, r.ConfigMap)
	case "deployment_env_secret":
		return fmt.Sprintf("Deployment `%s` reads an environment variable from Secret `%s`", r.Name, r.Secret)
	case "deployment_env_value":
		return fmt.Sprintf("Containers of `%s` see %s=%s", r.Name, r.Key, r.Value)
	case "deployment_resources":
		return fmt.Sprintf("Deployment `%s` sets %s requests and limits", r.Name, r.Resource)
	case "deployment_container_port":
		return fmt.Sprintf("Deployment `%s` declares container port %d", r.Name, r.Port)
	case "service_exists":
		return fmt.Sprintf("A Service named `%s` exists%s", r.Name, ns)
	case "service_type":
		return fmt.Sprintf("Service `%s` is of type %s", r.Name, r.ServiceType)
	case "service_port":
		return fmt.Sprintf("Service `%s` listens on port %d", r.Name, r.Port)
	case "service_target_port":
		return fmt.Sprintf("Service `%s` forwards to container port %d", r.Name, r.TargetPort)
	case "service_endpoints":
		return fmt.Sprintf("Service `%s` routes to %d ready Pods", r.Name, exp)
	case "service_selects_deployment":
		return fmt.Sprintf("Service `%s` selects the Pods of Deployment `%s`", r.Name, r.Deployment)
	case "configmap_exists":
		return fmt.Sprintf("A ConfigMap named `%s` exists", r.Name)
	case "configmap_key":
		if r.Value != "" {
			return fmt.Sprintf("ConfigMap `%s` contains %s=%s", r.Name, r.Key, r.Value)
		}
		return fmt.Sprintf("ConfigMap `%s` contains the key `%s`", r.Name, r.Key)
	case "secret_exists":
		return fmt.Sprintf("A Secret named `%s` exists", r.Name)
	case "secret_key":
		return fmt.Sprintf("Secret `%s` contains the key `%s`", r.Name, r.Key)
	case "namespace_exists":
		return fmt.Sprintf("Namespace `%s` exists", r.Name)
	case "no_unhealthy_pods":
		return "No Pod in the namespace is failing (CrashLoopBackOff, ImagePullBackOff, config errors)"
	case "pvc_exists":
		return fmt.Sprintf("A PersistentVolumeClaim named `%s` exists%s", r.Name, ns)
	case "pvc_bound":
		return fmt.Sprintf("PersistentVolumeClaim `%s` is Bound to a volume", r.Name)
	case "pvc_storage":
		return fmt.Sprintf("PersistentVolumeClaim `%s` requests %s of storage", r.Name, r.Value)
	case "pvc_access_mode":
		return fmt.Sprintf("PersistentVolumeClaim `%s` uses the %s access mode", r.Name, r.Value)
	case "pvc_storage_class":
		return fmt.Sprintf("PersistentVolumeClaim `%s` uses the StorageClass `%s`", r.Name, r.Value)
	case "pod_mounts_pvc":
		if r.MountPath != "" {
			return fmt.Sprintf("Pod `%s` mounts claim `%s` at `%s`", r.Name, r.Claim, r.MountPath)
		}
		return fmt.Sprintf("Pod `%s` mounts claim `%s`", r.Name, r.Claim)
	case "deployment_mounts_pvc":
		return fmt.Sprintf("Deployment `%s` mounts claim `%s`", r.Name, r.Claim)
	case "volume_file":
		if r.Value != "" {
			return fmt.Sprintf("The volume of claim `%s` contains `%s` with the text `%s`", r.Claim, r.Path, r.Value)
		}
		return fmt.Sprintf("The volume of claim `%s` contains the file `%s`", r.Claim, r.Path)
	case "pv_exists":
		return fmt.Sprintf("A PersistentVolume named `%s` exists", r.Name)
	case "pv_reclaim_policy":
		return fmt.Sprintf("PersistentVolume `%s` has the reclaim policy %s", r.Name, r.Value)
	case "pv_phase":
		return fmt.Sprintf("PersistentVolume `%s` is %s", r.Name, r.Value)
	case "storageclass_exists":
		return fmt.Sprintf("A StorageClass named `%s` exists", r.Name)
	case "statefulset_exists":
		return fmt.Sprintf("A StatefulSet named `%s` exists%s", r.Name, ns)
	case "statefulset_ready":
		return fmt.Sprintf("StatefulSet `%s` has %d ready replicas", r.Name, exp)
	case "statefulset_storage":
		return fmt.Sprintf("Every Pod of StatefulSet `%s` has its own Bound PersistentVolumeClaim", r.Name)
	case "service_headless":
		return fmt.Sprintf("Service `%s` is headless (clusterIP: None)", r.Name)
	case "quota_exists":
		return fmt.Sprintf("A ResourceQuota named `%s` exists%s", r.Name, ns)
	case "quota_hard":
		return fmt.Sprintf("ResourceQuota `%s` limits %s to %s", r.Name, r.Key, r.Value)
	case "limitrange_exists":
		return fmt.Sprintf("A LimitRange named `%s` exists%s", r.Name, ns)
	case "limitrange_default":
		what := map[string]string{"default": "default limit", "defaultRequest": "default request", "min": "minimum", "max": "maximum"}[r.Key]
		return fmt.Sprintf("LimitRange `%s` sets a container %s of %s=%s", r.Name, what, r.Resource, r.Value)
	case "pod_qos":
		return fmt.Sprintf("Pod `%s` has the QoS class %s", r.Name, r.Value)
	}
	if d := r.describeOps(ns); d != "" {
		return d
	}
	return r.Type
}

func labelList(m map[string]string) string {
	parts := []string{}
	for k, v := range m {
		parts = append(parts, fmt.Sprintf("`%s=%s`", k, v))
	}
	return strings.Join(parts, ", ")
}

// Evaluate checks every requirement against the cluster's actual state —
// never against terminal output.
func Evaluate(def *Definition, c *sim.Cluster) []CheckResult {
	out := []CheckResult{}
	for i, r := range def.Requirements {
		ok, fb := check(r, c)
		if ok && fb == "" {
			fb = "Looks good."
		}
		out = append(out, CheckResult{ID: fmt.Sprintf("req-%d", i), Description: r.Describe(), Passed: ok, Feedback: fb})
	}
	return out
}

func nsOf(r Requirement) string {
	if r.Namespace == "" {
		return "default"
	}
	return r.Namespace
}

func check(r Requirement, c *sim.Cluster) (bool, string) {
	ns := nsOf(r)
	exp := 0
	if r.Expected != nil {
		exp = *r.Expected
	}
	needPod := func() (*sim.Pod, string) {
		p := c.Pod(ns, r.Name)
		if p == nil {
			return nil, fmt.Sprintf("No Pod named `%s` in namespace `%s`. Check the name with `kubectl get pods -n %s`.", r.Name, ns, ns)
		}
		return p, ""
	}
	needDeploy := func(name string) (*sim.Deployment, string) {
		d := c.Deployment(ns, name)
		if d == nil {
			return nil, fmt.Sprintf("No Deployment named `%s` in namespace `%s`.", name, ns)
		}
		return d, ""
	}
	needSvc := func() (*sim.Service, string) {
		s := c.Service(ns, r.Name)
		if s == nil {
			return nil, fmt.Sprintf("No Service named `%s` in namespace `%s`.", r.Name, ns)
		}
		return s, ""
	}
	switch r.Type {
	case "pod_exists":
		_, fb := needPod()
		return fb == "", fb
	case "pod_image":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		for _, ct := range p.Spec.Containers {
			if imageMatches(ct.Image, r.Image) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Pod `%s` uses `%s`, expected `%s`.", r.Name, p.Spec.Containers[0].Image, r.Image)
	case "pod_running":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		st := sim.PodDisplayStatus(p)
		if st == "Running" {
			return true, ""
		}
		return false, fmt.Sprintf("Pod `%s` is `%s`, not Running. Try `kubectl describe pod %s` and read the Events.", r.Name, st, r.Name)
	case "pod_ready":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		if p.Status.Ready {
			return true, ""
		}
		return false, fmt.Sprintf("Pod `%s` is %s but not Ready.", r.Name, sim.PodDisplayStatus(p))
	case "pod_container_port":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		if specHasPort(p.Spec, r.Port) {
			return true, ""
		}
		return false, fmt.Sprintf("Pod `%s` does not declare containerPort %d in its spec (use --port or spec.containers[].ports).", r.Name, r.Port)
	case "pod_label":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		for k, v := range r.Labels {
			if p.Metadata.Labels[k] != v {
				return false, fmt.Sprintf("Pod `%s` is missing label `%s=%s`.", r.Name, k, v)
			}
		}
		return true, ""
	case "deployment_exists":
		_, fb := needDeploy(r.Name)
		return fb == "", fb
	case "deployment_image":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		for _, ct := range d.Spec.Template.Spec.Containers {
			if imageMatches(ct.Image, r.Image) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Deployment `%s` uses `%s`, expected `%s`.", r.Name, d.Spec.Template.Spec.Containers[0].Image, r.Image)
	case "deployment_replicas":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		if d.Spec.Replicas == exp {
			return true, ""
		}
		return false, fmt.Sprintf("Deployment `%s` asks for %d replicas; the task needs %d.", r.Name, d.Spec.Replicas, exp)
	case "available_replicas":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		if d.Status.AvailableReplicas == exp {
			return true, ""
		}
		return false, fmt.Sprintf("Deployment `%s` has %d available replicas, expected %d.", r.Name, d.Status.AvailableReplicas, exp)
	case "deployment_revision_min":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		if d.Revision >= r.Min {
			return true, ""
		}
		return false, fmt.Sprintf("Deployment `%s` is at revision %d. Change its Pod template (for example its image) to trigger a rollout.", r.Name, d.Revision)
	case "deployment_healthy":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		pods := c.DeploymentPods(d)
		if len(pods) == 0 || d.Spec.Replicas == 0 {
			return false, fmt.Sprintf("Deployment `%s` has no Pods.", r.Name)
		}
		for _, p := range pods {
			if !p.Status.Ready {
				return false, fmt.Sprintf("Pod `%s` is `%s`. Investigate it with `kubectl describe pod %s` and `kubectl logs %s`.", p.Metadata.Name, sim.PodDisplayStatus(p), p.Metadata.Name, p.Metadata.Name)
			}
		}
		if d.Status.AvailableReplicas < d.Spec.Replicas {
			return false, fmt.Sprintf("Only %d of %d replicas are available.", d.Status.AvailableReplicas, d.Spec.Replicas)
		}
		return true, ""
	case "deployment_env_configmap", "deployment_env_secret":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		for _, ct := range d.Spec.Template.Spec.Containers {
			for _, ef := range ct.EnvFrom {
				if r.ConfigMap != "" && ef.ConfigMapRef != nil && ef.ConfigMapRef.Name == r.ConfigMap {
					return true, ""
				}
				if r.Secret != "" && ef.SecretRef != nil && ef.SecretRef.Name == r.Secret {
					return true, ""
				}
			}
			for _, e := range ct.Env {
				if e.ValueFrom == nil {
					continue
				}
				if r.ConfigMap != "" && e.ValueFrom.ConfigMapKeyRef != nil && e.ValueFrom.ConfigMapKeyRef.Name == r.ConfigMap && (r.Key == "" || e.ValueFrom.ConfigMapKeyRef.Key == r.Key) {
					return true, ""
				}
				if r.Secret != "" && e.ValueFrom.SecretKeyRef != nil && e.ValueFrom.SecretKeyRef.Name == r.Secret && (r.Key == "" || e.ValueFrom.SecretKeyRef.Key == r.Key) {
					return true, ""
				}
			}
			for _, e := range ct.Env {
				if e.ValueFrom == nil && e.Value != "" && r.Secret != "" {
					return false, fmt.Sprintf("`%s` is set as a plain value in the Pod template. Reference the Secret with valueFrom.secretKeyRef instead, so the value is not stored in the Deployment.", e.Name)
				}
			}
		}
		src := "ConfigMap `" + r.ConfigMap + "`"
		if r.Secret != "" {
			src = "Secret `" + r.Secret + "`"
		}
		return false, fmt.Sprintf("Deployment `%s` doesn't reference %s via env.valueFrom or envFrom.", r.Name, src)
	case "deployment_env_value":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		pods := c.DeploymentPods(d)
		if len(pods) == 0 {
			return false, "The Deployment has no Pods to inspect."
		}
		if v, ok := c.PodEnv(pods[0])[r.Key]; ok && v == r.Value && pods[0].Status.Phase == "Running" {
			return true, ""
		}
		return false, fmt.Sprintf("Containers of `%s` don't see %s=%s yet.", r.Name, r.Key, r.Value)
	case "deployment_resources":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		for _, ct := range d.Spec.Template.Spec.Containers {
			if ct.Resources.Requests[r.Resource] == "" {
				return false, fmt.Sprintf("Container `%s` has no %s request.", ct.Name, r.Resource)
			}
			if ct.Resources.Limits[r.Resource] == "" {
				return false, fmt.Sprintf("Container `%s` has no %s limit.", ct.Name, r.Resource)
			}
		}
		return true, ""
	case "deployment_container_port":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		if specHasPort(d.Spec.Template.Spec, r.Port) {
			return true, ""
		}
		return false, fmt.Sprintf("Deployment `%s` doesn't declare containerPort %d.", r.Name, r.Port)
	case "service_exists":
		_, fb := needSvc()
		return fb == "", fb
	case "service_type":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		if strings.EqualFold(s.Spec.Type, r.ServiceType) {
			return true, ""
		}
		return false, fmt.Sprintf("Service `%s` is %s, expected %s.", r.Name, s.Spec.Type, r.ServiceType)
	case "service_port":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		for _, p := range s.Spec.Ports {
			if p.Port == r.Port {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Service `%s` doesn't expose port %d.", r.Name, r.Port)
	case "service_target_port":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		for _, p := range s.Spec.Ports {
			tp := p.TargetPort
			if tp == 0 {
				tp = p.Port
			}
			if tp == r.TargetPort {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Service `%s` forwards to the wrong container port. Check which port the application listens on.", r.Name)
	case "service_endpoints":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		eps := c.Endpoints(s)
		if len(eps) == exp {
			return true, ""
		}
		if len(eps) == 0 {
			if len(c.MatchingPods(s)) == 0 {
				return false, fmt.Sprintf("Service `%s` selects no Pods. Compare its selector (%s) with `kubectl get pods --show-labels`.", r.Name, labelList(s.Spec.Selector))
			}
			return false, fmt.Sprintf("Service `%s` matches Pods, but none of them are Ready.", r.Name)
		}
		return false, fmt.Sprintf("Service `%s` routes to %d ready Pods, expected %d.", r.Name, len(eps), exp)
	case "service_selects_deployment":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		d, fb := needDeploy(r.Deployment)
		if d == nil {
			return false, fb
		}
		pods := c.DeploymentPods(d)
		matching := c.MatchingPods(s)
		if len(pods) == 0 {
			return false, fmt.Sprintf("Deployment `%s` has no Pods to select.", r.Deployment)
		}
		got := map[string]bool{}
		for _, p := range matching {
			got[p.Metadata.Name] = true
		}
		for _, p := range pods {
			if !got[p.Metadata.Name] {
				return false, fmt.Sprintf("The selector of `%s` (%s) doesn't match the Pod labels of `%s`.", r.Name, labelList(s.Spec.Selector), r.Deployment)
			}
		}
		return true, ""
	case "configmap_exists":
		if c.ConfigMap(ns, r.Name) != nil {
			return true, ""
		}
		return false, fmt.Sprintf("No ConfigMap named `%s` in namespace `%s`.", r.Name, ns)
	case "configmap_key":
		cm := c.ConfigMap(ns, r.Name)
		if cm == nil {
			return false, fmt.Sprintf("No ConfigMap named `%s`.", r.Name)
		}
		v, ok := cm.Data[r.Key]
		if !ok {
			return false, fmt.Sprintf("ConfigMap `%s` has no key `%s` (keys are case-sensitive).", r.Name, r.Key)
		}
		if r.Value != "" && v != r.Value {
			return false, fmt.Sprintf("ConfigMap `%s` key `%s` is `%s`, expected `%s`.", r.Name, r.Key, v, r.Value)
		}
		return true, ""
	case "secret_exists":
		if c.Secret(ns, r.Name) != nil {
			return true, ""
		}
		return false, fmt.Sprintf("No Secret named `%s` in namespace `%s`.", r.Name, ns)
	case "secret_key":
		s := c.Secret(ns, r.Name)
		if s == nil {
			return false, fmt.Sprintf("No Secret named `%s`.", r.Name)
		}
		if _, ok := s.Data[r.Key]; ok {
			return true, ""
		}
		return false, fmt.Sprintf("Secret `%s` has no key `%s`.", r.Name, r.Key)
	case "namespace_exists":
		if c.NamespaceExists(r.Name) {
			return true, ""
		}
		return false, fmt.Sprintf("Namespace `%s` doesn't exist.", r.Name)
	case "pvc_exists", "pvc_bound", "pvc_storage", "pvc_access_mode", "pvc_storage_class":
		return checkClaim(r, c, ns)
	case "pod_mounts_pvc":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		return specMountsClaim(p.Spec, r, "Pod `"+r.Name+"`")
	case "deployment_mounts_pvc":
		d, fb := needDeploy(r.Name)
		if d == nil {
			return false, fb
		}
		return specMountsClaim(d.Spec.Template.Spec, r, "Deployment `"+r.Name+"`")
	case "volume_file":
		pvc := c.PVC(ns, r.Claim)
		if pvc == nil {
			return false, fmt.Sprintf("No PersistentVolumeClaim named `%s`.", r.Claim)
		}
		pv := c.BoundVolume(pvc)
		if pv == nil {
			return false, fmt.Sprintf("Claim `%s` is %s, so it has no volume yet. A Pod must use it before the default StorageClass creates one.", r.Claim, pvc.Status.Phase)
		}
		rel := strings.TrimPrefix(r.Path, "/")
		content, ok := pv.Data[rel]
		if !ok {
			return false, fmt.Sprintf("The volume has no file `%s`. Paths are relative to the volume root: a file written to `<mountPath>/%s` inside the container lands here.", rel, rel)
		}
		if r.Value != "" && !strings.Contains(content, r.Value) {
			return false, fmt.Sprintf("`%s` exists but doesn't contain `%s`.", rel, r.Value)
		}
		return true, ""
	case "pv_exists", "pv_reclaim_policy", "pv_phase":
		pv := c.PV(r.Name)
		if pv == nil {
			return false, fmt.Sprintf("No PersistentVolume named `%s` (PersistentVolumes are cluster-scoped: `kubectl get pv`).", r.Name)
		}
		if r.Type == "pv_reclaim_policy" && !strings.EqualFold(pv.Spec.ReclaimPolicy, r.Value) {
			return false, fmt.Sprintf("PersistentVolume `%s` has reclaim policy %s, expected %s.", r.Name, pv.Spec.ReclaimPolicy, r.Value)
		}
		if r.Type == "pv_phase" && !strings.EqualFold(pv.Status.Phase, r.Value) {
			return false, fmt.Sprintf("PersistentVolume `%s` is %s, expected %s.", r.Name, pv.Status.Phase, r.Value)
		}
		return true, ""
	case "storageclass_exists":
		if c.StorageClass(r.Name) != nil {
			return true, ""
		}
		return false, fmt.Sprintf("No StorageClass named `%s` (`kubectl get storageclass`).", r.Name)
	case "statefulset_exists", "statefulset_ready", "statefulset_storage":
		s := c.StatefulSet(ns, r.Name)
		if s == nil {
			return false, fmt.Sprintf("No StatefulSet named `%s` in namespace `%s`.", r.Name, ns)
		}
		switch r.Type {
		case "statefulset_ready":
			if s.Spec.Replicas != exp {
				return false, fmt.Sprintf("StatefulSet `%s` asks for %d replicas; the task needs %d.", r.Name, s.Spec.Replicas, exp)
			}
			if s.Status.ReadyReplicas != exp {
				for _, p := range c.StatefulSetPods(s) {
					if !p.Status.Ready {
						return false, fmt.Sprintf("%d of %d Pods are Ready; `%s` is `%s`. StatefulSets start Pods one at a time and wait for each to be Ready.", s.Status.ReadyReplicas, exp, p.Metadata.Name, sim.PodDisplayStatus(p))
					}
				}
				return false, fmt.Sprintf("%d of %d Pods are Ready.", s.Status.ReadyReplicas, exp)
			}
		case "statefulset_storage":
			if len(s.Spec.VolumeClaimTemplates) == 0 {
				return false, fmt.Sprintf("StatefulSet `%s` has no volumeClaimTemplates, so its Pods have no storage of their own.", r.Name)
			}
			pods := c.StatefulSetPods(s)
			if len(pods) < s.Spec.Replicas || s.Spec.Replicas == 0 {
				return false, "Not every Pod exists yet."
			}
			for _, p := range pods {
				for _, cl := range sim.PodClaims(p) {
					if pvc := c.PVC(ns, cl); pvc == nil || pvc.Status.Phase != "Bound" {
						return false, fmt.Sprintf("Claim `%s` of Pod `%s` is not Bound.", cl, p.Metadata.Name)
					}
				}
			}
		}
		return true, ""
	case "service_headless":
		s, fb := needSvc()
		if s == nil {
			return false, fb
		}
		if s.Spec.ClusterIP == "None" {
			return true, ""
		}
		return false, fmt.Sprintf("Service `%s` has the virtual IP %s. A headless Service sets `clusterIP: None` (it can't be changed later: delete and recreate it).", r.Name, s.Spec.ClusterIP)
	case "quota_exists", "quota_hard":
		q := c.Quota(ns, r.Name)
		if q == nil {
			return false, fmt.Sprintf("No ResourceQuota named `%s` in namespace `%s` (`kubectl get quota -n %s`).", r.Name, ns, ns)
		}
		if r.Type == "quota_hard" {
			v, ok := q.Hard[r.Key]
			if !ok {
				return false, fmt.Sprintf("ResourceQuota `%s` doesn't limit `%s`.", r.Name, r.Key)
			}
			if !sim.SameQuantity(r.Key, v, r.Value) {
				return false, fmt.Sprintf("ResourceQuota `%s` sets %s=%s, expected %s.", r.Name, r.Key, v, r.Value)
			}
		}
		return true, ""
	case "limitrange_exists", "limitrange_default":
		lr := c.LimitRange(ns, r.Name)
		if lr == nil {
			return false, fmt.Sprintf("No LimitRange named `%s` in namespace `%s` (`kubectl get limitrange -n %s`).", r.Name, ns, ns)
		}
		if r.Type == "limitrange_default" {
			for _, item := range lr.Limits {
				if item.Type != "Container" {
					continue
				}
				m := map[string]map[string]string{"default": item.Default, "defaultRequest": item.DefaultRequest, "min": item.Min, "max": item.Max}[r.Key]
				if v, ok := m[r.Resource]; ok {
					if sim.SameQuantity(r.Resource, v, r.Value) {
						return true, ""
					}
					return false, fmt.Sprintf("LimitRange `%s` sets %s.%s=%s, expected %s.", r.Name, r.Key, r.Resource, v, r.Value)
				}
			}
			return false, fmt.Sprintf("LimitRange `%s` has no Container `%s` value for %s.", r.Name, r.Key, r.Resource)
		}
		return true, ""
	case "pod_qos":
		p, fb := needPod()
		if p == nil {
			return false, fb
		}
		if q := sim.QOSClass(p); q != r.Value {
			return false, fmt.Sprintf("Pod `%s` is %s, expected %s.", r.Name, q, r.Value)
		}
		return true, ""
	case "no_unhealthy_pods":
		for _, p := range c.PodsIn(ns) {
			switch st := sim.PodDisplayStatus(p); st {
			case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "Error", "Pending", "OOMKilled":
				return false, fmt.Sprintf("Pod `%s` is `%s`.", p.Metadata.Name, st)
			}
		}
		return true, ""
	}
	if ok, fb, handled := checkOps(r, c, ns); handled {
		return ok, fb
	}
	return false, "unknown requirement type"
}

func checkClaim(r Requirement, c *sim.Cluster, ns string) (bool, string) {
	pvc := c.PVC(ns, r.Name)
	if pvc == nil {
		return false, fmt.Sprintf("No PersistentVolumeClaim named `%s` in namespace `%s`. Check with `kubectl get pvc -n %s`.", r.Name, ns, ns)
	}
	switch r.Type {
	case "pvc_bound":
		if pvc.Status.Phase == "Bound" && !pvc.Terminating {
			return true, ""
		}
		return false, fmt.Sprintf("Claim `%s` is %s. `kubectl describe pvc %s` shows why in its Events.", r.Name, pvc.Status.Phase, r.Name)
	case "pvc_storage":
		if sim.StorageBytes(pvc.Spec.Request) == sim.StorageBytes(r.Value) {
			return true, ""
		}
		return false, fmt.Sprintf("Claim `%s` requests %s, expected %s.", r.Name, pvc.Spec.Request, r.Value)
	case "pvc_access_mode":
		for _, m := range pvc.Spec.AccessModes {
			if m == r.Value {
				return true, ""
			}
		}
		return false, fmt.Sprintf("Claim `%s` uses %s, expected %s.", r.Name, strings.Join(pvc.Spec.AccessModes, ", "), r.Value)
	case "pvc_storage_class":
		if cls := pvc.Spec.StorageClassName; cls != nil && *cls == r.Value {
			return true, ""
		}
		return false, fmt.Sprintf("Claim `%s` doesn't use the StorageClass `%s`.", r.Name, r.Value)
	}
	return true, ""
}

func specMountsClaim(s sim.PodSpec, r Requirement, what string) (bool, string) {
	vol := ""
	for _, v := range s.Volumes {
		if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName == r.Claim {
			vol = v.Name
		}
	}
	if vol == "" {
		return false, fmt.Sprintf("%s has no volume that references claim `%s` (spec.volumes[].persistentVolumeClaim.claimName).", what, r.Claim)
	}
	for _, ct := range s.Containers {
		for _, m := range ct.VolumeMounts {
			if m.Name != vol {
				continue
			}
			if r.MountPath == "" || strings.TrimSuffix(m.MountPath, "/") == strings.TrimSuffix(r.MountPath, "/") {
				return true, ""
			}
			return false, fmt.Sprintf("The claim is mounted at `%s`, expected `%s`.", m.MountPath, r.MountPath)
		}
	}
	return false, fmt.Sprintf("%s declares the volume `%s` but no container mounts it (containers[].volumeMounts).", what, vol)
}

func specHasPort(s sim.PodSpec, port int) bool {
	for _, ct := range s.Containers {
		for _, p := range ct.Ports {
			if p.ContainerPort == port {
				return true
			}
		}
	}
	return false
}

// imageMatches treats "nginx" as matching "nginx", "nginx:latest" and "docker.io/library/nginx".
// An expected tag must match exactly.
func imageMatches(actual, expected string) bool {
	ar, at := sim.ParseImage(actual)
	er, et := sim.ParseImage(expected)
	if ar != er {
		return false
	}
	if strings.Contains(expected, ":") {
		return at == et
	}
	return true
}
