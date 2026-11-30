package simulator

import (
	"fmt"
	"sort"
	"strings"
)

// containerUsage is what metrics-server would report for a running container:
// the image's steady-state usage, with CPU capped (throttled) at its limit.
// extra is CPU spent serving load-generator traffic.
func containerUsage(ctr *Container, cs ContainerStatus, extra int) (cpu, memMi int, ok bool) {
	if cs.State != "running" {
		return 0, 0, false
	}
	info, err := LookupImage(ctr.Image)
	if err != nil {
		return 0, 0, false
	}
	cpu, memMi = info.CPUMilli+extra, info.MemoryMi+extra/20
	if l, has := ctr.Resources.Limits["cpu"]; has && parseCPU(l) < cpu {
		cpu = parseCPU(l)
	}
	return cpu, memMi, true
}

// PodUsage sums the usage of a Pod's running containers; shares comes from
// loadShares (nil computes it).
func (cl *Cluster) PodUsage(p *Pod, shares map[string]int) (cpu, memMi int, ok bool) {
	if shares == nil {
		shares = cl.loadShares()
	}
	extra := shares[key(p.Metadata.Namespace, p.Metadata.Name)]
	for i := range p.Spec.Containers {
		if i >= len(p.Status.ContainerStatuses) {
			break
		}
		e := 0
		if i == 0 {
			e = extra
		}
		c, m, running := containerUsage(&p.Spec.Containers[i], p.Status.ContainerStatuses[i], e)
		if running {
			cpu, memMi, ok = cpu+c, memMi+m, true
		}
	}
	return
}

func (c *Cluster) nodeMetrics(n *Node) (cpu, memMi int) {
	cpu, memMi = 45, 430 // kubelet, container runtime, kube-proxy, CNI
	if n.Roles == "control-plane" {
		cpu, memMi = 180, 1120 // plus the control plane components
	}
	shares := c.loadShares()
	for _, p := range c.Pods {
		if p.Spec.NodeName == n.Name {
			pc, pm, _ := c.PodUsage(p, shares)
			cpu, memMi = cpu+pc, memMi+pm
		}
	}
	return
}

func (c *Cluster) cmdTop(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: usage: kubectl top pod|node [NAME] [-n NS] [-A] [--containers] [--sort-by=cpu|memory]")
	}
	sortBy := a.Get("sort-by")
	if sortBy != "" && sortBy != "cpu" && sortBy != "memory" {
		return "", errf("error: --sort-by accepts cpu or memory")
	}
	switch resourceAliases[strings.ToLower(a.Pos[0])] {
	case "nodes":
		type nrow struct {
			cells    []string
			cpu, mem int
		}
		rows := []nrow{}
		for _, n := range c.Nodes {
			if len(a.Pos) > 1 && a.Pos[1] != n.Name {
				continue
			}
			cpu, mem := c.nodeMetrics(n)
			rows = append(rows, nrow{[]string{n.Name, fmt.Sprintf("%dm", cpu), fmt.Sprintf("%d%%", cpu*100/n.CPUMilli), fmt.Sprintf("%dMi", mem), fmt.Sprintf("%d%%", mem*100/n.MemoryMi)}, cpu, mem})
		}
		if len(rows) == 0 {
			return "", notFound("nodes", a.Pos[1])
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if sortBy == "cpu" {
				return rows[i].cpu > rows[j].cpu
			}
			if sortBy == "memory" {
				return rows[i].mem > rows[j].mem
			}
			return false
		})
		out := [][]string{}
		for _, r := range rows {
			out = append(out, r.cells)
		}
		return table([]string{"NAME", "CPU(cores)", "CPU(%)", "MEMORY(bytes)", "MEMORY(%)"}, out, a.Bools["no-headers"]), nil
	case "pods":
		ns, _ := c.nsFromArgs(a)
		all := a.Bools["all-namespaces"]
		if !all {
			if err := c.requireNamespace(ns); err != nil {
				return "", err
			}
		}
		var sel []selectorReq
		if s := a.Get("selector"); s != "" {
			var err error
			if sel, err = parseSelector(s); err != nil {
				return "", errf("error: %v", err)
			}
		}
		type prow struct {
			cells    []string
			cpu, mem int
		}
		rows := []prow{}
		filter := ns
		if all {
			filter = ""
		}
		shares := c.loadShares()
		for _, p := range c.PodsIn(filter) {
			if len(a.Pos) > 1 && a.Pos[1] != p.Metadata.Name {
				continue
			}
			if sel != nil && !selectorMatches(sel, p.Metadata.Labels) {
				continue
			}
			cpu, mem, ok := c.PodUsage(p, shares)
			if !ok {
				if len(a.Pos) > 1 {
					return "", errf("error: metrics not available yet for pod %s/%s (it has no running containers: %s)", p.Metadata.Namespace, p.Metadata.Name, PodDisplayStatus(p))
				}
				continue
			}
			prefix := []string{}
			if all {
				prefix = []string{p.Metadata.Namespace}
			}
			if a.Bools["containers"] {
				for i := range p.Spec.Containers {
					e := 0
					if i == 0 {
						e = shares[key(p.Metadata.Namespace, p.Metadata.Name)]
					}
					cc, cm, running := containerUsage(&p.Spec.Containers[i], p.Status.ContainerStatuses[i], e)
					if running {
						rows = append(rows, prow{append(append([]string{}, prefix...), p.Metadata.Name, p.Spec.Containers[i].Name, fmt.Sprintf("%dm", cc), fmt.Sprintf("%dMi", cm)), cc, cm})
					}
				}
				continue
			}
			rows = append(rows, prow{append(prefix, p.Metadata.Name, fmt.Sprintf("%dm", cpu), fmt.Sprintf("%dMi", mem)), cpu, mem})
		}
		if len(a.Pos) > 1 && len(rows) == 0 {
			return "", notFound("pods", a.Pos[1])
		}
		if len(rows) == 0 {
			return "No resources found in " + ns + " namespace.", nil
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if sortBy == "cpu" {
				return rows[i].cpu > rows[j].cpu
			}
			if sortBy == "memory" {
				return rows[i].mem > rows[j].mem
			}
			return false
		})
		hdr := []string{"NAME", "CPU(cores)", "MEMORY(bytes)"}
		if a.Bools["containers"] {
			hdr = []string{"POD", "NAME", "CPU(cores)", "MEMORY(bytes)"}
		}
		if all {
			hdr = append([]string{"NAMESPACE"}, hdr...)
		}
		out := [][]string{}
		for _, r := range rows {
			out = append(out, r.cells)
		}
		return table(hdr, out, a.Bools["no-headers"]), nil
	}
	return "", errf("error: kubectl top supports pod and node")
}
