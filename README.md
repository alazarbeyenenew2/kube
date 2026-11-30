# KubeLab — learn Kubernetes by doing

A browser-based Kubernetes training platform: structured lessons, interactive diagrams, a terminal connected
to a **simulated** cluster, guided exercises, progressive hints and challenges validated against the
cluster's actual state. See [plan.md](plan.md) for the full product plan.

> The terminal never executes anything on a host. Every line is parsed by the Go simulator
> (`backend/internal/simulator`), which only changes an in-memory virtual cluster stored per learner.

## Run it

### Everything with Docker Compose

```bash
docker compose up --build
```

Open http://localhost:8777 (the app listens on all interfaces, so http://<this machine's IP>:8777 works from other devices too). Without a `.env` file the dev defaults apply, including the admin account
`admin@kubelab.local` / `change-me-admin`. To override them locally, `cp .env.example .env` and edit it.
Production is configured entirely from GitHub — see [Deploy with GitHub Actions](#deploy-with-github-actions).

### Development (hot reload)

```bash
docker compose up -d db
```

```bash
cd backend && KUBELAB_DATABASE_URL='postgres://kubelab:kubelab-dev-password@localhost:5433/kubelab?sslmode=disable' KUBELAB_ADMIN_EMAIL=admin@kubelab.local KUBELAB_ADMIN_PASSWORD=change-me-admin go run ./cmd/api
```

```bash
cd frontend && npm install && npm run dev
```

The Vite dev server (http://localhost:5173) proxies `/api` to `http://localhost:8777` (override with `KUBELAB_API`).

### Configuration

| Variable | Default | Purpose |
|---|---|---|
| `KUBELAB_DATABASE_URL` | — (required) | PostgreSQL connection string |
| `KUBELAB_ADDR` | `:8777` | Listen address (all interfaces) |
| `KUBELAB_STATIC_DIR` | — | Serve the built frontend from this directory |
| `KUBELAB_ADMIN_EMAIL` / `KUBELAB_ADMIN_PASSWORD` | — | Create/promote the bootstrap admin at startup (password ≥ 10 chars) |
| `KUBELAB_COOKIE_SECURE` | `false` | Mark the session cookie `Secure` (enable behind HTTPS) |
| `KUBELAB_SESSION_TTL` | `336h` | Session lifetime |
| `KUBELAB_LAB_TTL` | `72h` | Idle lab lifetime; expired labs are deleted and recreated fresh on next open |
| `KUBELAB_SEED_CONTENT` | `true` | Seed the course when the database has no course |
| `KUBELAB_ALLOWED_ORIGINS` | `http://localhost:5173` | CORS origins for the dev server |

## Deploy with GitHub Actions

All production configuration lives in GitHub: **Settings → Secrets and variables → Actions**. Nothing is edited on the server.
[`.github/workflows/deploy.yml`](.github/workflows/deploy.yml) runs on every push to `main` (or by hand: *Actions → Deploy → Run workflow*).

1. **Check:** gofmt, `go vet`, all Go tests (including the API integration tests against a Postgres service container),
   seed validation, frontend typecheck, tests and build, Docker image build, and compose file validation.
2. **Deploy over SSH:** copies the code with rsync, writes `.env` from the secrets and variables, backs up the database with
   `pg_dump` into `backups/` (keeps the 14 newest), runs `docker compose up -d --build`, and waits until
   `/api/v1/health` reports the database as reachable.

The workflow overwrites the server's `.env` on every deploy. To change a setting, change it in GitHub and re-run the workflow.

### 1. Prepare the server (once)

```bash
curl -fsSL https://get.docker.com | sh
```

```bash
sudo apt-get install -y rsync
```

```bash
sudo usermod -aG docker <deploy user>
```

Log out and back in after the last command. The server needs the Docker Compose plugin v2.24 or newer (the Docker install script provides it).

### 2. Make a deploy key (on your computer)

```bash
ssh-keygen -t ed25519 -f kubelab_deploy -N '' -C github-deploy
```

```bash
ssh-copy-id -i kubelab_deploy.pub <deploy user>@<server ip>
```

```bash
ssh-keyscan -H <server ip>
```

The output of the last command goes in `DEPLOY_KNOWN_HOSTS`.

### 3. Add secrets and variables

| Secret | Value |
| --- | --- |
| `DEPLOY_HOST` | server IP or hostname |
| `DEPLOY_USER` | SSH user |
| `DEPLOY_SSH_KEY` | contents of `kubelab_deploy` (the private key) |
| `DEPLOY_KNOWN_HOSTS` | output of `ssh-keyscan -H <server ip>` (recommended) |
| `KUBELAB_DB_PASSWORD` | Postgres password: `openssl rand -hex 24`. **Set it once and never change it** — Postgres keeps the password it was created with |
| `KUBELAB_ADMIN_PASSWORD` | password for the admin account (at least 10 characters) |

| Variable | Default | Value |
| --- | --- | --- |
| `KUBELAB_ADMIN_EMAIL` | (required) | email you sign in with as admin (created or promoted on every start) |
| `DOMAIN` | (none) | when set, Caddy serves the site at `https://DOMAIN` with Let's Encrypt and cookies are marked Secure (DNS must point at the server, ports 80/443 open) |
| `APP_BIND` | `0.0.0.0` | address the plain-HTTP app listens on (`0.0.0.0` = all interfaces; `127.0.0.1` = only the server, e.g. when Caddy serves HTTPS) |
| `APP_PORT` | `8777` | port of the plain-HTTP app |
| `KUBELAB_SESSION_TTL` | `336h` | sign-in session lifetime |
| `KUBELAB_LAB_TTL` | `72h` | idle lab lifetime |
| `DEPLOY_PORT` | `22` | SSH port |
| `DEPLOY_PATH` | `kubelab` | folder in the SSH user's home |

The deploy job uses the `production` environment; GitHub creates it on the first run (you can add required reviewers there).

### 4. Deploy

Push to `main`, or run the workflow from the Actions tab.

**Opening the site**: by default it listens on all interfaces, so open `http://<server ip>:8777` (allow the port in the firewall, e.g. `sudo ufw allow 8777/tcp`).
This is plain HTTP — for real users set `DOMAIN` for HTTPS, and optionally `APP_BIND=127.0.0.1` so the site is only reachable through Caddy.

**Common tasks on the server** (in `~/kubelab`)

| Task | Command |
|---|---|
| Logs | `docker compose logs -f app` |
| Restart | `docker compose restart app` |
| Stop | `docker compose down` (data is kept in the `kubelab-db` volume) |
| Manual backup | `docker compose exec -T db pg_dump -U kubelab -d kubelab --no-owner \| gzip > backups/manual.sql.gz` |
| Restore a backup | `docker compose stop app && gunzip -c backups/<file>.sql.gz \| docker compose exec -T db psql -U kubelab -d kubelab && docker compose start app` (restore into an empty database: `docker compose down -v` first deletes **all** data) |

## Tests

```bash
cd backend && go test ./...
```

```bash
cd backend && KUBELAB_TEST_DATABASE_URL='postgres://kubelab:kubelab-dev-password@localhost:5433/kubelab?sslmode=disable' go test ./internal/api/
```

```bash
cd frontend && npm test && npm run typecheck
```

```bash
cd frontend && npm run e2e
```

- **Simulator** (`internal/simulator`): replicas, scale-down, self-healing, selectors, pull errors, YAML errors, reset determinism, shell refusal,
  dynamic provisioning, claim protection and reclaim policies, data lifetimes (container layer vs emptyDir vs PVC), StatefulSet ordering,
  rolling updates and per-Pod DNS, LimitRange defaults and bounds, quota admission and FailedCreate recovery, OOM kills and `kubectl top`, …
- **Challenges** (`internal/challenge`): validation is on cluster state, never terminal output; quiz grading.
- **Unlock rules** (`internal/progress`): sequential lessons, challenges after lessons, failed attempts never unlock the next module, coming-soon modules never block.
- **Seed content** (`internal/content`): every guided exercise and every challenge is solved by a reference solution in a fresh lab, and none passes in its initial state.
- **API integration** (`internal/api`, needs Postgres): the whole learner journey, CSRF guard, lab ownership, admin publish flow and audit,
  and the seed upgrade that fills placeholder modules in an existing database.
- **Frontend** (Vitest): terminal completion/history, quiz inputs.
- **End-to-end** (Playwright, needs a running app + admin credentials): register → first lesson in the UI → Pod challenge in the real terminal → pass → refresh → progress saved and next item unlocked. If Playwright's own browser isn't installed, point `PLAYWRIGHT_CHROMIUM_PATH` at a local Chromium.

## Layout

```text
backend/
  cmd/api/              entrypoint (config, migrations, seeding, cleanup, graceful shutdown)
  api/openapi.yaml      API contract (every route in internal/api/server.go)
  migrations/           SQL migrations (embedded, applied at startup)
  internal/
    simulator/          virtual cluster, kubectl parser, YAML apply, reconciliation, lab templates
    challenge/          typed challenge definitions, structured validators, quiz grading, scoring
    content/            lesson format + validation; seed/ holds the course (YAML)
    progress/           pure roadmap/unlock computation
    auth/  store/  platform/  api/
frontend/
  src/pages/            landing, auth, dashboard, roadmap, lesson & challenge workspaces, sandbox, admin
  src/components/       terminal, YAML editor, cluster explorer, lesson renderer, diagrams, quiz
  e2e/                  Playwright journey test
```

## Content

The course seeds all **14 modules (0–13)** in full: 52 lessons and 38 challenges (quizzes, build-it labs,
troubleshooting labs and a capstone that deploys a seven-component microservices system). The full course is seeded
into an empty database. On later starts, a module the database still holds as an empty "coming soon" placeholder
is filled in when a new release ships it (that is how Modules 6–13 reach existing installs); modules an admin has
added content to, marked available or deleted are never touched, so admin edits survive restarts. Admins can create, edit (JSON with live validation), preview,
publish/unpublish, reorder and delete content at `/admin`; every change is written to the audit log.

## Known limitations

- The simulator supports the documented `kubectl` subset plus a `helm` subset (type `help` in any terminal). One
  command advances logical time by about 10 seconds, so probe timings, HPA decisions and rollouts are reproducible; the
  HPA's scale-down window is shortened to about three commands, and load comes only from `kubelab/load-generator` Pods.
- `curl` typed directly in the terminal plays the learner's own machine: it reaches node IPs (NodePorts), LoadBalancer
  IPs and `*.example.com`/`*.kubelab.test`, which the lab's DNS points at the ingress-nginx controller. TLS uses demo
  certificates whose `kubelab-cert` marker stands in for real X.509 data.
- RBAC, Pod Security (`enforce` only; `warn`/`audit` labels are accepted but silent) and NetworkPolicies
  (podSelector, namespaceSelector, ipBlock, ports; no named ports or `endPort`) are enforced. The Gateway API and
  Prometheus/Grafana are taught but not simulated.
- Helm charts come from two built-in repositories (`kubelab`, `ingress-nginx`); `helm create/package/pull` and OCI
  charts are not available.
- Resource usage is modelled per image (nginx about 12Mi, `kubelab/report-worker` about 300Mi and 250m CPU): `kubectl top`
  reports those figures (CPU capped at the limit, as throttling would), and a memory limit below an image's usage gets the
  container OOMKilled. ResourceQuota scopes and scope selectors are not supported.
- Storage behaves like a local cluster (kind/k3s): the default `standard` StorageClass uses the local-path provisioner
  with `WaitForFirstConsumer`, so volumes are node-local, pinned to the node of their first Pod, and only
  ReadWriteOnce/ReadWriteOncePod can be provisioned. Files written with `kubectl exec` (`sh -c "echo … > file"`,
  `touch`, `mkdir`, `rm`) are kept per volume, capped at 200 files of 4 KiB each.
- `LoadBalancer` Services never get an external IP (no cloud provider), as on a local real cluster.
- Rate limits are in-memory per API instance; use a shared store (e.g. Redis) before running several replicas.
- No password reset or email verification yet.
- The JSON editor in the admin is functional but basic; there is no visual lesson builder.
