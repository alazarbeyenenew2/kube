package challenge

import (
	"fmt"
	"strings"

	sim "kubelab/internal/simulator"
)

// Validators for health checks, autoscaling, Ingress, security, Helm and
// operations. Like every validator they inspect cluster state; http_get and
// connectivity simulate a request through Services, Ingress and
// NetworkPolicies exactly as curl in the terminal would.

func (r Requirement) describeOps(ns string) string {
	from := "from outside the cluster"
	if r.From != "" {
		from = fmt.Sprintf("from `%s`", r.From)
	}
	switch r.Type {
	case "deployment_probe":
		if r.Path != "" {
			return fmt.Sprintf("Deployment `%s` has a %s probe on `%s`", r.Name, r.Key, r.Path)
		}
		return fmt.Sprintf("Deployment `%s` has a %s probe", r.Name, r.Key)
	case "hpa_exists":
		return fmt.Sprintf("A HorizontalPodAutoscaler named `%s` exists%s", r.Name, ns)
	case "hpa_config":
		parts := []string{fmt.Sprintf("targets Deployment `%s`", r.Deployment)}
		if r.Min > 0 {
			parts = append(parts, fmt.Sprintf("min %d", r.Min))
		}
		if r.Expected != nil {
			parts = append(parts, fmt.Sprintf("max %d", *r.Expected))
		}
		if r.Value != "" {
			parts = append(parts, fmt.Sprintf("%s%% CPU", r.Value))
		}
		return fmt.Sprintf("Autoscaler `%s` %s", r.Name, strings.Join(parts, ", "))
	case "hpa_scaled":
		return fmt.Sprintf("Autoscaler `%s` has scaled out to at least %d replicas", r.Name, r.Min)
	case "ingress_exists":
		return fmt.Sprintf("An Ingress named `%s` exists%s", r.Name, ns)
	case "ingress_routes":
		return fmt.Sprintf("Requests for `%s%s` are routed to Service `%s`", r.Host, r.Path, r.Service)
	case "ingress_tls":
		return fmt.Sprintf("Ingress `%s` terminates TLS for `%s` with Secret `%s`", r.Name, r.Host, r.Secret)
	case "http_get":
		if r.Value != "" {
			return fmt.Sprintf("`GET %s` %s answers with `%s`", r.URL, from, r.Value)
		}
		return fmt.Sprintf("`GET %s` %s succeeds", r.URL, from)
	case "connectivity":
		return fmt.Sprintf("Traffic %s to `%s` is %s", from, r.URL, r.Value)
	case "secret_type":
		return fmt.Sprintf("Secret `%s` has the type `%s`", r.Name, r.Value)
	case "serviceaccount_exists":
		return fmt.Sprintf("A ServiceAccount named `%s` exists%s", r.Name, ns)
	case "role_exists":
		return fmt.Sprintf("A Role named `%s` exists%s", r.Name, ns)
	case "rolebinding_exists":
		return fmt.Sprintf("A RoleBinding named `%s` exists%s", r.Name, ns)
	case "can_i":
		verb := "may"
		if r.Value == "no" {
			verb = "may not"
		}
		where := ""
		if r.Namespace != "" {
			where = " in `" + r.Namespace + "`"
		}
		return fmt.Sprintf("`%s` %s %s %s%s", shortUser(r.User), verb, r.Verb, r.APIResource, where)
	case "deployment_service_account":
		return fmt.Sprintf("Deployment `%s` runs as ServiceAccount `%s`", r.Name, r.Value)
	case "deployment_restricted":
		return fmt.Sprintf("Deployment `%s` meets the restricted Pod Security Standard", r.Name)
	case "namespace_label":
		return fmt.Sprintf("Namespace `%s` has the label `%s=%s`", r.Name, r.Key, r.Value)
	case "networkpolicy_exists":
		return fmt.Sprintf("A NetworkPolicy named `%s` exists%s", r.Name, ns)
	case "helm_release":
		return fmt.Sprintf("Helm release `%s` is deployed%s", r.Name, ns)
	case "helm_release_value":
		return fmt.Sprintf("Release `%s` uses %s=%s", r.Name, r.Key, r.Value)
	case "helm_release_revision_min":
		return fmt.Sprintf("Release `%s` is at revision %d or later", r.Name, r.Min)
	case "node_schedulable":
		return fmt.Sprintf("Node `%s` accepts new Pods", r.Name)
	case "pod_restarts_min":
		return fmt.Sprintf("A container of Pod `%s` has been restarted at least %d time(s)", r.Name, r.Min)
	case "helm_repo":
		return fmt.Sprintf("The Helm repository `%s` is added", r.Name)
	case "helm_release_absent":
		return fmt.Sprintf("Helm release `%s` is uninstalled%s", r.Name, ns)
	}
	return ""
}

func shortUser(u string) string {
	if strings.HasPrefix(u, "system:serviceaccount:") {
		parts := strings.Split(u, ":")
		if len(parts) == 4 {
			return "ServiceAccount " + parts[2] + "/" + parts[3]
		}
	}
	return u
}

func lookupValue(m map[string]any, path string) (any, bool) {
	var cur any = m
	for _, p := range strings.Split(path, ".") {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = mm[p]; !ok {
			return nil, false
		}
	}
	return cur, true
}

func checkOps(r Requirement, c *sim.Cluster, ns string) (bool, string, bool) {
	exp := 0
	if r.Expected != nil {
		exp = *r.Expected
	}
	switch r.Type {
	case "deployment_probe":
		d := c.Deployment(ns, r.Name)
		if d == nil {
			return false, fmt.Sprintf("No Deployment named `%s` in namespace `%s`.", r.Name, ns), true
		}
		for _, ct := range d.Spec.Template.Spec.Containers {
			p := map[string]*sim.Probe{"liveness": ct.LivenessProbe, "readiness": ct.ReadinessProbe, "startup": ct.StartupProbe}[r.Key]
			if p == nil {
				continue
			}
			if r.Path != "" {
				if p.HTTPGet == nil || p.HTTPGet.Path != r.Path {
					return false, fmt.Sprintf("The %s probe of `%s` should be an httpGet on path `%s`.", r.Key, r.Name, r.Path), true
				}
			}
			return true, "", true
		}
		return false, fmt.Sprintf("No container of `%s` has a %sProbe (spec.template.spec.containers[].%sProbe).", r.Name, r.Key, r.Key), true
	case "hpa_exists", "hpa_config", "hpa_scaled":
		h := c.HPA(ns, r.Name)
		if h == nil {
			return false, fmt.Sprintf("No HorizontalPodAutoscaler named `%s` in namespace `%s` (`kubectl get hpa -n %s`).", r.Name, ns, ns), true
		}
		switch r.Type {
		case "hpa_config":
			if h.Spec.ScaleTargetRef.Name != r.Deployment || h.Spec.ScaleTargetRef.Kind != "Deployment" {
				return false, fmt.Sprintf("Autoscaler `%s` targets %s/%s, expected Deployment/%s.", r.Name, h.Spec.ScaleTargetRef.Kind, h.Spec.ScaleTargetRef.Name, r.Deployment), true
			}
			min := 1
			if h.Spec.MinReplicas != nil {
				min = *h.Spec.MinReplicas
			}
			if r.Min > 0 && min != r.Min {
				return false, fmt.Sprintf("minReplicas is %d, expected %d.", min, r.Min), true
			}
			if r.Expected != nil && h.Spec.MaxReplicas != exp {
				return false, fmt.Sprintf("maxReplicas is %d, expected %d.", h.Spec.MaxReplicas, exp), true
			}
			if r.Value != "" {
				found := false
				for _, m := range h.Spec.Metrics {
					if m.Resource != nil && m.Resource.Name == "cpu" && m.Resource.Target.AverageUtilization != nil && fmt.Sprint(*m.Resource.Target.AverageUtilization) == r.Value {
						found = true
					}
				}
				if !found {
					return false, fmt.Sprintf("Autoscaler `%s` has no CPU utilization target of %s%%.", r.Name, r.Value), true
				}
			}
		case "hpa_scaled":
			if h.Status.CurrentReplicas < r.Min {
				why := ""
				for _, cd := range h.Status.Conditions {
					if cd.Status == "False" {
						why = " " + cd.Reason + ": " + cd.Message
					}
				}
				return false, fmt.Sprintf("The target runs %d replicas; it hasn't scaled out to %d.%s", h.Status.CurrentReplicas, r.Min, why), true
			}
		}
		return true, "", true
	case "ingress_exists", "ingress_tls":
		ing := c.Ingress(ns, r.Name)
		if ing == nil {
			return false, fmt.Sprintf("No Ingress named `%s` in namespace `%s`.", r.Name, ns), true
		}
		if r.Type == "ingress_tls" {
			for _, t := range ing.Spec.TLS {
				for _, h := range t.Hosts {
					if h == r.Host && t.SecretName == r.Secret {
						if s := c.Secret(ns, r.Secret); s == nil || s.Type != "kubernetes.io/tls" {
							return false, fmt.Sprintf("Secret `%s` must exist in `%s` with type kubernetes.io/tls.", r.Secret, ns), true
						}
						return true, "", true
					}
				}
			}
			return false, fmt.Sprintf("Ingress `%s` has no spec.tls entry for host `%s` with secretName `%s`.", r.Name, r.Host, r.Secret), true
		}
		return true, "", true
	case "ingress_routes":
		got := c.IngressBackend(r.Host, r.Path)
		want := ns + "/" + r.Service
		if got == want {
			return true, "", true
		}
		if got == "" {
			return false, fmt.Sprintf("No Ingress rule served by a running controller matches `%s%s`. Check the host, the path and pathType, the ingressClassName, and that the controller runs.", r.Host, r.Path), true
		}
		return false, fmt.Sprintf("`%s%s` goes to Service `%s`, expected `%s`.", r.Host, r.Path, got, want), true
	case "http_get":
		code, body := c.HTTPGet(ns, r.From, r.URL, r.Host)
		if code == 0 {
			return false, "The request failed: " + firstLine(body), true
		}
		if r.Expected != nil && code != exp {
			return false, fmt.Sprintf("Got HTTP %d, expected %d.", code, exp), true
		}
		if r.Expected == nil && code >= 400 {
			return false, fmt.Sprintf("Got HTTP %d: %s", code, firstLine(body)), true
		}
		if r.Value != "" && !strings.Contains(body, r.Value) {
			return false, fmt.Sprintf("The response doesn't contain `%s`: %s", r.Value, firstLine(body)), true
		}
		return true, "", true
	case "connectivity":
		code, body := c.HTTPGet(ns, r.From, r.URL, r.Host)
		// A non-HTTP server (Redis, PostgreSQL) still accepted the connection.
		blocked := code == 0 && !strings.Contains(body, "Empty reply from server")
		if strings.HasPrefix(body, "client pod") {
			return false, body, true
		}
		if r.Value == "allowed" && blocked {
			return false, "The request failed: " + firstLine(body), true
		}
		if r.Value == "blocked" && !blocked {
			return false, fmt.Sprintf("The request got through (HTTP %d); it should be blocked.", code), true
		}
		return true, "", true
	case "secret_type":
		s := c.Secret(ns, r.Name)
		if s == nil {
			return false, fmt.Sprintf("No Secret named `%s` in namespace `%s`.", r.Name, ns), true
		}
		if s.Type != r.Value {
			return false, fmt.Sprintf("Secret `%s` has type `%s`, expected `%s`.", r.Name, s.Type, r.Value), true
		}
		return true, "", true
	case "serviceaccount_exists":
		if c.ServiceAccount(ns, r.Name) == nil {
			return false, fmt.Sprintf("No ServiceAccount named `%s` in namespace `%s`.", r.Name, ns), true
		}
		return true, "", true
	case "role_exists":
		if c.Role(ns, r.Name) == nil {
			return false, fmt.Sprintf("No Role named `%s` in namespace `%s`.", r.Name, ns), true
		}
		return true, "", true
	case "rolebinding_exists":
		if c.RoleBinding(ns, r.Name) == nil {
			return false, fmt.Sprintf("No RoleBinding named `%s` in namespace `%s`.", r.Name, ns), true
		}
		return true, "", true
	case "can_i":
		got := c.CanI(r.User, r.Verb, r.APIResource, r.Namespace)
		if got == (r.Value == "yes") {
			return true, "", true
		}
		if got {
			return false, fmt.Sprintf("`%s` is allowed to %s %s, but shouldn't be. Grant only what it needs.", shortUser(r.User), r.Verb, r.APIResource), true
		}
		return false, fmt.Sprintf("`%s` can't %s %s yet. Try `kubectl auth can-i %s %s -n %s --as=%s`.", shortUser(r.User), r.Verb, r.APIResource, r.Verb, r.APIResource, ns, r.User), true
	case "deployment_service_account", "deployment_restricted":
		d := c.Deployment(ns, r.Name)
		if d == nil {
			return false, fmt.Sprintf("No Deployment named `%s` in namespace `%s`.", r.Name, ns), true
		}
		if r.Type == "deployment_service_account" {
			if sa := d.Spec.Template.Spec.ServiceAccountName; sa != r.Value {
				return false, fmt.Sprintf("Deployment `%s` uses ServiceAccount `%s`, expected `%s` (spec.template.spec.serviceAccountName).", r.Name, orDefault(sa, "default"), r.Value), true
			}
			return true, "", true
		}
		if v := sim.RestrictedViolations(d.Spec.Template.Spec); len(v) > 0 {
			return false, "Not yet: " + v[0], true
		}
		return true, "", true
	case "namespace_label":
		if !c.NamespaceExists(r.Name) {
			return false, fmt.Sprintf("Namespace `%s` doesn't exist.", r.Name), true
		}
		if v := c.NamespaceLabels(r.Name)[r.Key]; v != r.Value {
			return false, fmt.Sprintf("Namespace `%s` has %s=%q, expected %q.", r.Name, r.Key, v, r.Value), true
		}
		return true, "", true
	case "networkpolicy_exists":
		if c.NetworkPolicy(ns, r.Name) == nil {
			return false, fmt.Sprintf("No NetworkPolicy named `%s` in namespace `%s`.", r.Name, ns), true
		}
		return true, "", true
	case "helm_release", "helm_release_value", "helm_release_revision_min":
		rel := c.HelmRelease(ns, r.Name)
		if rel == nil {
			return false, fmt.Sprintf("No Helm release named `%s` in namespace `%s` (`helm list -n %s`).", r.Name, ns, ns), true
		}
		rev := rel.CurrentRevision()
		if rev == nil || rev.Status != "deployed" {
			st := "unknown"
			if rev != nil {
				st = rev.Status
			}
			return false, fmt.Sprintf("Release `%s` is %s, not deployed (`helm history %s`).", r.Name, st, r.Name), true
		}
		switch r.Type {
		case "helm_release_value":
			v, ok := lookupValue(c.ReleaseValues(ns, r.Name), r.Key)
			if !ok || fmt.Sprint(v) != r.Value {
				return false, fmt.Sprintf("Release `%s` has %s=%v, expected %s (`helm get values %s --all`).", r.Name, r.Key, v, r.Value, r.Name), true
			}
		case "helm_release_revision_min":
			if rev.Revision < r.Min {
				return false, fmt.Sprintf("Release `%s` is at revision %d.", r.Name, rev.Revision), true
			}
		}
		return true, "", true
	case "pod_restarts_min":
		p := c.Pod(ns, r.Name)
		if p == nil {
			return false, fmt.Sprintf("No Pod named `%s` in namespace `%s`.", r.Name, ns), true
		}
		n := 0
		for _, cs := range p.Status.ContainerStatuses {
			n += cs.RestartCount
		}
		if n < r.Min {
			return false, fmt.Sprintf("Pod `%s` has %d restart(s) so far.", r.Name, n), true
		}
		return true, "", true
	case "helm_repo":
		if _, ok := c.HelmRepos[r.Name]; !ok {
			return false, fmt.Sprintf("No Helm repository named `%s` (`helm repo list`).", r.Name), true
		}
		return true, "", true
	case "helm_release_absent":
		if rel := c.HelmRelease(ns, r.Name); rel != nil && rel.CurrentRevision() != nil && rel.CurrentRevision().Status != "uninstalled" {
			return false, fmt.Sprintf("Release `%s` still exists (`helm list -n %s`).", r.Name, ns), true
		}
		return true, "", true
	case "node_schedulable":
		n := c.NodeByName(r.Name)
		if n == nil {
			return false, fmt.Sprintf("No node named `%s`.", r.Name), true
		}
		if !n.Schedulable {
			return false, fmt.Sprintf("Node `%s` is cordoned (SchedulingDisabled).", r.Name), true
		}
		return true, "", true
	}
	return false, "", false
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
