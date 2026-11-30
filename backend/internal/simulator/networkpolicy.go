package simulator

import (
	"fmt"
	"net"
	"reflect"
	"strings"
)

// NetworkPolicies select Pods and, once a Pod is selected for a direction
// (Ingress or Egress), allow only the traffic some rule permits. Policies
// are additive allow-lists; there are no deny rules. The lab's CNI enforces
// them (on a real cluster that depends on the network plugin).

// externalClientIP is the learner's own machine, outside the cluster.
const externalClientIP = "198.51.100.7"

type NetworkPolicyPort struct {
	Protocol string `json:"protocol,omitempty" yaml:"protocol,omitempty"`
	Port     int    `json:"port,omitempty" yaml:"port,omitempty"`
}

type IPBlock struct {
	CIDR   string   `json:"cidr" yaml:"cidr"`
	Except []string `json:"except,omitempty" yaml:"except,omitempty"`
}

type NetworkPolicyPeer struct {
	PodSelector       *LabelSelector `json:"podSelector,omitempty" yaml:"podSelector,omitempty"`
	NamespaceSelector *LabelSelector `json:"namespaceSelector,omitempty" yaml:"namespaceSelector,omitempty"`
	IPBlock           *IPBlock       `json:"ipBlock,omitempty" yaml:"ipBlock,omitempty"`
}

type NetworkPolicyIngressRule struct {
	From  []NetworkPolicyPeer `json:"from,omitempty" yaml:"from,omitempty"`
	Ports []NetworkPolicyPort `json:"ports,omitempty" yaml:"ports,omitempty"`
}

type NetworkPolicyEgressRule struct {
	To    []NetworkPolicyPeer `json:"to,omitempty" yaml:"to,omitempty"`
	Ports []NetworkPolicyPort `json:"ports,omitempty" yaml:"ports,omitempty"`
}

type NetworkPolicySpec struct {
	PodSelector LabelSelector              `json:"podSelector" yaml:"podSelector"`
	PolicyTypes []string                   `json:"policyTypes,omitempty" yaml:"policyTypes,omitempty"`
	Ingress     []NetworkPolicyIngressRule `json:"ingress,omitempty" yaml:"ingress,omitempty"`
	Egress      []NetworkPolicyEgressRule  `json:"egress,omitempty" yaml:"egress,omitempty"`
}

type NetworkPolicy struct {
	Metadata ObjectMeta        `json:"metadata"`
	Spec     NetworkPolicySpec `json:"spec"`
}

func (c *Cluster) NetworkPolicy(ns, name string) *NetworkPolicy {
	return c.NetworkPolicies[key(ns, name)]
}

func (c *Cluster) NetworkPoliciesIn(ns string) []*NetworkPolicy {
	out := []*NetworkPolicy{}
	for _, k := range sortedKeys(c.NetworkPolicies) {
		if p := c.NetworkPolicies[k]; ns == "" || p.Metadata.Namespace == ns {
			out = append(out, p)
		}
	}
	return out
}

// policyTypes defaults like the API server: Ingress always, Egress if there are egress rules.
func (np *NetworkPolicy) types() (ingress, egress bool) {
	if len(np.Spec.PolicyTypes) == 0 {
		return true, len(np.Spec.Egress) > 0
	}
	for _, t := range np.Spec.PolicyTypes {
		switch t {
		case "Ingress":
			ingress = true
		case "Egress":
			egress = true
		}
	}
	return
}

// selects: an empty podSelector selects every Pod in the policy's namespace.
func selectorSelects(sel *LabelSelector, labels map[string]string) bool {
	if sel == nil {
		return true
	}
	for k, v := range sel.MatchLabels {
		if labels[k] != v {
			return false
		}
	}
	return true
}

func (c *Cluster) namespaceLabels(ns string) map[string]string {
	out := map[string]string{"kubernetes.io/metadata.name": ns}
	if n := c.Namespaces[ns]; n != nil {
		for k, v := range n.Metadata.Labels {
			out[k] = v
		}
	}
	return out
}

func cidrContains(cidr, ip string) bool {
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	return n.Contains(net.ParseIP(ip))
}

// peerMatches reports whether a peer selects a Pod (or, with p == nil, the
// external client).
func (c *Cluster) peerMatches(peer NetworkPolicyPeer, policyNS string, p *Pod) bool {
	if peer.IPBlock != nil {
		ip := externalClientIP
		if p != nil {
			ip = p.Status.PodIP
		}
		if !cidrContains(peer.IPBlock.CIDR, ip) {
			return false
		}
		for _, ex := range peer.IPBlock.Except {
			if cidrContains(ex, ip) {
				return false
			}
		}
		return true
	}
	if p == nil {
		return false
	}
	if peer.NamespaceSelector != nil {
		if !selectorSelects(peer.NamespaceSelector, c.namespaceLabels(p.Metadata.Namespace)) {
			return false
		}
	} else if p.Metadata.Namespace != policyNS {
		return false
	}
	return selectorSelects(peer.PodSelector, p.Metadata.Labels)
}

func portAllowed(ports []NetworkPolicyPort, port int) bool {
	if len(ports) == 0 {
		return true
	}
	for _, pp := range ports {
		if pp.Port == 0 || pp.Port == port {
			return true
		}
	}
	return false
}

// ingressAllowed: may traffic from src (nil = external client) reach dst:port?
func (c *Cluster) ingressAllowed(src, dst *Pod, port int) (bool, []string) {
	isolated := []string{}
	for _, np := range c.NetworkPoliciesIn(dst.Metadata.Namespace) {
		in, _ := np.types()
		if !in || !selectorSelects(&np.Spec.PodSelector, dst.Metadata.Labels) {
			continue
		}
		isolated = append(isolated, np.Metadata.Name)
		for _, r := range np.Spec.Ingress {
			if !portAllowed(r.Ports, port) {
				continue
			}
			if len(r.From) == 0 {
				return true, nil
			}
			for _, peer := range r.From {
				if c.peerMatches(peer, np.Metadata.Namespace, src) {
					return true, nil
				}
			}
		}
	}
	return len(isolated) == 0, isolated
}

// egressAllowed: may src send traffic to dst:port (dst nil = outside the cluster)?
func (c *Cluster) egressAllowed(src, dst *Pod, port int) (bool, []string) {
	isolated := []string{}
	for _, np := range c.NetworkPoliciesIn(src.Metadata.Namespace) {
		_, eg := np.types()
		if !eg || !selectorSelects(&np.Spec.PodSelector, src.Metadata.Labels) {
			continue
		}
		isolated = append(isolated, np.Metadata.Name)
		for _, r := range np.Spec.Egress {
			if !portAllowed(r.Ports, port) {
				continue
			}
			if len(r.To) == 0 {
				return true, nil
			}
			for _, peer := range r.To {
				if dst != nil && c.peerMatches(peer, np.Metadata.Namespace, dst) {
					return true, nil
				}
			}
		}
	}
	return len(isolated) == 0, isolated
}

// dnsAllowed: can a Pod reach the cluster DNS (kube-dns in kube-system, port 53)?
func (c *Cluster) dnsAllowed(src *Pod) bool {
	isolated := false
	for _, np := range c.NetworkPoliciesIn(src.Metadata.Namespace) {
		_, eg := np.types()
		if !eg || !selectorSelects(&np.Spec.PodSelector, src.Metadata.Labels) {
			continue
		}
		isolated = true
		for _, r := range np.Spec.Egress {
			if !portAllowed(r.Ports, 53) {
				continue
			}
			if len(r.To) == 0 {
				return true
			}
			for _, peer := range r.To {
				if peer.NamespaceSelector != nil && selectorSelects(peer.NamespaceSelector, c.namespaceLabels("kube-system")) && (peer.PodSelector == nil || len(peer.PodSelector.MatchLabels) == 0 || peer.PodSelector.MatchLabels["k8s-app"] == "kube-dns") {
					return true
				}
				if peer.IPBlock != nil && cidrContains(peer.IPBlock.CIDR, "10.96.0.10") {
					return true
				}
			}
		}
	}
	return !isolated
}

// networkDenied reports why NetworkPolicies drop a connection from one Pod
// to another, or "" when it is allowed.
func (c *Cluster) networkDenied(from, to *Pod, port int) string {
	if from == to {
		return ""
	}
	timeout := fmt.Sprintf("Failed to connect to %s port %d after 10002 ms: Timeout was reached (no reply: the packets were dropped)", to.Status.PodIP, port)
	if ok, _ := c.egressAllowed(from, to, port); !ok {
		return timeout
	}
	if ok, _ := c.ingressAllowed(from, to, port); !ok {
		return timeout
	}
	return ""
}

// externalDenied applies ingress policies to traffic from outside the cluster.
func (c *Cluster) externalDenied(to *Pod, port int) string {
	if ok, _ := c.ingressAllowed(nil, to, port); !ok {
		return fmt.Sprintf("Failed to connect to %s port %d after 10002 ms: Timeout was reached (no reply: the packets were dropped)", to.Status.PodIP, port)
	}
	return ""
}

// ---------------------------------------------------------------- apply

type netpolYAML struct {
	Metadata ObjectMeta        `yaml:"metadata"`
	Spec     NetworkPolicySpec `yaml:"spec"`
}

func validatePeers(name, path string, peers []NetworkPolicyPeer) error {
	for i, p := range peers {
		n := 0
		if p.PodSelector != nil || p.NamespaceSelector != nil {
			n++
		}
		if p.IPBlock != nil {
			n++
			if _, _, err := net.ParseCIDR(p.IPBlock.CIDR); err != nil {
				return errf("The NetworkPolicy %q is invalid: %s[%d].ipBlock.cidr: Invalid value: %q: must be a valid CIDR (e.g. 10.0.0.0/8)", name, path, i, p.IPBlock.CIDR)
			}
		}
		if n != 1 {
			return errf("The NetworkPolicy %q is invalid: %s[%d]: Invalid value: must specify a podSelector and/or namespaceSelector, or an ipBlock (not both)", name, path, i)
		}
	}
	return nil
}

func (c *Cluster) applyNetworkPolicy(o ParsedObject, ns, ref string, exists bool) (string, error) {
	var y netpolYAML
	if err := o.node.Decode(&y); err != nil {
		return "", errf("error: %v", err)
	}
	for _, t := range y.Spec.PolicyTypes {
		if t != "Ingress" && t != "Egress" {
			return "", errf("The NetworkPolicy %q is invalid: spec.policyTypes: Unsupported value: %q: supported values: \"Ingress\", \"Egress\"", o.Name, t)
		}
	}
	for i, r := range y.Spec.Ingress {
		if err := validatePeers(o.Name, fmt.Sprintf("spec.ingress[%d].from", i), r.From); err != nil {
			return "", err
		}
		for j, p := range r.Ports {
			if p.Protocol != "" && p.Protocol != "TCP" && p.Protocol != "UDP" && p.Protocol != "SCTP" {
				return "", errf("The NetworkPolicy %q is invalid: spec.ingress[%d].ports[%d].protocol: Unsupported value: %q", o.Name, i, j, p.Protocol)
			}
		}
	}
	for i, r := range y.Spec.Egress {
		if err := validatePeers(o.Name, fmt.Sprintf("spec.egress[%d].to", i), r.To); err != nil {
			return "", err
		}
	}
	if exists {
		np := c.NetworkPolicy(ns, o.Name)
		if reflect.DeepEqual(jsonNorm(np.Spec), jsonNorm(y.Spec)) && reflect.DeepEqual(np.Metadata.Labels, y.Metadata.Labels) {
			return ref + " unchanged", nil
		}
		np.Spec, np.Metadata.Labels = y.Spec, y.Metadata.Labels
		return ref + " configured", nil
	}
	np := &NetworkPolicy{Metadata: c.newMeta(ns, o.Name), Spec: y.Spec}
	np.Metadata.Labels = y.Metadata.Labels
	c.NetworkPolicies[key(ns, o.Name)] = np
	return ref + " created", nil
}

// ---------------------------------------------------------------- render

func (c *Cluster) NetworkPolicyManifest(np *NetworkPolicy) map[string]any {
	spec := toPlain(np.Spec).(map[string]any)
	if _, ok := spec["podSelector"]; !ok {
		spec["podSelector"] = map[string]any{}
	}
	return map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": metaManifest(np.Metadata, true), "spec": spec}
}

func (c *Cluster) netpolRows(nsFilter string) (headers []string, rows []row) {
	headers = []string{"NAME", "POD-SELECTOR", "AGE"}
	for _, np := range c.NetworkPoliciesIn(nsFilter) {
		sel := labelString(np.Spec.PodSelector.MatchLabels)
		if sel == "" || sel == "<none>" {
			sel = "<none>"
		}
		rows = append(rows, row{np.Metadata.Namespace, np.Metadata.Name, []string{np.Metadata.Name, sel, c.age(np.Metadata.CreationTimestamp)}, nil, np.Metadata.Labels, c.NetworkPolicyManifest(np)})
	}
	return
}

func describePeers(w *descWriter, label string, peers []NetworkPolicyPeer) {
	if len(peers) == 0 {
		w.line(2, label+": <any> (traffic not restricted by source)")
		return
	}
	for i, p := range peers {
		if i > 0 {
			w.line(2, "----------")
		}
		switch {
		case p.IPBlock != nil:
			w.line(2, label+":")
			w.line(3, "IPBlock:")
			w.line(4, "CIDR: "+p.IPBlock.CIDR)
			w.line(4, "Except: "+strings.Join(p.IPBlock.Except, ", "))
		default:
			w.line(2, label+":")
			if p.NamespaceSelector != nil {
				w.line(3, "NamespaceSelector: "+orDefault(labelString(p.NamespaceSelector.MatchLabels), "<none> (all namespaces)"))
			}
			if p.PodSelector != nil {
				w.line(3, "PodSelector: "+orDefault(labelString(p.PodSelector.MatchLabels), "<none> (all pods)"))
			}
		}
	}
}

func describePorts(w *descWriter, label string, ports []NetworkPolicyPort) {
	if len(ports) == 0 {
		w.line(2, label+": <any> (traffic allowed to all ports)")
		return
	}
	for _, p := range ports {
		w.line(2, fmt.Sprintf("%s: %d/%s", label, p.Port, orDefault(p.Protocol, "TCP")))
	}
}

func (c *Cluster) describeNetworkPolicy(ns, name string) (string, error) {
	np := c.NetworkPolicy(ns, name)
	if np == nil {
		return "", notFound("networkpolicies", name)
	}
	w := &descWriter{}
	w.kv(0, "Name", np.Metadata.Name)
	w.kv(0, "Namespace", np.Metadata.Namespace)
	w.kv(0, "Created on", np.Metadata.CreationTimestamp.UTC().Format("2006-01-02 15:04:05 -0700 MST"))
	w.labels(0, "Labels", np.Metadata.Labels)
	w.kv(0, "Annotations", "<none>")
	w.line(0, "Spec:")
	sel := labelString(np.Spec.PodSelector.MatchLabels)
	if sel == "" || sel == "<none>" {
		sel = "<none> (Allowing the specific traffic to all pods in this namespace)"
	}
	w.line(1, "PodSelector:     "+sel)
	in, eg := np.types()
	if in {
		w.line(1, "Allowing ingress traffic:")
		if len(np.Spec.Ingress) == 0 {
			w.line(2, "<none> (Selected pods are isolated for ingress connectivity)")
		}
		for i, r := range np.Spec.Ingress {
			if i > 0 {
				w.line(2, "----------")
			}
			describePorts(w, "To Port", r.Ports)
			describePeers(w, "From", r.From)
		}
	} else {
		w.line(1, "Not affecting ingress traffic")
	}
	if eg {
		w.line(1, "Allowing egress traffic:")
		if len(np.Spec.Egress) == 0 {
			w.line(2, "<none> (Selected pods are isolated for egress connectivity)")
		}
		for i, r := range np.Spec.Egress {
			if i > 0 {
				w.line(2, "----------")
			}
			describePorts(w, "To Port", r.Ports)
			describePeers(w, "To", r.To)
		}
	} else {
		w.line(1, "Not affecting egress traffic")
	}
	types := []string{}
	if in {
		types = append(types, "Ingress")
	}
	if eg {
		types = append(types, "Egress")
	}
	w.line(1, "Policy Types: "+strings.Join(types, ", "))
	return w.b.String(), nil
}
