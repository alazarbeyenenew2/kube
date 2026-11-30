package simulator

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// The kubelet's probes, simulated deterministically. One tick of logical
// time stands for tickSeconds of wall-clock time, so probe settings in
// seconds (initialDelaySeconds, periodSeconds, failureThreshold) translate
// into a predictable number of commands before a container is restarted or
// becomes Ready.
const tickSeconds = 10

func probePeriod(pr *Probe) int {
	if pr.PeriodSeconds > 0 {
		return pr.PeriodSeconds
	}
	return 10
}

func probeThreshold(pr *Probe) int {
	if pr.FailureThreshold > 0 {
		return pr.FailureThreshold
	}
	return 3
}

// probeTimeline replays a probe against an app that starts accepting
// connections startSeconds after the container starts. It returns the time
// of the first success (okAt) or, if failures reach the threshold first,
// the time the kubelet gives up (killAt). Exactly one of them is >= 0.
func probeTimeline(pr *Probe, startSeconds int, endpointOK bool) (killAt, okAt int) {
	fails := 0
	for t := pr.InitialDelaySeconds; t < 100000; t += probePeriod(pr) {
		if endpointOK && t >= startSeconds {
			return -1, t
		}
		fails++
		if fails >= probeThreshold(pr) {
			return t, -1
		}
	}
	return -1, -1
}

func isShell(s string) bool {
	switch s {
	case "sh", "bash", "ash", "/bin/sh", "/bin/bash", "/bin/ash":
		return true
	}
	return false
}

// shellScript returns the script of a `sh -c SCRIPT` command line.
func shellScript(cmd []string) (string, bool) {
	if len(cmd) >= 3 && isShell(cmd[0]) && cmd[1] == "-c" {
		return strings.Join(cmd[2:], " "), true
	}
	return "", false
}

// runStartupScript gives a container's `sh -c` command its file-system side
// effects (touch, echo > file, mkdir) when the container starts. Commands
// the simulator doesn't know, such as sleep loops, are ignored.
func (c *Cluster) runStartupScript(p *Pod, i int) {
	ctr := &p.Spec.Containers[i]
	full := append(append([]string{}, ctr.Command...), ctr.Args...)
	script, ok := shellScript(full)
	if !ok {
		return
	}
	env, _ := c.containerEnv(p, ctr)
	_, _ = c.execScript(p, i, env, script)
}

// runCommand runs a command inside a container (an exec probe).
func (c *Cluster) runCommand(p *Pod, i int, cmd []string) (string, error) {
	if len(cmd) == 0 {
		return "", errf("exec: no command")
	}
	env, _ := c.containerEnv(p, &p.Spec.Containers[i])
	if script, ok := shellScript(cmd); ok {
		return c.execScript(p, i, env, script)
	}
	return c.execProgram(p, i, env, cmd[0], cmd[1:])
}

// containerUp reports whether a running container's process accepts
// connections yet.
func containerUp(cs ContainerStatus, info *ImageInfo, tick int64) bool {
	if cs.State != "running" {
		return false
	}
	return int(tick-cs.StartTick)*tickSeconds >= info.StartupSeconds
}

// probeCheck evaluates one probe against the container's current state. up
// says whether the process listens yet. static reports a failure that will
// not go away by itself (wrong port or path).
func (c *Cluster) probeCheck(pr *Probe, p *Pod, i int, info *ImageInfo, up bool) (ok bool, msg string, static bool) {
	ip := orDefault(p.Status.PodIP, "pod-ip")
	ctr := &p.Spec.Containers[i]
	listening := containerPorts(ctr, info)
	switch {
	case pr.Exec != nil:
		out, err := c.runCommand(p, i, pr.Exec.Command)
		if err != nil {
			first := strings.Split(err.Error(), "\n")[0]
			return false, strings.TrimSpace(first), false
		}
		_ = out
		return true, "", false
	case pr.HTTPGet != nil:
		port := pr.HTTPGet.Port
		path := orDefault(pr.HTTPGet.Path, "/")
		refused := fmt.Sprintf("Get \"http://%s:%d%s\": dial tcp %s:%d: connect: connection refused", ip, port, path, ip, port)
		if !listening[port] {
			return false, refused, true
		}
		if !up {
			return false, refused, false
		}
		for _, rp := range info.ReadyPaths {
			if rp == path {
				if ok, _ := c.dependenciesReady(p, ctr, info); !ok {
					return false, "HTTP probe failed with statuscode: 503", false
				}
				return true, "", false
			}
		}
		for _, hp := range info.HealthyPaths {
			if hp == path {
				return true, "", false
			}
		}
		return false, "HTTP probe failed with statuscode: 404", true
	case pr.TCPSocket != nil:
		port := pr.TCPSocket.Port
		refused := fmt.Sprintf("dial tcp %s:%d: connect: connection refused", ip, port)
		if !listening[port] {
			return false, refused, true
		}
		if !up {
			return false, refused, false
		}
		return true, "", false
	}
	return true, "", false
}

// probeContainer runs the kubelet's probes for one running container and
// reports whether it is Ready, and whether it is running but failing its
// readiness probe (as opposed to still starting). It may restart the
// container, or leave it in CrashLoopBackOff.
func (c *Cluster) probeContainer(p *Pod, i int, info *ImageInfo) (ready, failing bool) {
	ctr := &p.Spec.Containers[i]
	cs := &p.Status.ContainerStatuses[i]
	ns, name := p.Metadata.Namespace, p.Metadata.Name
	elapsed := int(c.Tick-cs.StartTick) * tickSeconds
	startS := info.StartupSeconds
	up := elapsed >= startS
	startedAt := 0

	if sp := ctr.StartupProbe; sp != nil {
		endpointOK, msg, _ := c.probeCheck(sp, p, i, info, true)
		killAt, okAt := probeTimeline(sp, startS, endpointOK)
		if okAt < 0 || elapsed < okAt {
			cs.Started = false
			if okAt < 0 && elapsed >= killAt {
				_, msg, _ = c.probeCheck(sp, p, i, info, up)
				c.probeKill(p, i, "Startup", msg, true)
				return false, false
			}
			if elapsed >= sp.InitialDelaySeconds && elapsed > 0 {
				_, now, _ := c.probeCheck(sp, p, i, info, up)
				if now == "" {
					now = msg
				}
				c.event(ns, "Warning", "Unhealthy", "Pod", name, "Startup probe failed: "+now)
			}
			return false, false
		}
		startedAt = okAt
	}
	cs.Started = true

	if lp := ctr.LivenessProbe; lp != nil {
		since := elapsed - startedAt
		if !up {
			// Still starting: will liveness give up before the app is up?
			killAt, _ := probeTimeline(lp, startS-startedAt, true)
			if killAt >= 0 && since >= killAt {
				_, msg, _ := c.probeCheck(lp, p, i, info, false)
				c.probeKill(p, i, "Liveness", msg, true)
				return false, false
			}
			if since >= lp.InitialDelaySeconds && since > 0 {
				_, msg, _ := c.probeCheck(lp, p, i, info, false)
				c.event(ns, "Warning", "Unhealthy", "Pod", name, "Liveness probe failed: "+msg)
			}
		} else if since >= lp.InitialDelaySeconds && since > 0 {
			ok, msg, static := c.probeCheck(lp, p, i, info, true)
			if ok {
				cs.ProbeFailures = 0
			} else {
				step := tickSeconds / probePeriod(lp)
				if step < 1 {
					step = 1
				}
				cs.ProbeFailures += step
				c.event(ns, "Warning", "Unhealthy", "Pod", name, "Liveness probe failed: "+msg)
				if cs.ProbeFailures >= probeThreshold(lp) {
					c.probeKill(p, i, "Liveness", msg, static)
					return false, false
				}
			}
		}
	}

	if rp := ctr.ReadinessProbe; rp != nil {
		since := elapsed - startedAt
		first := rp.InitialDelaySeconds
		if first < tickSeconds {
			first = tickSeconds
		}
		if since < first {
			return false, false
		}
		ok, msg, _ := c.probeCheck(rp, p, i, info, up)
		if !ok {
			c.event(ns, "Warning", "Unhealthy", "Pod", name, "Readiness probe failed: "+msg)
			return false, up
		}
	}
	// Without a readiness probe a running container counts as Ready at
	// once, even if its process doesn't accept connections yet.
	return true, false
}

// probeKill restarts a container that failed its liveness or startup probe.
// static failures (the probe can never pass) end in CrashLoopBackOff.
func (c *Cluster) probeKill(p *Pod, i int, kind, msg string, static bool) {
	ctr := &p.Spec.Containers[i]
	cs := &p.Status.ContainerStatuses[i]
	ns, name := p.Metadata.Namespace, p.Metadata.Name
	if info, err := LookupImage(ctr.Image); err == nil {
		cs.PreviousLogs = c.containerLogs(p, i, info)
	}
	c.event(ns, "Warning", "Unhealthy", "Pod", name, kind+" probe failed: "+msg)
	c.event(ns, "Normal", "Killing", "Pod", name, fmt.Sprintf("Container %s failed %s probe, will be restarted", ctr.Name, strings.ToLower(kind)))
	cs.RestartCount++
	cs.LastState, cs.ExitCode = "Error", 137
	cs.Ready, cs.Started, cs.ProbeFailures = false, false, 0
	if static && cs.RestartCount >= 3 {
		cs.ProbeLoop = true
		cs.State, cs.Reason = "waiting", "CrashLoopBackOff"
		cs.Message = fmt.Sprintf("back-off restarting failed container %s: its %s probe keeps failing", ctr.Name, strings.ToLower(kind))
		c.event(ns, "Warning", "BackOff", "Pod", name, "Back-off restarting failed container "+ctr.Name+" in pod "+name)
		return
	}
	cs.State, cs.Reason, cs.Message = "running", "", ""
	cs.StartTick = c.Tick
	c.event(ns, "Normal", "Started", "Pod", name, "Started container "+ctr.Name)
	c.runStartupScript(p, i)
}

// parseEndpoint extracts host and port from "host", "host:port" or a URL.
func parseEndpoint(v string, defPort int) (string, int) {
	v = strings.TrimSpace(v)
	if strings.Contains(v, "://") {
		u, err := url.Parse(v)
		if err != nil {
			return v, defPort
		}
		port := defPort
		if u.Port() != "" {
			port, _ = strconv.Atoi(u.Port())
		} else {
			switch u.Scheme {
			case "http":
				port = 80
			case "https":
				port = 443
			case "postgres", "postgresql":
				port = 5432
			case "redis":
				port = 6379
			case "amqp":
				port = 5672
			}
		}
		return u.Hostname(), port
	}
	if h, ps, ok := strings.Cut(v, ":"); ok {
		if n, err := strconv.Atoi(ps); err == nil {
			return h, n
		}
	}
	return v, defPort
}

// dependencyTarget is where a dependency setting points.
func dependencyValue(env map[string]string, d Dependency) string {
	if v := env[d.Env]; v != "" {
		return v
	}
	return d.Default
}

// dependenciesReady reports whether every service an application needs is
// reachable from its Pod; the message names the first one that isn't.
func (c *Cluster) dependenciesReady(p *Pod, ctr *Container, info *ImageInfo) (bool, string) {
	env, _ := c.containerEnv(p, ctr)
	for _, d := range info.Dependencies {
		host, port := parseEndpoint(dependencyValue(env, d), d.Port)
		if err := c.reachable(p, host, port); err != "" {
			return false, fmt.Sprintf("%s (%s=%s:%d)", err, d.Env, host, port)
		}
	}
	return true, ""
}

// reachable reports why a TCP connection from a Pod to host:port would
// fail, or "" if it would succeed.
func (c *Cluster) reachable(from *Pod, host string, port int) string {
	if !isIPv4(host) && !c.dnsAllowed(from) {
		return fmt.Sprintf("lookup %s on 10.96.0.10:53: read udp: i/o timeout", host)
	}
	svc, pod := c.resolve(from.Metadata.Namespace, host)
	if svc == nil && pod == nil {
		return fmt.Sprintf("lookup %s: no such host", host)
	}
	if pod != nil {
		if !pod.Status.Ready {
			return fmt.Sprintf("dial tcp %s:%d: connect: connection refused", host, port)
		}
		if why := c.networkDenied(from, pod, port); why != "" {
			return why
		}
		return ""
	}
	targetPort := port
	if svc.Spec.ClusterIP != "None" {
		found := false
		for _, sp := range svc.Spec.Ports {
			if sp.Port == port {
				found = true
				targetPort = orInt(sp.TargetPort, sp.Port)
			}
		}
		if !found {
			return fmt.Sprintf("dial tcp %s:%d: i/o timeout", svc.Spec.ClusterIP, port)
		}
	}
	eps := c.Endpoints(svc)
	if len(eps) == 0 {
		return fmt.Sprintf("dial tcp %s:%d: connect: connection refused (Service %s has no ready endpoints)", orDefault(svc.Spec.ClusterIP, host), port, svc.Metadata.Name)
	}
	why := ""
	for _, e := range eps {
		t := c.Pod(svc.Metadata.Namespace, e.PodName)
		if t == nil {
			continue
		}
		if w := c.networkDenied(from, t, targetPort); w != "" {
			why = w
			continue
		}
		if _, ok := c.containerListening(t, targetPort); !ok {
			why = fmt.Sprintf("dial tcp %s:%d: connect: connection refused", t.Status.PodIP, targetPort)
			continue
		}
		return ""
	}
	return why
}

// containerListening finds the container of a Pod whose process listens on port.
func (c *Cluster) containerListening(p *Pod, port int) (int, bool) {
	for i := range p.Spec.Containers {
		info, err := LookupImage(p.Spec.Containers[i].Image)
		if err != nil || i >= len(p.Status.ContainerStatuses) {
			continue
		}
		if containerPorts(&p.Spec.Containers[i], info)[port] && containerUp(p.Status.ContainerStatuses[i], info, c.Tick) {
			return i, true
		}
	}
	return 0, false
}

// validateProbe checks that a probe has exactly one handler and sane numbers.
func validateProbe(pr *Probe, path string) error {
	if pr == nil {
		return nil
	}
	n := 0
	if pr.HTTPGet != nil {
		n++
		if pr.HTTPGet.Port < 1 || pr.HTTPGet.Port > 65535 {
			return errf("%s.httpGet.port: Invalid value: %d: must be between 1 and 65535", path, pr.HTTPGet.Port)
		}
	}
	if pr.TCPSocket != nil {
		n++
		if pr.TCPSocket.Port < 1 || pr.TCPSocket.Port > 65535 {
			return errf("%s.tcpSocket.port: Invalid value: %d: must be between 1 and 65535", path, pr.TCPSocket.Port)
		}
	}
	if pr.Exec != nil {
		n++
		if len(pr.Exec.Command) == 0 {
			return errf("%s.exec.command: Required value", path)
		}
	}
	if n == 0 {
		return errf("%s: Required value: must specify a handler type (httpGet, tcpSocket or exec)", path)
	}
	if n > 1 {
		return errf("%s: Forbidden: may not specify more than 1 handler type", path)
	}
	for f, v := range map[string]int{"initialDelaySeconds": pr.InitialDelaySeconds, "periodSeconds": pr.PeriodSeconds, "failureThreshold": pr.FailureThreshold, "timeoutSeconds": pr.TimeoutSeconds} {
		if v < 0 {
			return errf("%s.%s: Invalid value: %d: must be greater than or equal to 0", path, f, v)
		}
	}
	if pr.SuccessThreshold > 1 && !strings.HasSuffix(path, "readinessProbe") {
		return errf("%s.successThreshold: Invalid value: %d: must be 1", path, pr.SuccessThreshold)
	}
	return nil
}
