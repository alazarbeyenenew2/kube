# Kubernetes Interactive Learning Platform — Development Plan

> **Purpose:** Build a hands-on learning environment that teaches Kubernetes from beginner to production operations through guided lessons, interactive visualizations, terminal practice, challenges, hints, and validated progress.
>
> **Primary audience:** Developers and system administrators who understand basic Linux, Docker, and containers but are new to Kubernetes.
>
> **Product principle:** Learners should do the work. The platform explains concepts, gives guided practice, and provides progressive hints, but should not reveal challenge answers immediately.

---

## 1. Product vision

Build a browser-based Kubernetes training platform that feels like an interactive lab rather than a video course or documentation site.

A learner should be able to:

1. Follow a structured learning path.
2. Read a short explanation with diagrams and examples.
3. See how a Kubernetes resource relates to the rest of the cluster.
4. Open a terminal inside the lesson.
5. execute Kubernetes commands in a safe learning environment.
6. Complete a task without copying a full solution.
7. Request hints when stuck.
8. Submit the challenge and receive specific feedback.
9. Review mistakes and retry.
10. Unlock the next lesson after meeting the completion criteria.

### Core learning loop

```mermaid
flowchart TD
    A[Choose learning module] --> B[Read lesson]
    B --> C[Explore visual explanation]
    C --> D[Follow guided practice]
    D --> E[Open interactive terminal]
    E --> F[Complete challenge]
    F --> G{Validation passed?}
    G -- No --> H[Show feedback and optional hint]
    H --> E
    G -- Yes --> I[Show result and award progress]
    I --> J{Module complete?}
    J -- No --> B
    J -- Yes --> K[Unlock next module]
```

---

## 2. Product scope

### MVP — must be implemented

- Responsive learner dashboard.
- Authentication and learner profiles.
- Course roadmap with locked, available, in-progress, and completed states.
- Lesson content with text, diagrams, code examples, and terminal exercises.
- Simulated Kubernetes cluster.
- Interactive terminal that supports a deliberately limited set of `kubectl` commands.
- Guided tasks and challenge tasks.
- Progressive hints.
- Automated challenge validation.
- Lesson and module progress tracking.
- Attempt history and feedback.
- Admin interface to create and manage learning content.
- Seed content for the first Kubernetes learning modules.

### Later versions

- Real Kubernetes lab environments using isolated, short-lived clusters.
- Multiple cluster versions.
- Timed assessments and exam mode.
- Multiplayer challenges or classroom cohorts.
- Certificates and public learner profiles.
- AI tutor that explains errors without giving away challenge solutions.
- Advanced observability labs using Prometheus and Grafana.
- Scenario-based incident response exercises.

**Do not make real cluster provisioning a requirement for MVP.** First build a reliable, safe simulator with deterministic validation. Real cluster labs can be added behind a separate execution adapter later.

---

## 3. Target users and learning assumptions

Assume the learner:

- Knows basic terminal commands.
- Understands what a container is.
- Has used Docker or Docker Compose.
- May not understand Kubernetes architecture yet.
- Needs practical examples, not only definitions.

The content must explain unfamiliar terms before relying on them. Avoid assuming that the learner already understands Pods, Services, controllers, or cluster networking.

---

## 4. Recommended technology stack

Use a modular architecture and keep the command simulator independent from the UI.

| Layer | Recommended technology | Responsibility |
|---|---|---|
| Frontend | React + TypeScript + Vite | Learning interface |
| UI styling | Tailwind CSS | Responsive design system |
| Backend | Go | API, authentication, progress, content |
| Database | PostgreSQL | Users, courses, lessons, challenges, attempts |
| Cache | Redis (optional for MVP) | Sessions, rate limits, ephemeral state |
| Diagrams | Mermaid + custom React diagrams | Architecture and resource flows |
| Terminal UI | xterm.js or a terminal-like React component | Command input/output |
| Simulator | Go package/module | Parse commands and update simulated cluster state |
| Deployment | Docker Compose | Local development and deployment |
| API documentation | OpenAPI / Swagger | API contracts |

### Important implementation rule

The terminal must **not** execute arbitrary operating-system shell commands.

For MVP, commands are parsed by a Kubernetes command simulator. The simulator operates only on an in-memory or persisted virtual cluster state. It must never pass learner input to `os/exec`, a host shell, or an unrestricted container.

---

## 5. System architecture

```mermaid
flowchart TB
    U[Learner browser]
    U --> FE[React learning application]
    FE --> API[Go REST API]

    API --> AUTH[Authentication]
    API --> CONTENT[Course and lesson service]
    API --> PROGRESS[Progress and assessment service]
    API --> LAB[Lab session service]

    AUTH --> DB[(PostgreSQL)]
    CONTENT --> DB
    PROGRESS --> DB
    LAB --> SIM[Kubernetes simulator]
    SIM --> STATE[(Virtual cluster state)]

    ADMIN[Admin dashboard] --> API
```

### Backend modules

Organize the Go backend by responsibility. A suggested structure:

```text
backend/
├── cmd/
│   └── api/
│       └── main.go
├── internal/
│   ├── auth/
│   ├── user/
│   ├── course/
│   ├── lesson/
│   ├── challenge/
│   ├── progress/
│   ├── lab/
│   ├── simulator/
│   │   ├── parser/
│   │   ├── commands/
│   │   ├── resources/
│   │   └── validator/
│   ├── admin/
│   └── platform/
│       ├── config/
│       ├── database/
│       └── http/
├── migrations/
├── api/
│   └── openapi.yaml
└── Dockerfile
```

### Frontend structure

```text
frontend/
├── src/
│   ├── app/
│   ├── components/
│   │   ├── navigation/
│   │   ├── lesson/
│   │   ├── terminal/
│   │   ├── challenge/
│   │   ├── diagrams/
│   │   └── progress/
│   ├── pages/
│   │   ├── dashboard/
│   │   ├── roadmap/
│   │   ├── learning/
│   │   ├── challenge/
│   │   └── admin/
│   ├── features/
│   ├── services/
│   ├── hooks/
│   └── types/
└── package.json
```

---

## 6. Main application screens

### 6.1 Landing page

Purpose: Explain the platform and let visitors start learning.

Include:
- Product introduction.
- Learning path overview.
- Example interactive terminal preview.
- Sign up and sign in.
- Course level and estimated learning time.

### 6.2 Learner dashboard

Show:
- Overall course completion.
- Current learning module.
- Continue learning action.
- Completed modules.
- Challenge success rate.
- Recent attempts.
- Suggested next lesson.

### 6.3 Learning roadmap

Display the full learning path as connected modules.

Each module has a state:
- Locked.
- Available.
- In progress.
- Completed.

Show lesson completion and challenge completion separately. A learner should understand exactly what is required to unlock the next module.

### 6.4 Lesson workspace

Use a three-area desktop layout:

```text
+---------------------------------------------------------------+
| Top navigation: course / module / progress / profile         |
+----------------+---------------------------+------------------+
| Course outline | Lesson content            | Cluster explorer |
|                |                           |                  |
| Module 1       | Explanation               | Nodes            |
|  - Lesson 1    | Diagram                   | Pods             |
|  - Lesson 2    | Example YAML              | Services         |
| Module 2       | Guided instructions       | Events           |
|                |                           |                  |
+----------------+---------------------------+------------------+
| Interactive terminal / challenge panel                      |
+---------------------------------------------------------------+
```

On smaller screens, turn the side panels into tabs or drawers. Do not simply shrink the desktop layout until it becomes unusable.

### 6.5 Challenge workspace

Include:
- Task description.
- Requirements and acceptance criteria.
- Terminal.
- Hint button.
- Reset lab button.
- Submit challenge button.
- Validation results.
- Attempt history.

Do not show the expected final YAML or command sequence before the learner has attempted the challenge.

### 6.6 Admin dashboard

Administrators can:
- Create and edit courses.
- Create modules and lessons.
- Add lesson content and diagrams.
- Create challenges and validation rules.
- Configure hints.
- Preview lessons as a learner.
- Publish, unpublish, and reorder content.
- Review challenge completion statistics.

---

## 7. Kubernetes course roadmap

Build the following course in the order shown. Each module should contain short lessons, guided practice, and at least one assessed challenge.

### Module 0 — Prerequisites and container foundations

**Goal:** Make sure learners understand the concepts Kubernetes builds on.

Lessons:
1. What is a container?
2. Image vs container.
3. Docker vs container runtime.
4. Why container orchestration is needed.
5. What problems does Kubernetes solve?

Practice:
- Inspect a sample container image.
- Identify application ports and environment variables.
- Compare a single container with a multi-service application.

Challenge:
- Given a small application architecture, identify which parts need orchestration and explain why.

Completion:
- Pass the prerequisite quiz and architecture task.

### Module 1 — Kubernetes fundamentals

**Goal:** Understand what Kubernetes is and how a cluster is organized.

Lessons:
1. What is Kubernetes?
2. What is a cluster?
3. Control plane vs worker nodes.
4. API Server.
5. Scheduler.
6. Controller Manager.
7. etcd.
8. Kubelet and container runtime.
9. How `kubectl` communicates with the cluster.

Visual lab:
- Click each cluster component to see its responsibility.
- Trace what happens when a user submits a Deployment.

Challenge:
- Given a cluster diagram with missing labels, identify the components.
- Explain the path from `kubectl apply` to a running Pod.

### Module 2 — Pods

**Goal:** Create, inspect, and troubleshoot Pods.

Lessons:
1. What is a Pod?
2. Why Kubernetes schedules Pods rather than individual containers.
3. Pod lifecycle.
4. Pod YAML structure.
5. Labels and annotations.
6. Container ports and environment variables.
7. Pod logs and inspection.
8. Common Pod errors.

Guided commands:

```bash
kubectl get pods
kubectl describe pod nginx
kubectl logs nginx
kubectl get pods -o wide
kubectl delete pod nginx
```

Challenge:
- Create a Pod named `web` using the `nginx` image.
- Ensure it is Running.
- Expose the expected container port in the Pod specification.
- Verify it with `kubectl get pods` and `kubectl describe pod`.

Validation:
- Pod exists.
- Correct image.
- Correct name.
- Correct container port.
- Pod reaches Running state in the simulator.

### Module 3 — Deployments and ReplicaSets

**Goal:** Manage replicated, resilient application workloads.

Lessons:
1. Why use Deployments?
2. ReplicaSets.
3. Desired state and reconciliation.
4. Replica count.
5. Rolling updates.
6. Rollbacks.
7. Scaling applications.
8. Deployment troubleshooting.

Guided commands:

```bash
kubectl create deployment web --image=nginx
kubectl get deployments
kubectl get replicasets
kubectl scale deployment web --replicas=3
kubectl rollout status deployment/web
kubectl rollout history deployment/web
kubectl rollout undo deployment/web
```

Challenge:
- Create a Deployment named `web` using `nginx`.
- Scale it to three replicas.
- Verify that three Pods are available.
- Update the image to a new version.
- Inspect rollout status.

### Module 4 — Kubernetes Services and networking

**Goal:** Understand how workloads communicate.

Lessons:
1. Why Pod IP addresses are not stable.
2. Service concept.
3. ClusterIP.
4. NodePort.
5. LoadBalancer.
6. Service selectors and labels.
7. DNS-based service discovery.
8. Basic network troubleshooting.

Guided commands:

```bash
kubectl get services
kubectl expose deployment web --port=80 --target-port=80
kubectl describe service web
kubectl get endpoints
```

Challenge:
- Create a Deployment with two replicas.
- Create a ClusterIP Service named `web-service`.
- Configure the selector to match the Pods.
- Verify that the Service selects both Pods.

Visual lab:
- Show traffic flowing from a client to a Service and then to one of its selected Pods.
- Let the learner change labels and observe what happens when the Service no longer matches.

### Module 5 — Configuration and Secrets

**Goal:** Separate application configuration from container images.

Lessons:
1. Environment variables.
2. ConfigMaps.
3. Secrets.
4. Mounting configuration as files.
5. Using configuration in Deployments.
6. Secret handling and security limitations.

Challenge:
- Create a ConfigMap named `app-config`.
- Configure an application Deployment to consume a value from it.
- Create a Secret and reference it as an environment variable.
- Verify the Pod configuration without exposing secret values in terminal output.

### Module 6 — Storage and StatefulSets

**Goal:** Understand persistent data in Kubernetes.

Lessons:
1. Ephemeral container storage.
2. Volumes.
3. PersistentVolumes.
4. PersistentVolumeClaims.
5. StorageClasses.
6. StatefulSets.
7. Stateful application considerations.

Challenge:
- Create a PVC with a requested storage size.
- Attach it to a Pod.
- Verify the volume mount.
- Explain what happens to data when a Pod is replaced.

### Module 7 — Namespaces and resource management

**Goal:** Organize workloads and control resource usage.

Lessons:
1. Namespaces.
2. Resource requests.
3. Resource limits.
4. LimitRanges.
5. ResourceQuotas.
6. CPU and memory troubleshooting.

Challenge:
- Create a namespace named `staging`.
- Deploy an application into it.
- Set CPU and memory requests and limits.
- Verify the configuration.

### Module 8 — Health checks and autoscaling

**Goal:** Improve application reliability and scaling.

Lessons:
1. Liveness probes.
2. Readiness probes.
3. Startup probes.
4. Horizontal Pod Autoscaler.
5. Metrics Server concept.
6. Scaling behavior and resource requests.

Challenge:
- Add readiness and liveness probes to a Deployment.
- Configure an HPA using a supported simulated metrics scenario.
- Explain why a Pod can be Running but not Ready.

### Module 9 — Ingress and external access

**Goal:** Understand how HTTP traffic reaches applications.

Lessons:
1. ClusterIP vs NodePort vs LoadBalancer.
2. Ingress concept.
3. Ingress controller.
4. Host-based routing.
5. Path-based routing.
6. TLS basics.
7. Gateway API overview.

Challenge:
- Deploy two sample applications.
- Configure host-based routing to each application.
- Validate the expected routing rules in the simulator.

### Module 10 — RBAC and security

**Goal:** Apply least privilege and understand Kubernetes security.

Lessons:
1. Authentication vs authorization.
2. ServiceAccounts.
3. Roles and ClusterRoles.
4. RoleBindings and ClusterRoleBindings.
5. Security contexts.
6. Network Policies.
7. Secrets best practices.
8. Image and workload security basics.

Challenge:
- Create a ServiceAccount.
- Create a Role that allows reading Pods in a namespace.
- Bind the Role to the ServiceAccount.
- Validate allowed and denied actions.

### Module 11 — Helm and application deployment

**Goal:** Package and deploy applications consistently.

Lessons:
1. What Helm solves.
2. Charts and templates.
3. Values files.
4. Install and upgrade.
5. Rollback.
6. Release management.

Challenge:
- Inspect a simplified chart.
- Change a value.
- Simulate installation and upgrade.
- Identify the rendered Kubernetes resources.

### Module 12 — Observability and troubleshooting

**Goal:** Diagnose application and cluster problems.

Lessons:
1. Events.
2. Logs.
3. Metrics.
4. `kubectl describe`.
5. Common CrashLoopBackOff causes.
6. ImagePullBackOff.
7. Pending Pods.
8. Service selector errors.
9. Resource pressure.
10. Basic monitoring architecture with Prometheus and Grafana.

Challenge:
- Diagnose a broken Deployment using only the provided terminal and cluster information.
- Identify the root cause.
- Apply a fix.
- Verify recovery.

### Module 13 — Production deployment project

**Goal:** Combine the skills into a realistic microservices deployment.

Scenario:
Deploy a sample Go microservices application with:
- API Gateway.
- Authentication service.
- Transaction service.
- Notification service.
- PostgreSQL.
- Redis.
- RabbitMQ.
- Internal Services.
- External HTTP entry point.
- Configuration and Secrets.
- Resource requests and limits.
- Health checks.
- RBAC.

Final challenge:
- Deploy the application into a clean simulated cluster.
- Make all required workloads healthy.
- Verify internal service discovery.
- Configure external access.
- Diagnose at least one intentionally introduced failure.
- Submit the architecture and explain the deployment.

---

## 8. Interactive Kubernetes simulator

This is the most important MVP engineering component.

### 8.1 Simulator goals

The simulator should behave consistently enough for learners to practice Kubernetes concepts without requiring a real cluster.

It should support:
- A virtual cluster.
- Virtual nodes.
- Pods.
- Deployments.
- ReplicaSets.
- Services.
- ConfigMaps.
- Secrets.
- Namespaces.
- PVCs and simplified storage.
- Events and resource status.
- A controlled set of `kubectl` commands.

### 8.2 Command support

Implement commands incrementally. Do not attempt to emulate the entire Kubernetes CLI.

**Phase 1 commands**

```bash
kubectl get nodes
kubectl get pods
kubectl get pods -A
kubectl get deployments
kubectl get services
kubectl describe pod <name>
kubectl describe deployment <name>
kubectl logs <pod-name>
kubectl create deployment <name> --image=<image>
kubectl scale deployment <name> --replicas=<count>
kubectl delete pod <name>
kubectl delete deployment <name>
kubectl get events
kubectl explain pod
kubectl api-resources
```

**Phase 2 commands**

```bash
kubectl apply -f <filename>
kubectl create -f <filename>
kubectl delete -f <filename>
kubectl expose deployment <name> --port=<port>
kubectl create configmap <name> --from-literal=<key>=<value>
kubectl create secret generic <name> --from-literal=<key>=<value>
kubectl get pods -o wide
kubectl get pods -o yaml
kubectl rollout status deployment/<name>
kubectl rollout history deployment/<name>
kubectl rollout undo deployment/<name>
kubectl set image deployment/<name> <container>=<image>
```

**Phase 3 commands**

Add namespace, storage, RBAC, probes, autoscaling, and Ingress commands as their lessons are implemented.

### 8.3 YAML support

Learners should be able to write YAML in an editor and apply it.

Requirements:
- Syntax highlighting.
- Basic schema validation.
- Useful line-level errors.
- Supported Kubernetes API versions.
- Clear feedback when a field is unsupported.
- No silent acceptance of invalid manifests.

For MVP, support a documented subset of resource schemas. Make it clear that the simulator is educational and not a complete Kubernetes API implementation.

### 8.4 Virtual cluster state

Suggested resource model:

```text
Cluster
├── Nodes[]
├── Namespaces[]
│   ├── Pods[]
│   ├── Deployments[]
│   ├── ReplicaSets[]
│   ├── Services[]
│   ├── ConfigMaps[]
│   ├── Secrets[]
│   ├── PVCs[]
│   ├── ServiceAccounts[]
│   ├── Roles[]
│   └── Events[]
└── ClusterResources[]
```

A resource should have:
- API version.
- Kind.
- Metadata.
- Spec.
- Status.
- Namespace where applicable.
- Creation timestamp.
- Owner references where relevant.

The simulator must distinguish desired state from observed state. For example, a Deployment requesting three replicas should create or reconcile three virtual Pods.

### 8.5 Simulator behavior

Implement a deterministic reconciliation loop:

1. Parse a supported command or YAML manifest.
2. Validate syntax and resource schema.
3. Authorize the operation within the simulated lab context.
4. Update desired resource state.
5. Reconcile dependent resources.
6. Update resource status.
7. Generate events.
8. Return terminal output.
9. Allow challenge validators to inspect the resulting state.

Examples:
- Creating a Deployment creates a ReplicaSet and the requested number of Pods.
- Scaling a Deployment changes its desired replica count and reconciles Pods.
- Deleting a Pod owned by a Deployment causes a replacement Pod to appear.
- A Service selects Pods using its label selector.
- A mismatched selector produces zero selected endpoints.
- A missing image can produce an ImagePullBackOff-like simulated state.
- An invalid or unavailable resource can produce a useful event.

Avoid random failures. Challenges must be reproducible.

### 8.6 Terminal behavior

The terminal should support:
- Command history.
- Arrow-key history navigation.
- Clear screen.
- Copy output.
- Helpful command errors.
- Example command suggestions.
- Reset lab.
- Current namespace indicator.
- Command execution feedback.

Unknown commands should return a helpful message rather than pretending to execute them.

---

## 9. Guided learning and challenge engine

Every lesson should have a consistent structure.

### Lesson structure

```text
1. Learning objectives
2. Short explanation
3. Visual diagram
4. Real-world use case
5. YAML or command example
6. Guided practice
7. Knowledge check
8. Independent challenge
9. Feedback and review
10. Completion criteria
```

### Challenge types

Support these challenge types:

1. **Command challenge:** Execute one or more commands.
2. **YAML challenge:** Create or modify a manifest.
3. **State challenge:** Make the cluster reach a required state.
4. **Troubleshooting challenge:** Find and repair a broken resource.
5. **Architecture challenge:** Connect or label components.
6. **Knowledge check:** Answer multiple-choice or short-answer questions.
7. **Scenario challenge:** Complete several dependent tasks.

### Progressive hints

Each challenge should have at least three hints when practical.

Example:

- Hint 1: Explain the concept involved.
- Hint 2: Point toward the relevant Kubernetes resource or command.
- Hint 3: Show a partial command or a YAML field, but not the full solution.

The learner can request another hint, but hint usage should affect the challenge score rather than block completion.

### Validation design

Never validate a challenge only by searching terminal output for a string.

Use structured validation rules against virtual cluster state.

Example challenge definition:

```json
{
  "id": "create-three-web-replicas",
  "title": "Run three web replicas",
  "lab_template": "deployment-basics",
  "initial_state": "empty",
  "requirements": [
    {
      "type": "deployment_exists",
      "name": "web"
    },
    {
      "type": "deployment_image",
      "name": "web",
      "image": "nginx"
    },
    {
      "type": "deployment_replicas",
      "name": "web",
      "expected": 3
    },
    {
      "type": "available_replicas",
      "name": "web",
      "expected": 3
    }
  ],
  "hints": [
    "A Deployment manages a desired number of application replicas.",
    "Start by creating a Deployment, then change its replica count.",
    "Use kubectl scale deployment with the --replicas flag."
  ],
  "passing_score": 80
}
```

The example above is a conceptual content format. Implement typed backend models and validate incoming challenge definitions before publishing them.

### Scoring

Suggested score:
- Correct final state: 70 points.
- Efficient and valid approach: 10 points.
- No hints used: up to 10 points.
- First-attempt bonus: 10 points.

A learner must still be able to complete a challenge and unlock learning content even if hints were used. Do not make hint usage a permanent penalty to course progress.

---

## 10. Learning progression and unlock rules

Use explicit progression rules.

Suggested rules:
- A lesson is complete when required content and its knowledge check are completed.
- A challenge is passed when its structured validator returns a passing result.
- A module is complete when all required lessons and its final challenge are complete.
- The next module unlocks when the previous module is complete.
- Optional exercises do not block course progression.
- Learners can revisit completed content at any time.

Track:
- First started timestamp.
- Last activity timestamp.
- Lesson completion.
- Challenge attempts.
- Best score.
- Hint count.
- Time spent (approximate).
- Module completion.
- Current learning streak (optional).

Do not punish learners for retries. Show improvement over time.

---

## 11. Database design

Use PostgreSQL migrations. Suggested core tables:

### Identity

- `users`
- `user_sessions` (if using server-managed sessions)
- `roles`

### Course content

- `courses`
- `modules`
- `lessons`
- `lesson_sections`
- `challenges`
- `challenge_hints`
- `challenge_validators`
- `quizzes`
- `quiz_questions`
- `quiz_options`

### Learning progress

- `user_course_progress`
- `user_lesson_progress`
- `challenge_attempts`
- `challenge_attempt_results`
- `user_achievements` (optional)

### Lab state

- `lab_sessions`
- `lab_cluster_snapshots`
- `lab_command_history` (with retention limits)

Use stable IDs and ordering fields. Add indexes for user progress lookups, published content, and active lab sessions.

Do not store passwords in plain text. Use a secure password hashing algorithm or a trusted authentication provider.

---

## 12. API design

Use versioned REST endpoints. Example API surface:

### Authentication

```text
POST /api/v1/auth/register
POST /api/v1/auth/login
POST /api/v1/auth/logout
GET  /api/v1/me
```

### Learning content

```text
GET  /api/v1/courses
GET  /api/v1/courses/{courseID}
GET  /api/v1/modules/{moduleID}
GET  /api/v1/lessons/{lessonID}
GET  /api/v1/challenges/{challengeID}
```

### Progress

```text
GET  /api/v1/me/progress
GET  /api/v1/me/roadmap
POST /api/v1/lessons/{lessonID}/complete
GET  /api/v1/me/attempts
```

### Lab

```text
POST /api/v1/labs
GET  /api/v1/labs/{labID}
POST /api/v1/labs/{labID}/commands
POST /api/v1/labs/{labID}/apply
POST /api/v1/labs/{labID}/reset
GET  /api/v1/labs/{labID}/resources
GET  /api/v1/labs/{labID}/events
```

### Challenge

```text
POST /api/v1/challenges/{challengeID}/start
POST /api/v1/challenges/{challengeID}/submit
GET  /api/v1/challenges/{challengeID}/attempts
POST /api/v1/challenges/{challengeID}/hint
```

### Admin

```text
POST   /api/v1/admin/courses
PATCH  /api/v1/admin/courses/{courseID}
POST   /api/v1/admin/modules
POST   /api/v1/admin/lessons
POST   /api/v1/admin/challenges
POST   /api/v1/admin/content/{contentID}/publish
GET    /api/v1/admin/analytics
```

The exact routes can be adjusted during implementation. Keep API contracts documented in OpenAPI.

---

## 13. UI/UX design direction

### Visual identity

Create a modern technical learning environment inspired by developer tools and cloud infrastructure dashboards.

Desired feeling:
- Professional.
- Dark-first.
- Clear and readable.
- Technical without being visually noisy.
- Motivating without looking like a children's game.

### Design system

- Dark navy/charcoal application background.
- High-contrast text.
- One primary accent color.
- Green for passed checks.
- Amber for warnings and hints.
- Red for errors.
- Consistent spacing and typography.
- Rounded but restrained cards.
- Monospace font for commands, YAML, and terminal output.

### Key UI components

- Course roadmap.
- Module progress indicator.
- Lesson content renderer.
- Resource architecture diagram.
- YAML editor.
- Interactive terminal.
- Terminal output panel.
- Challenge instructions.
- Progressive hint drawer.
- Validation checklist.
- Success and retry states.
- Lab resource explorer.
- Event timeline.
- Attempt history.

### UX rules

- Keep the active learning task visible while using the terminal.
- Do not force a learner to navigate away from a challenge to read a hint.
- Make terminal errors understandable.
- Clearly distinguish a simulated cluster from a real cluster.
- Confirm destructive lab reset actions.
- Preserve progress when the browser is refreshed.
- Make the interface usable on a laptop and tablet.

---

## 14. Admin content format

Store lesson content in a structured format, not hardcoded React components.

Suggested lesson structure:

```json
{
  "title": "Understanding Pods",
  "slug": "understanding-pods",
  "objectives": [
    "Explain what a Pod is",
    "Inspect Pods using kubectl"
  ],
  "sections": [
    {
      "type": "markdown",
      "title": "What is a Pod?",
      "content": "A Pod is the smallest deployable unit in Kubernetes."
    },
    {
      "type": "diagram",
      "diagram_type": "mermaid",
      "content": "flowchart TD\nA[Pod] --> B[Container]"
    },
    {
      "type": "code",
      "language": "yaml",
      "content": "apiVersion: v1\nkind: Pod\n..."
    },
    {
      "type": "terminal_exercise",
      "instructions": "Inspect the existing Pod."
    }
  ]
}
```

Validate all admin-created content before publishing. Sanitize rendered Markdown and never execute arbitrary HTML or JavaScript from lesson content.

---

## 15. Development phases and deliverables

Implement in small, testable phases. Do not build all modules and the full simulator at once.

### Phase 1 — Project foundation

Tasks:
- Create repository structure.
- Initialize React + TypeScript frontend.
- Initialize Go backend.
- Configure PostgreSQL.
- Add Docker Compose for local development.
- Add environment configuration.
- Add health endpoints.
- Add structured logging.
- Add database migrations.
- Add OpenAPI generation or maintained API specification.
- Configure linting and tests.

Deliverable:
- Frontend and backend run locally.
- Database connection works.
- Health check passes.
- Development instructions are documented.

### Phase 2 — Authentication and course content

Tasks:
- Implement registration and login.
- Implement user profile.
- Create course, module, lesson, and challenge models.
- Add seed data for Modules 0–3.
- Implement learner course roadmap.
- Implement lesson content rendering.
- Implement admin content CRUD.

Deliverable:
- A user can register, browse the roadmap, open lessons, and an admin can manage content.

### Phase 3 — Learning workspace UI

Tasks:
- Build lesson workspace.
- Build responsive navigation.
- Build resource explorer panel.
- Build terminal UI.
- Build challenge panel.
- Build progressive hint UI.
- Add loading, empty, success, and error states.

Deliverable:
- Complete frontend learning experience using a temporary mocked lab API.

### Phase 4 — Kubernetes simulator foundation

Tasks:
- Define virtual cluster and resource models.
- Implement namespaces and nodes.
- Implement Pod creation, listing, inspection, and deletion.
- Implement basic command parser.
- Implement terminal output formatting.
- Implement lab reset.
- Add simulator unit tests.

Deliverable:
- Learner can create, inspect, and delete Pods in a virtual cluster.

### Phase 5 — Deployments and Services

Tasks:
- Implement Deployment and ReplicaSet behavior.
- Implement replica reconciliation.
- Implement scaling.
- Implement Service selectors and endpoints.
- Implement resource inspection.
- Add simulated events.
- Add command and YAML support for these resources.

Deliverable:
- Learner can complete Pod, Deployment, scaling, and Service challenges.

### Phase 6 — Challenge and validation engine

Tasks:
- Implement typed challenge definitions.
- Implement structured validators.
- Implement attempts and scoring.
- Implement progressive hints.
- Implement retry and reset behavior.
- Implement completion and unlock rules.
- Add challenge analytics.

Deliverable:
- Challenges are validated against virtual cluster state, not merely command output.

### Phase 7 — Configuration and storage

Tasks:
- Implement ConfigMaps and Secrets.
- Implement environment and volume references.
- Implement simplified PVC and PV behavior.
- Add corresponding lesson content and challenges.

Deliverable:
- Learners can complete configuration and basic storage exercises.

### Phase 8 — Security, networking, and advanced resources

Tasks:
- Implement namespaces and resource quotas.
- Implement probes and simulated readiness.
- Implement simplified Ingress routing.
- Implement ServiceAccounts and RBAC validation.
- Add network policy concepts and supported scenarios.
- Add corresponding lessons and challenges.

Deliverable:
- Intermediate and advanced modules can be completed in the simulator.

### Phase 9 — Production project and polish

Tasks:
- Add final microservices scenario.
- Add intentionally broken scenarios for troubleshooting.
- Add learner analytics.
- Add accessibility improvements.
- Add performance tests.
- Add security review.
- Add backup and deployment documentation.
- Test the full learning path from registration to final project.

Deliverable:
- A complete MVP learning platform ready for a controlled release.

### Phase 10 — Optional real-cluster labs

Only start after the simulator MVP is stable.

Possible approach:
- Provision isolated, short-lived Kubernetes clusters.
- Use a dedicated worker or cluster per learner/session.
- Enforce CPU, memory, storage, and time limits.
- Use network isolation and restricted credentials.
- Destroy environments automatically after expiry.
- Never share a privileged cluster-admin credential with learners.
- Audit lab operations.
- Add explicit user consent before switching from simulation to a real cluster.

---

## 16. Testing strategy

### Backend tests

- Unit tests for command parsing.
- Unit tests for resource validation.
- Unit tests for reconciliation.
- Unit tests for challenge validators.
- Unit tests for scoring and unlock rules.
- API integration tests.
- Database migration tests.
- Authorization tests.

### Frontend tests

- Component tests for terminal and challenge panel.
- Lesson rendering tests.
- Roadmap state tests.
- Responsive layout tests.
- Authentication flow tests.
- Accessibility checks.

### End-to-end tests

At minimum, automate this flow:

1. Register a learner.
2. Open the Kubernetes course.
3. Complete the first lesson.
4. Start a lab.
5. Create a Pod using the terminal.
6. Submit the challenge.
7. Receive a passing result.
8. Confirm progress is saved.
9. Refresh the browser.
10. Confirm the next lesson is unlocked.

### Simulator correctness tests

Test:
- Deployment with three replicas creates three Pods.
- Scaling from three to one removes excess Pods.
- Deleting an owned Pod causes replacement.
- A Service selects only matching Pods.
- A missing image produces a simulated pull error.
- Invalid YAML returns a useful validation error.
- Reset returns the lab to its initial state.
- A failed challenge does not accidentally unlock the next module.

---

## 17. Security and reliability requirements

- Never execute learner commands on the host.
- Never use unrestricted `os/exec` for terminal input.
- Never expose database credentials or secret values in logs.
- Enforce ownership checks for every user lab and progress record.
- Validate all YAML and JSON payloads.
- Rate-limit authentication, terminal, and challenge endpoints.
- Limit command length and output size.
- Limit lab state size and command history retention.
- Enforce lab session expiration.
- Protect admin routes with role-based authorization.
- Sanitize Markdown and validate diagrams.
- Use parameterized database queries.
- Keep secrets in environment configuration or a proper secret manager.
- Add audit events for administrative changes.

---

## 18. MVP acceptance criteria

The MVP is considered complete only when all the following are true:

- [ ] A learner can register and log in.
- [ ] A learner can see the complete Kubernetes roadmap.
- [ ] Lessons display text, diagrams, YAML, and commands correctly.
- [ ] The terminal supports the documented MVP command subset.
- [ ] The terminal never executes arbitrary host commands.
- [ ] The simulator maintains consistent virtual cluster state.
- [ ] A learner can create and inspect Pods.
- [ ] A learner can create and scale Deployments.
- [ ] A learner can create and inspect Services.
- [ ] YAML manifests can be edited and applied.
- [ ] Challenges validate actual virtual cluster state.
- [ ] Hints are progressive and optional.
- [ ] Failed challenges provide useful feedback.
- [ ] Passing challenges save attempts and progress.
- [ ] Module unlock rules work correctly.
- [ ] Progress persists after logout and login.
- [ ] Admins can create and publish lessons and challenges.
- [ ] The application runs using documented Docker Compose instructions.
- [ ] Automated tests cover the core learner journey.

---

## 19. Instructions for the AI coding agent

Follow these instructions throughout implementation.

### Before coding

1. Inspect the existing repository. Do not overwrite working code.
2. Identify the current stack and reuse it when appropriate.
3. Create a technical implementation plan and task checklist.
4. Define API contracts and database models before implementing dependent frontend features.
5. Document assumptions and any deviations from this plan.

### During coding

1. Work phase by phase in the order specified.
2. Keep the application runnable after each phase.
3. Implement real functionality; do not leave buttons or controls as visual placeholders.
4. Write tests for simulator behavior and challenge validation.
5. Use migrations for database changes.
6. Keep frontend and backend contracts synchronized.
7. Use seed content so the learning experience can be tested immediately.
8. Keep the simulator isolated from the operating system.
9. Avoid implementing unsupported Kubernetes behavior as if it were real.
10. Update the task checklist and developer documentation as work is completed.

### Content quality

1. Explain each Kubernetes concept in plain language.
2. Include a practical use case for every important resource.
3. Give learners a working example before an independent challenge.
4. Make challenges specific and objectively testable.
5. Make hints useful without exposing the complete answer.
6. Include common mistakes and troubleshooting notes.
7. Use correct Kubernetes terminology and valid example manifests.
8. Clearly label simulator limitations.

### Completion reporting

At the end of each phase, report:
- Features completed.
- Files and modules created or changed.
- Database migrations added.
- API endpoints added.
- Tests executed and their results.
- Known limitations.
- Remaining tasks.
- Exact commands to run the application.

Do not claim a phase is complete if its acceptance criteria or tests are failing.

---

## 20. First implementation sprint

Start with a thin, end-to-end vertical slice rather than building every screen first.

### Sprint tasks

1. Initialize the frontend and Go backend.
2. Configure PostgreSQL and Docker Compose.
3. Implement registration and login.
4. Seed one course, one module, and one Pod lesson.
5. Build the dashboard and lesson workspace.
6. Build the terminal interface.
7. Implement a virtual cluster with one node.
8. Implement `kubectl get nodes`.
9. Implement `kubectl get pods`.
10. Implement `kubectl run` or a supported Pod creation command.
11. Implement `kubectl describe pod`.
12. Create a challenge requiring a learner to create a Pod named `web`.
13. Validate the Pod's name, image, and running state.
14. Add three progressive hints.
15. Save the attempt and unlock the next lesson after passing.
16. Write and run the end-to-end test.

### Sprint acceptance test

A new learner must be able to sign in, read the Pod lesson, open the terminal, create the requested Pod, submit the challenge, receive validation feedback, and see their learning progress saved.

**Do not start the full course content expansion until this complete learning loop works.**

---

## 21. Final product definition

The finished product should feel like a personal Kubernetes lab instructor:

- It teaches concepts in a structured order.
- It demonstrates how Kubernetes resources work.
- It gives the learner a safe place to practice.
- It introduces realistic errors.
- It guides without immediately giving away solutions.
- It checks whether the learner actually understands the task.
- It tracks progress and gradually increases difficulty.

The most important success metric is not the number of lessons published. It is whether a learner can independently deploy, inspect, scale, expose, secure, and troubleshoot a Kubernetes application after completing the learning path.
