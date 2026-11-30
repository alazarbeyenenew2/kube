package simulator

import (
	"fmt"
	"strings"
)

// ImageInfo describes how a known image behaves inside the simulator.
// Behaviour is fixed so that every challenge is reproducible.
type ImageInfo struct {
	Repo        string
	Tags        []string
	DefaultPort int
	// ExtraPorts are further ports the process listens on.
	ExtraPorts []int
	// RequiredEnv lists environment variables without which the process exits.
	RequiredEnv []string
	// ExitsImmediately means the default process ends at once (e.g. busybox's sh).
	ExitsImmediately bool
	// HealthyPaths lists HTTP paths that return 200 for probes.
	HealthyPaths []string
	Logs         func(p *Pod, c *Container) []string
	// LogsFor, when set, replaces Logs for apps whose output depends on the cluster.
	LogsFor     func(c *Cluster, p *Pod, ctr *Container) []string
	Description string
	// MemoryMi and CPUMilli are the process's steady-state usage, reported by
	// kubectl top. A memory limit below MemoryMi gets the container OOMKilled;
	// a CPU limit below CPUMilli only throttles it.
	MemoryMi int
	CPUMilli int
	// StartupSeconds is how long the process needs before it accepts
	// connections. Until then every probe against it fails.
	StartupSeconds int
	// ReadyPaths answer 200 only while every dependency is reachable
	// (503 otherwise); other HealthyPaths always answer 200 once started.
	ReadyPaths []string
	// Dependencies are services the app needs, read from environment
	// variables (host, host:port or a URL); Default applies when unset.
	Dependencies []Dependency
	// User is the UID the image runs as by default (0 = root).
	User int64
	// WritablePaths must be writable at start-up (with a read-only root
	// filesystem they need a volume, or the process exits).
	WritablePaths []string
	// Serve, when set, answers HTTP requests instead of the default page.
	Serve func(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string)
}

// Dependency is a service an application connects to.
type Dependency struct {
	Env     string
	Default string
	Port    int
}

var imageCatalog = map[string]*ImageInfo{}

func registerImage(info *ImageInfo) { imageCatalog[info.Repo] = info }

func init() {
	registerImage(&ImageInfo{
		MemoryMi: 12, CPUMilli: 2,
		Repo: "nginx", Tags: []string{"latest", "1.25", "1.26", "1.27", "alpine", "stable"}, DefaultPort: 80,
		WritablePaths: []string{"/var/cache/nginx", "/var/run"},
		HealthyPaths:  []string{"/", "/index.html"},
		Description:   "NGINX web server serving a static welcome page on port 80",
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				"/docker-entrypoint.sh: /docker-entrypoint.d/ is not empty, will attempt to perform configuration",
				"/docker-entrypoint.sh: Launching /docker-entrypoint.d/10-listen-on-ipv6-by-default.sh",
				"/docker-entrypoint.sh: Configuration complete; ready for start up",
				"[notice] 1#1: using the \"epoll\" event method",
				"[notice] 1#1: start worker processes",
				fmt.Sprintf("10.244.0.1 - - \"GET / HTTP/1.1\" 200 615 \"-\" \"kube-probe\" (pod %s)", p.Metadata.Name),
			}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 22, CPUMilli: 2,
		Repo: "httpd", Tags: []string{"latest", "2.4", "alpine"}, DefaultPort: 80, HealthyPaths: []string{"/"},
		Description: "Apache HTTP server on port 80",
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				"AH00558: httpd: Could not reliably determine the server's fully qualified domain name",
				"[mpm_event:notice] AH00489: Apache/2.4.62 (Unix) configured -- resuming normal operations",
			}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 9, CPUMilli: 4,
		Repo: "redis", Tags: []string{"latest", "7", "7.2", "7.4", "alpine"}, DefaultPort: 6379,
		Description: "Redis in-memory data store on port 6379",
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				"1:C * oO0OoO0OoO0Oo Redis is starting oO0OoO0OoO0Oo",
				"1:M * Running mode=standalone, port=6379.",
				"1:M * Server initialized",
				"1:M * Ready to accept connections tcp",
			}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 42, CPUMilli: 6,
		Repo: "postgres", Tags: []string{"latest", "15", "16", "17", "alpine"}, DefaultPort: 5432,
		RequiredEnv: []string{"POSTGRES_PASSWORD"},
		Description: "PostgreSQL database on port 5432 (requires POSTGRES_PASSWORD)",
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				"PostgreSQL init process complete; ready for start up.",
				"LOG:  listening on IPv4 address \"0.0.0.0\", port 5432",
				"LOG:  database system is ready to accept connections",
			}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 1, CPUMilli: 0,
		Repo: "busybox", Tags: []string{"latest", "1.36", "1.37"}, ExitsImmediately: true,
		Description: "Minimal shell image; its default command exits immediately",
		Logs: func(p *Pod, c *Container) []string {
			if len(c.Command) > 0 || len(c.Args) > 0 {
				return []string{"(busybox) running: " + strings.Join(append(append([]string{}, c.Command...), c.Args...), " ")}
			}
			return []string{}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 130, CPUMilli: 15,
		Repo: "rabbitmq", Tags: []string{"latest", "3", "3-management", "4"}, DefaultPort: 5672,
		Description: "RabbitMQ message broker on port 5672",
		Logs: func(p *Pod, c *Container) []string {
			return []string{"Starting RabbitMQ 3.13 on Erlang 26", "Server startup complete; 0 plugins started."}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 48, CPUMilli: 5,
		Repo: "kubelab/hello-api", Tags: []string{"1.0", "1.1", "2.0", "latest"}, DefaultPort: 8080,
		RequiredEnv:  []string{"APP_MODE"},
		HealthyPaths: []string{"/", "/healthz", "/ready"},
		Description:  "Sample Go API on port 8080 (requires APP_MODE)",
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				"{\"level\":\"info\",\"msg\":\"loading configuration\"}",
				"{\"level\":\"info\",\"msg\":\"listening\",\"addr\":\":8080\"}",
			}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 64, CPUMilli: 3,
		Repo: "kubelab/web-frontend", Tags: []string{"1.0", "1.1", "latest"}, DefaultPort: 3000,
		HealthyPaths: []string{"/", "/healthz"},
		Description:  "Sample web frontend on port 3000",
		Logs: func(p *Pod, c *Container) []string {
			return []string{"> web-frontend@1.0.0 start", "ready - started server on 0.0.0.0:3000"}
		},
	})
	registerImage(&ImageInfo{
		MemoryMi: 300, CPUMilli: 250,
		Repo: "kubelab/report-worker", Tags: []string{"1.0", "latest"},
		Description: "Batch worker that builds reports in memory (needs about 300Mi of RAM and 250m CPU)",
		Logs: func(p *Pod, c *Container) []string {
			lines := []string{
				"{\"level\":\"info\",\"msg\":\"report-worker starting\",\"version\":\"1.0\"}",
				"{\"level\":\"info\",\"msg\":\"loading dataset\",\"rows\":2400000}",
			}
			limit := int64(-1)
			if l, ok := c.Resources.Limits["memory"]; ok {
				limit = storageBytes(l) >> 20
			}
			// Under a too-small limit the log just stops: the kernel kills the
			// process mid-load, so it never gets to write an error.
			for i, heap := range []int64{96, 170, 238, 292} {
				if limit >= 0 && heap > limit {
					return lines
				}
				lines = append(lines, fmt.Sprintf("{\"level\":\"info\",\"msg\":\"loaded chunk\",\"chunk\":%d,\"of\":4,\"heapMi\":%d}", i+1, heap))
			}
			return append(lines, "{\"level\":\"info\",\"msg\":\"waiting for report jobs\"}")
		},
	})
}

// ParseImage splits "repo:tag" (tag defaults to latest).
func ParseImage(image string) (repo, tag string) {
	repo, tag = image, "latest"
	if i := strings.LastIndex(image, ":"); i > 0 && !strings.Contains(image[i:], "/") {
		repo, tag = image[:i], image[i+1:]
	}
	repo = strings.TrimPrefix(repo, "docker.io/")
	repo = strings.TrimPrefix(repo, "library/")
	return repo, tag
}

// LookupImage reports whether the virtual registry can pull an image.
func LookupImage(image string) (*ImageInfo, error) {
	repo, tag := ParseImage(image)
	info, ok := imageCatalog[repo]
	if !ok {
		return nil, fmt.Errorf("pull access denied for %s, repository does not exist or may require authorization", repo)
	}
	for _, t := range info.Tags {
		if t == tag {
			return info, nil
		}
	}
	return nil, fmt.Errorf("manifest for %s:%s not found: manifest unknown", repo, tag)
}

// KnownImages lists images available in the virtual registry.
func KnownImages() []string {
	out := []string{}
	for _, name := range []string{"nginx", "nginxinc/nginx-unprivileged", "httpd", "redis", "postgres", "busybox", "rabbitmq", "bitnami/kubectl",
		"kubelab/hello-api", "kubelab/web-frontend", "kubelab/report-worker", "kubelab/slow-api", "kubelab/orders-api", "kubelab/load-generator",
		"kubelab/api-gateway", "kubelab/auth-service", "kubelab/transaction-service", "kubelab/notification-service", ingressControllerImage} {
		info := imageCatalog[name]
		out = append(out, fmt.Sprintf("%s (tags: %s) — %s", name, strings.Join(info.Tags, ", "), info.Description))
	}
	return out
}

// containerName derives a default container name from an image, as kubectl does.
func containerName(image string) string {
	repo, _ := ParseImage(image)
	if i := strings.LastIndex(repo, "/"); i >= 0 {
		repo = repo[i+1:]
	}
	return repo
}
