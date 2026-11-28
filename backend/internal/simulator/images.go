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
	// RequiredEnv lists environment variables without which the process exits.
	RequiredEnv []string
	// ExitsImmediately means the default process ends at once (e.g. busybox's sh).
	ExitsImmediately bool
	// HealthyPaths lists HTTP paths that return 200 for probes.
	HealthyPaths []string
	Logs         func(p *Pod, c *Container) []string
	Description  string
}

var imageCatalog = map[string]*ImageInfo{}

func registerImage(info *ImageInfo) { imageCatalog[info.Repo] = info }

func init() {
	registerImage(&ImageInfo{
		Repo: "nginx", Tags: []string{"latest", "1.25", "1.26", "1.27", "alpine", "stable"}, DefaultPort: 80,
		HealthyPaths: []string{"/", "/index.html"},
		Description:  "NGINX web server serving a static welcome page on port 80",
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
		Repo: "rabbitmq", Tags: []string{"latest", "3", "3-management", "4"}, DefaultPort: 5672,
		Description: "RabbitMQ message broker on port 5672",
		Logs: func(p *Pod, c *Container) []string {
			return []string{"Starting RabbitMQ 3.13 on Erlang 26", "Server startup complete; 0 plugins started."}
		},
	})
	registerImage(&ImageInfo{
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
		Repo: "kubelab/web-frontend", Tags: []string{"1.0", "1.1", "latest"}, DefaultPort: 3000,
		HealthyPaths: []string{"/", "/healthz"},
		Description:  "Sample web frontend on port 3000",
		Logs: func(p *Pod, c *Container) []string {
			return []string{"> web-frontend@1.0.0 start", "ready - started server on 0.0.0.0:3000"}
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
	for _, name := range []string{"nginx", "httpd", "redis", "postgres", "busybox", "rabbitmq", "kubelab/hello-api", "kubelab/web-frontend"} {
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
