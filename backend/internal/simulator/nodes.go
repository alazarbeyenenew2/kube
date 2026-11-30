package simulator

import (
	"fmt"
	"strings"
)

// cmdCordon implements kubectl cordon, uncordon and drain.
func (c *Cluster) cmdCordon(verb string, a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: USAGE: kubectl %s NODE", verb)
	}
	name := a.Pos[0]
	if t, n, ok := strings.Cut(name, "/"); ok && resourceAliases[t] == "nodes" {
		name = n
	}
	n := c.node(name)
	if n == nil {
		return "", notFound("nodes", name)
	}
	if n.Roles == "control-plane" && verb != "uncordon" {
		return "", errf("error: the control-plane node is kept out of scheduling already; cordon and drain worker nodes in the lab")
	}
	switch verb {
	case "cordon":
		if !n.Schedulable {
			return "node/" + name + " already cordoned", nil
		}
		n.Schedulable = false
		c.event("default", "Normal", "NodeNotSchedulable", "Node", name, "Node "+name+" status is now: NodeNotSchedulable")
		return "node/" + name + " cordoned", nil
	case "uncordon":
		if n.Schedulable || n.Roles == "control-plane" {
			return "node/" + name + " already uncordoned", nil
		}
		n.Schedulable = true
		c.event("default", "Normal", "NodeSchedulable", "Node", name, "Node "+name+" status is now: NodeSchedulable")
		// Pending Pods get another scheduling attempt.
		for _, p := range c.PodsIn("") {
			if p.Spec.NodeName == "" {
				p.Status.LastTick = -1
			}
		}
		return "node/" + name + " uncordoned", nil
	}
	// drain
	pods := []*Pod{}
	for _, p := range c.PodsIn("") {
		if p.Spec.NodeName == name {
			pods = append(pods, p)
		}
	}
	bare, local := []string{}, []string{}
	for _, p := range pods {
		if len(p.Metadata.OwnerReferences) == 0 {
			bare = append(bare, p.Metadata.Namespace+"/"+p.Metadata.Name)
		}
		for _, v := range p.Spec.Volumes {
			if v.EmptyDir != nil {
				local = append(local, p.Metadata.Namespace+"/"+p.Metadata.Name)
				break
			}
		}
	}
	out := []string{}
	if n.Schedulable {
		n.Schedulable = false
		out = append(out, "node/"+name+" cordoned")
	} else {
		out = append(out, "node/"+name+" already cordoned")
	}
	if len(bare) > 0 && !a.Bools["force"] {
		return strings.Join(out, "\n"), errf("error: unable to drain node %q due to error: cannot delete Pods that declare no controller (use --force to override): %s\nThere are pending nodes to be drained:\n %s", name, strings.Join(bare, ", "), name)
	}
	if len(local) > 0 && !a.Bools["delete-emptydir-data"] {
		return strings.Join(out, "\n"), errf("error: unable to drain node %q due to error: cannot delete Pods with local storage (use --delete-emptydir-data to override): %s", name, strings.Join(local, ", "))
	}
	for _, p := range pods {
		out = append(out, fmt.Sprintf("evicting pod %s/%s", p.Metadata.Namespace, p.Metadata.Name))
	}
	for _, p := range pods {
		delete(c.Pods, key(p.Metadata.Namespace, p.Metadata.Name))
		c.event(p.Metadata.Namespace, "Normal", "Killing", "Pod", p.Metadata.Name, "Stopping container "+p.Spec.Containers[0].Name+" (evicted: node "+name+" is being drained)")
		out = append(out, "pod/"+p.Metadata.Name+" evicted")
	}
	out = append(out, "node/"+name+" drained")
	return strings.Join(out, "\n"), nil
}

// cmdCreateTLSSecret implements kubectl create secret tls NAME --cert=FILE --key=FILE.
func (c *Cluster) cmdCreateTLSSecret(a *Args, ns string, dry bool) (string, error) {
	name := a.Pos[2]
	if err := validateName("Secret", name); err != nil {
		return "", err
	}
	certFile, keyFile := a.Get("cert"), a.Get("key")
	if certFile == "" || keyFile == "" {
		return "", errf("error: both --cert and --key are required, e.g. kubectl create secret tls %s --cert=tls.crt --key=tls.key", name)
	}
	cert, ok := c.Files[certFile]
	if !ok {
		return "", errf("error: open %s: no such file or directory", certFile)
	}
	keyPEM, ok := c.Files[keyFile]
	if !ok {
		return "", errf("error: open %s: no such file or directory", keyFile)
	}
	if !strings.Contains(cert, "BEGIN CERTIFICATE") {
		return "", errf("error: failed to load key pair tls: failed to find any PEM data in certificate input (%s)", certFile)
	}
	if !strings.Contains(keyPEM, "PRIVATE KEY") {
		return "", errf("error: failed to load key pair tls: failed to find any PEM data in key input (%s)", keyFile)
	}
	s := &Secret{Metadata: c.newMeta(ns, name), Type: "kubernetes.io/tls", Data: map[string]string{"tls.crt": cert, "tls.key": keyPEM}}
	if dry {
		return emit(a, c.SecretManifest(s), "secret/"+name, "created", true)
	}
	if err := c.requireNamespace(ns); err != nil {
		return "", err
	}
	if c.Secret(ns, name) != nil {
		return "", alreadyExists("secrets", name)
	}
	if err := c.admitCount(ns, "secrets", name); err != nil {
		return "", err
	}
	c.Secrets[key(ns, name)] = s
	return emit(a, c.SecretManifest(s), "secret/"+name, "created", false)
}
