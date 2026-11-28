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
	case "no_unhealthy_pods":
		for _, p := range c.PodsIn(ns) {
			switch st := sim.PodDisplayStatus(p); st {
			case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "Error", "Pending":
				return false, fmt.Sprintf("Pod `%s` is `%s`.", p.Metadata.Name, st)
			}
		}
		return true, ""
	}
	return false, "unknown requirement type"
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
