package simulator

import "strings"

// Read-only helpers for challenge validators.

// HTTPGet performs a GET as curl would, from a Pod (fromNS/fromPod, which may
// be "deployment/NAME") or, with fromPod == "", from outside the cluster.
// It returns the status code (0 when the connection failed) and the body or
// error text.
func (c *Cluster) HTTPGet(fromNS, fromPod, url, host string) (int, string) {
	var from *Pod
	if fromPod != "" {
		from = c.resolvePodRef(fromNS, fromPod)
		if from == nil {
			return 0, "client pod " + fromPod + " not found in namespace " + fromNS
		}
		if !from.Status.Ready && from.Status.Phase != "Running" {
			return 0, "client pod " + from.Metadata.Name + " is not running"
		}
	}
	o := curlOpts{prog: "curl", url: url, headers: map[string]string{}, method: "GET", include: true}
	if host != "" {
		o.headers["host"] = host
	}
	out, err := c.httpCall(from, o)
	if err != nil {
		return 0, err.Error()
	}
	first, rest, _ := strings.Cut(out, "\n")
	code := 0
	if f := strings.Fields(first); len(f) >= 2 {
		for _, ch := range f[1] {
			code = code*10 + int(ch-'0')
		}
	}
	return code, rest
}

// resolvePodRef finds a Pod by name or by "deployment/NAME" (its first ready Pod).
func (c *Cluster) resolvePodRef(ns, ref string) *Pod {
	if t, n, ok := strings.Cut(ref, "/"); ok {
		switch resourceAliases[t] {
		case "deployments":
			d := c.Deployment(ns, n)
			if d == nil {
				return nil
			}
			var any *Pod
			for _, p := range c.podsForDeployment(d) {
				if p.Status.Ready {
					return p
				}
				any = p
			}
			return any
		case "pods":
			return c.Pod(ns, n)
		}
		return nil
	}
	return c.Pod(ns, ref)
}

// IngressBackend reports which Service (namespace/name) a request for host
// and path is routed to, or "" when no served Ingress rule matches.
func (c *Cluster) IngressBackend(host, path string) string {
	m := c.matchIngress(host, path)
	if m == nil || m.backend.Service == nil {
		return ""
	}
	return m.ing.Metadata.Namespace + "/" + m.backend.Service.Name
}

// IngressServed reports whether a running controller serves the Ingress.
func (c *Cluster) IngressServed(ing *Ingress) bool { return c.ingressServed(ing) }

// CanI evaluates an RBAC request for a user ("system:serviceaccount:ns:name").
func (c *Cluster) CanI(user, verb, resource, ns string) bool {
	res := resource
	base, sub, hasSub := strings.Cut(resource, "/")
	if canon, ok := resourceAliases[strings.ToLower(base)]; ok {
		res = canon
		if hasSub {
			res += "/" + sub
		}
	}
	if clusterScoped[res] {
		ns = ""
	}
	ok, _ := c.authorize(userFor(user, nil), verb, res, ns, "")
	return ok
}

// RestrictedViolations lists what keeps a Pod template from meeting the
// restricted Pod Security Standard.
func RestrictedViolations(spec PodSpec) []string {
	return podSecurityViolations(&Pod{Spec: spec}, "restricted")
}

// NamespaceLabels returns a namespace's labels (including the automatic name label).
func (c *Cluster) NamespaceLabels(ns string) map[string]string { return c.namespaceLabels(ns) }

// ReleaseValues returns a release's current computed values (chart defaults
// merged with user values), or nil.
func (c *Cluster) ReleaseValues(ns, name string) map[string]any {
	rel := c.HelmRelease(ns, name)
	if rel == nil {
		return nil
	}
	rev := rel.current()
	for i := range helmCharts {
		hc := &helmCharts[i]
		if hc.Name == rev.Chart && hc.Version == rev.ChartVersion {
			defaults, _ := parseYAMLValues(hc.Values, "values.yaml")
			return deepMerge(defaults, rev.Values)
		}
	}
	return rev.Values
}

// CurrentRevision returns a release's deployed revision (nil if none).
func (r *HelmRelease) CurrentRevision() *HelmRevision { return r.current() }

// NodeByName returns a node.
func (c *Cluster) NodeByName(name string) *Node { return c.node(name) }
