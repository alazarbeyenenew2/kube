package simulator

import (
	"fmt"
	"strings"
)

// Workload security: the ServiceAccount admission plugin, Pod Security
// Admission (namespace labels pod-security.kubernetes.io/enforce=baseline or
// restricted) and the runtime effect of securityContext settings (which user
// a process runs as, a read-only root filesystem).

const psaEnforce = "pod-security.kubernetes.io/enforce"

// baselineCaps are the capabilities the baseline profile allows adding.
var baselineCaps = map[string]bool{"AUDIT_WRITE": true, "CHOWN": true, "DAC_OVERRIDE": true, "FOWNER": true, "FSETID": true, "KILL": true, "MKNOD": true,
	"NET_BIND_SERVICE": true, "SETFCAP": true, "SETGID": true, "SETPCAP": true, "SETUID": true, "SYS_CHROOT": true}

func boolPtr(b *bool) bool { return b != nil && *b }

// admitServiceAccount sets the default ServiceAccount and rejects Pods
// whose account does not exist.
func (c *Cluster) admitServiceAccount(p *Pod) error {
	if p.Spec.ServiceAccountName == "" {
		p.Spec.ServiceAccountName = "default"
	}
	if c.ServiceAccount(p.Metadata.Namespace, p.Spec.ServiceAccountName) == nil {
		return fmt.Errorf("pods %q is forbidden: error looking up service account %s/%s: serviceaccount %q not found", p.Metadata.Name, p.Metadata.Namespace, p.Spec.ServiceAccountName, p.Spec.ServiceAccountName)
	}
	return nil
}

// podSecurityViolations lists what a Pod does that a Pod Security level forbids.
func podSecurityViolations(p *Pod, level string) []string {
	if level != "baseline" && level != "restricted" {
		return nil
	}
	v := []string{}
	ps := p.Spec.SecurityContext
	if p.Spec.HostNetwork || p.Spec.HostPID || p.Spec.HostIPC {
		v = append(v, "host namespaces (hostNetwork=true, hostPID or hostIPC)")
	}
	for _, ct := range p.Spec.Containers {
		sc := ct.SecurityContext
		if sc != nil && boolPtr(sc.Privileged) {
			v = append(v, fmt.Sprintf("privileged (container %q must not set securityContext.privileged=true)", ct.Name))
		}
		if sc != nil && sc.Capabilities != nil {
			bad := []string{}
			for _, c := range sc.Capabilities.Add {
				if !baselineCaps[strings.ToUpper(c)] {
					bad = append(bad, fmt.Sprintf("%q", c))
				}
			}
			if len(bad) > 0 {
				v = append(v, fmt.Sprintf("non-default capabilities (container %q must not include %s in securityContext.capabilities.add)", ct.Name, strings.Join(bad, ", ")))
			}
		}
	}
	if level != "restricted" {
		return v
	}
	for _, ct := range p.Spec.Containers {
		sc := ct.SecurityContext
		if sc == nil || sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation {
			v = append(v, fmt.Sprintf("allowPrivilegeEscalation != false (container %q must set securityContext.allowPrivilegeEscalation=false)", ct.Name))
		}
		dropAll := false
		if sc != nil && sc.Capabilities != nil {
			for _, d := range sc.Capabilities.Drop {
				if strings.EqualFold(d, "ALL") {
					dropAll = true
				}
			}
			for _, a := range sc.Capabilities.Add {
				if !strings.EqualFold(a, "NET_BIND_SERVICE") {
					v = append(v, fmt.Sprintf("unrestricted capabilities (container %q must not include %q in securityContext.capabilities.add)", ct.Name, a))
				}
			}
		}
		if !dropAll {
			v = append(v, fmt.Sprintf("unrestricted capabilities (container %q must set securityContext.capabilities.drop=[\"ALL\"])", ct.Name))
		}
		nonRoot := (ps != nil && boolPtr(ps.RunAsNonRoot)) || (sc != nil && boolPtr(sc.RunAsNonRoot))
		if sc != nil && sc.RunAsNonRoot != nil && !*sc.RunAsNonRoot {
			nonRoot = false
		}
		if !nonRoot {
			v = append(v, fmt.Sprintf("runAsNonRoot != true (pod or container %q must set securityContext.runAsNonRoot=true)", ct.Name))
		}
		if uid := effectiveRunAsUser(p, &ct); uid != nil && *uid == 0 {
			v = append(v, fmt.Sprintf("runAsUser=0 (container %q must not set runAsUser=0)", ct.Name))
		}
		seccomp := (ps != nil && ps.SeccompProfile != nil && ps.SeccompProfile.Type != "Unconfined") || (sc != nil && sc.SeccompProfile != nil && sc.SeccompProfile.Type != "Unconfined")
		if sc != nil && sc.SeccompProfile != nil && sc.SeccompProfile.Type == "Unconfined" {
			seccomp = false
		}
		if !seccomp {
			v = append(v, fmt.Sprintf("seccompProfile (pod or container %q must set securityContext.seccompProfile.type to \"RuntimeDefault\" or \"Localhost\")", ct.Name))
		}
	}
	return v
}

// admitPodSecurity enforces the namespace's Pod Security level.
func (c *Cluster) admitPodSecurity(p *Pod) error {
	n := c.Namespaces[p.Metadata.Namespace]
	if n == nil {
		return nil
	}
	level := n.Metadata.Labels[psaEnforce]
	v := podSecurityViolations(p, level)
	if len(v) == 0 {
		return nil
	}
	return fmt.Errorf("pods %q is forbidden: violates PodSecurity \"%s:latest\": %s", p.Metadata.Name, level, strings.Join(v, ", "))
}

// effectiveRunAsUser: the container's runAsUser, else the Pod's, else nil (image default).
func effectiveRunAsUser(p *Pod, ct *Container) *int64 {
	if ct.SecurityContext != nil && ct.SecurityContext.RunAsUser != nil {
		return ct.SecurityContext.RunAsUser
	}
	if p.Spec.SecurityContext != nil && p.Spec.SecurityContext.RunAsUser != nil {
		return p.Spec.SecurityContext.RunAsUser
	}
	return nil
}

// containerUID is the UID the container's process runs as.
func containerUID(p *Pod, ct *Container, info *ImageInfo) int64 {
	if u := effectiveRunAsUser(p, ct); u != nil {
		return *u
	}
	if info != nil {
		return info.User
	}
	return 0
}

func readOnlyRoot(ct *Container) bool {
	return ct.SecurityContext != nil && boolPtr(ct.SecurityContext.ReadOnlyRootFilesystem)
}

// securityStart decides whether a container's security settings stop it
// from starting: configErr keeps it in CreateContainerConfigError, exitMsg
// makes the process exit right after it starts.
func securityStart(p *Pod, ct *Container, info *ImageInfo) (configErr, exitMsg string) {
	nonRoot := (p.Spec.SecurityContext != nil && boolPtr(p.Spec.SecurityContext.RunAsNonRoot)) || (ct.SecurityContext != nil && boolPtr(ct.SecurityContext.RunAsNonRoot))
	uid := containerUID(p, ct, info)
	if nonRoot && uid == 0 {
		if effectiveRunAsUser(p, ct) != nil {
			return fmt.Sprintf("container's runAsUser breaks non-root policy (pod: %q, container: %s)", p.Metadata.Name, ct.Name), ""
		}
		return fmt.Sprintf("container has runAsNonRoot and image will run as root (pod: %q, container: %s)", p.Metadata.Name, ct.Name), ""
	}
	if info == nil {
		return "", ""
	}
	if uid != 0 && info.User == 0 && info.DefaultPort > 0 && info.DefaultPort < 1024 && info.Repo != "busybox" {
		switch info.Repo {
		case "nginx":
			return "", "nginx: [emerg] mkdir() \"/var/cache/nginx/client_temp\" failed (13: Permission denied) — this image must start as root; use nginxinc/nginx-unprivileged to run as a non-root user"
		default:
			return "", fmt.Sprintf("bind() to 0.0.0.0:%d failed (13: Permission denied): only root may listen on ports below 1024", info.DefaultPort)
		}
	}
	if readOnlyRoot(ct) {
		for _, w := range info.WritablePaths {
			if mountFor(ct, w+"/x") == nil {
				if info.Repo == "nginx" || strings.Contains(info.Repo, "nginx-unprivileged") {
					return "", fmt.Sprintf("nginx: [emerg] mkdir() %q failed (30: Read-only file system) — mount an emptyDir volume at %s", w+"/client_temp", w)
				}
				return "", fmt.Sprintf("cannot write to %s: Read-only file system — mount an emptyDir volume there", w)
			}
		}
	}
	return "", ""
}

func init() {
	registerImage(&ImageInfo{
		MemoryMi: 10, CPUMilli: 2, User: 101, WritablePaths: []string{"/tmp"},
		Repo: "nginxinc/nginx-unprivileged", Tags: []string{"latest", "1.27", "1.27-alpine", "stable"}, DefaultPort: 8080,
		HealthyPaths: []string{"/", "/index.html"},
		Description:  "NGINX that runs as user 101 and listens on port 8080 (no root needed)",
		Serve: func(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string) {
			if req.Path != "/" && req.Path != "/index.html" {
				return 404, "<html>\n<head><title>404 Not Found</title></head>\n<body><center><h1>404 Not Found</h1></center></body>\n</html>"
			}
			return 200, fmt.Sprintf("<!DOCTYPE html>\n<html>\n<head><title>Welcome to nginx!</title></head>\n<body>\n<h1>Welcome to nginx!</h1>\n<p>Running unprivileged as uid 101.</p>\n</body>\n</html>\n<!-- served by pod %s -->", p.Metadata.Name)
		},
		Logs: func(p *Pod, c *Container) []string {
			return []string{"/docker-entrypoint.sh: Configuration complete; ready for start up", "[notice] 1#1: start worker processes"}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 30, CPUMilli: 1,
		Repo: "bitnami/kubectl", Tags: []string{"latest", "1.31"}, ExitsImmediately: true, User: 1001,
		Description: "An image with the kubectl CLI; inside a Pod it uses the Pod's ServiceAccount token",
		Logs:        func(p *Pod, c *Container) []string { return []string{} },
	})
}
