package simulator

import (
	"fmt"
	"strings"
)

// Application images used by the health-check, troubleshooting and capstone
// modules. Their behaviour is fixed so challenges are reproducible: slow
// start-up, readiness that depends on downstream services, and an API
// gateway that proxies to other Services through cluster DNS.

func jsonBody(kv ...string) string {
	parts := []string{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		if strings.HasPrefix(v, "[") || strings.HasPrefix(v, "{") || v == "true" || v == "false" {
			parts = append(parts, fmt.Sprintf("%q:%s", kv[i], v))
		} else {
			parts = append(parts, fmt.Sprintf("%q:%q", kv[i], v))
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// dependencyLogs reports, like a real service would, which dependencies it
// can't reach.
func dependencyLogs(c *Cluster, p *Pod, ctr *Container, info *ImageInfo, service string) []string {
	env, _ := c.containerEnv(p, ctr)
	lines := []string{jsonBody("level", "info", "msg", "starting "+service, "version", strings.TrimPrefix(ctr.Image[strings.LastIndex(ctr.Image, ":")+1:], "v"))}
	allOK := true
	for _, d := range info.Dependencies {
		v := dependencyValue(env, d)
		host, port := parseEndpoint(v, d.Port)
		if why := c.reachable(p, host, port); why != "" {
			allOK = false
			lines = append(lines, jsonBody("level", "warn", "msg", "dependency unavailable, readiness will fail", "env", d.Env, "target", fmt.Sprintf("%s:%d", host, port), "error", why))
		} else {
			lines = append(lines, jsonBody("level", "info", "msg", "connected", "env", d.Env, "target", fmt.Sprintf("%s:%d", host, port)))
		}
	}
	if allOK {
		lines = append(lines, jsonBody("level", "info", "msg", "ready to serve", "addr", fmt.Sprintf(":%d", info.DefaultPort)))
	}
	return lines
}

// serviceServe answers for a backend service: 503 while a dependency is
// unreachable, otherwise a JSON description of who answered.
func serviceServe(service string) func(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string) {
	return func(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string) {
		info, _ := LookupImage(ctr.Image)
		if req.Path == "/healthz" {
			return 200, "ok"
		}
		if ok, why := c.dependenciesReady(p, ctr, info); !ok {
			return 503, jsonBody("service", service, "error", "dependency unavailable", "detail", why)
		}
		_, tag := ParseImage(ctr.Image)
		return 200, jsonBody("service", service, "version", tag, "pod", p.Metadata.Name, "path", req.Path)
	}
}

func gatewayServe(c *Cluster, p *Pod, ctr *Container, req httpRequest) (int, string) {
	env, _ := c.containerEnv(p, ctr)
	var dep Dependency
	switch {
	case req.Path == "/healthz":
		return 200, "ok"
	case req.Path == "/":
		return 200, jsonBody("service", "api-gateway", "pod", p.Metadata.Name, "routes", `["/auth","/transactions"]`)
	case req.Path == "/auth" || strings.HasPrefix(req.Path, "/auth/"):
		dep = Dependency{Env: "AUTH_URL", Default: "http://auth:8080", Port: 8080}
	case req.Path == "/transactions" || strings.HasPrefix(req.Path, "/transactions/"):
		dep = Dependency{Env: "TRANSACTIONS_URL", Default: "http://transactions:8080", Port: 8080}
	default:
		return 404, jsonBody("error", "no route for "+req.Path)
	}
	host, port := parseEndpoint(dependencyValue(env, dep), dep.Port)
	target, _, why := c.route(p, host, port)
	if why != "" {
		return 502, jsonBody("error", "bad gateway", "upstream", fmt.Sprintf("%s:%d", host, port), "detail", why)
	}
	resp, why := c.deliver(target, httpRequest{Method: req.Method, Host: host, Path: req.Path, From: p})
	if why != "" {
		return 502, jsonBody("error", "bad gateway", "upstream", fmt.Sprintf("%s:%d", host, port), "detail", why)
	}
	return resp.Status, jsonBody("gateway", p.Metadata.Name, "upstream", fmt.Sprintf("%s:%d", host, port)) + "\n" + resp.Body
}

func init() {
	registerImage(&ImageInfo{
		MemoryMi: 80, CPUMilli: 6, User: 10001, StartupSeconds: 60,
		Repo: "kubelab/slow-api", Tags: []string{"1.0", "latest"}, DefaultPort: 8080,
		HealthyPaths: []string{"/healthz"},
		Description:  "An API that needs about 60 seconds to warm its cache before it accepts connections (port 8080, /healthz)",
		Serve:        serviceServe("slow-api"),
		Logs: func(p *Pod, c *Container) []string {
			return []string{
				jsonBody("level", "info", "msg", "warming cache; this takes about 60s"),
				jsonBody("level", "info", "msg", "cache warm", "entries", "120000"),
				jsonBody("level", "info", "msg", "listening", "addr", ":8080"),
			}
		},
	})
	orders := &ImageInfo{
		MemoryMi: 52, CPUMilli: 5, User: 10001,
		Repo: "kubelab/orders-api", Tags: []string{"1.0", "latest"}, DefaultPort: 8080,
		HealthyPaths: []string{"/healthz"}, ReadyPaths: []string{"/ready"},
		Dependencies: []Dependency{{Env: "DB_HOST", Default: "orders-db", Port: 5432}},
		Description:  "Orders API on port 8080: /healthz is always OK, /ready fails while its database (DB_HOST, default orders-db:5432) is unreachable",
		Serve:        serviceServe("orders-api"),
	}
	orders.LogsFor = func(c *Cluster, p *Pod, ctr *Container) []string {
		return dependencyLogs(c, p, ctr, orders, "orders-api")
	}
	registerImage(orders)

	gateway := &ImageInfo{
		MemoryMi: 40, CPUMilli: 4, User: 10001,
		Repo: "kubelab/api-gateway", Tags: []string{"1.0", "latest"}, DefaultPort: 8080,
		HealthyPaths: []string{"/healthz"}, ReadyPaths: []string{"/ready"},
		Dependencies: []Dependency{{Env: "AUTH_URL", Default: "http://auth:8080", Port: 8080}, {Env: "TRANSACTIONS_URL", Default: "http://transactions:8080", Port: 8080}},
		Description:  "API gateway on port 8080: routes /auth/* to AUTH_URL and /transactions/* to TRANSACTIONS_URL",
		Serve:        gatewayServe,
	}
	gateway.LogsFor = func(c *Cluster, p *Pod, ctr *Container) []string {
		return dependencyLogs(c, p, ctr, gateway, "api-gateway")
	}
	registerImage(gateway)

	auth := &ImageInfo{
		MemoryMi: 45, CPUMilli: 5, User: 10001,
		Repo: "kubelab/auth-service", Tags: []string{"1.0", "latest"}, DefaultPort: 8080,
		RequiredEnv:  []string{"JWT_SECRET"},
		HealthyPaths: []string{"/healthz"}, ReadyPaths: []string{"/ready"},
		Dependencies: []Dependency{{Env: "DATABASE_URL", Default: "postgres://auth@postgres:5432/bank", Port: 5432}, {Env: "REDIS_URL", Default: "redis://redis:6379", Port: 6379}},
		Description:  "Authentication service on port 8080 (requires JWT_SECRET; needs PostgreSQL and Redis)",
		Serve:        serviceServe("auth"),
	}
	auth.LogsFor = func(c *Cluster, p *Pod, ctr *Container) []string {
		return dependencyLogs(c, p, ctr, auth, "auth-service")
	}
	registerImage(auth)

	tx := &ImageInfo{
		MemoryMi: 60, CPUMilli: 8, User: 10001,
		Repo: "kubelab/transaction-service", Tags: []string{"1.0", "1.1", "latest"}, DefaultPort: 8080,
		RequiredEnv:  []string{"DB_PASSWORD"},
		HealthyPaths: []string{"/healthz"}, ReadyPaths: []string{"/ready"},
		Dependencies: []Dependency{{Env: "DATABASE_URL", Default: "postgres://transactions@postgres:5432/bank", Port: 5432}, {Env: "AMQP_URL", Default: "amqp://rabbitmq:5672", Port: 5672}},
		Description:  "Transaction service on port 8080 (requires DB_PASSWORD; needs PostgreSQL and RabbitMQ). Tag 1.1 has a broken database migration.",
		Serve:        serviceServe("transactions"),
	}
	tx.LogsFor = func(c *Cluster, p *Pod, ctr *Container) []string {
		if _, tag := ParseImage(ctr.Image); tag == "1.1" {
			return []string{
				jsonBody("level", "info", "msg", "starting transaction-service", "version", "1.1"),
				jsonBody("level", "info", "msg", "running database migrations", "from", "0041", "to", "0042"),
				jsonBody("level", "fatal", "msg", "migration 0042_add_currency failed", "error", "column \"currency\" of relation \"transfers\" does not exist"),
			}
		}
		return dependencyLogs(c, p, ctr, tx, "transaction-service")
	}
	registerImage(tx)

	notify := &ImageInfo{
		MemoryMi: 35, CPUMilli: 3, User: 10001,
		Repo: "kubelab/notification-service", Tags: []string{"1.0", "latest"}, DefaultPort: 8080,
		HealthyPaths: []string{"/healthz"}, ReadyPaths: []string{"/ready"},
		Dependencies: []Dependency{{Env: "AMQP_URL", Default: "amqp://rabbitmq:5672", Port: 5672}},
		Description:  "Notification worker: consumes transaction events from RabbitMQ (AMQP_URL); health endpoint on port 8080",
		Serve:        serviceServe("notifications"),
	}
	notify.LogsFor = func(c *Cluster, p *Pod, ctr *Container) []string {
		lines := dependencyLogs(c, p, ctr, notify, "notification-service")
		if ok, _ := c.dependenciesReady(p, ctr, notify); ok {
			lines = append(lines, jsonBody("level", "info", "msg", "consuming", "queue", "transactions.completed"))
		}
		return lines
	}
	registerImage(notify)
}

// crashesOnStart reports images whose process exits right after starting
// for a reason other than configuration (a bad release).
func crashesOnStart(ctr *Container) string {
	if repo, tag := ParseImage(ctr.Image); repo == "kubelab/transaction-service" && tag == "1.1" {
		return "migration 0042_add_currency failed: column \"currency\" of relation \"transfers\" does not exist"
	}
	return ""
}
