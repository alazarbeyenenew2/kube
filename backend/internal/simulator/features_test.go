package simulator

import (
	"strings"
	"testing"
)

func mustRun(t *testing.T, c *Cluster, cmds ...string) string {
	t.Helper()
	out := ""
	for _, cmd := range cmds {
		r := c.Execute(cmd)
		if r.Error {
			t.Fatalf("%s: %s", cmd, r.Output)
		}
		out = r.Output
	}
	return out
}

func mustFail(t *testing.T, c *Cluster, cmd, want string) string {
	t.Helper()
	r := c.Execute(cmd)
	if !r.Error {
		t.Fatalf("%s: expected an error, got %s", cmd, r.Output)
	}
	if want != "" && !strings.Contains(r.Output, want) {
		t.Fatalf("%s: error %q does not mention %q", cmd, r.Output, want)
	}
	return r.Output
}

func apply(t *testing.T, c *Cluster, name, yaml string) {
	t.Helper()
	if err := c.SaveFile(name, yaml); err != nil {
		t.Fatal(err)
	}
	mustRun(t, c, "kubectl apply -f "+name)
}

func firstPod(c *Cluster, prefix string) *Pod {
	for _, p := range c.PodsIn("") {
		if strings.HasPrefix(p.Metadata.Name, prefix) {
			return p
		}
	}
	return nil
}

const livenessPod = `apiVersion: v1
kind: Pod
metadata:
  name: liveness
spec:
  containers:
    - name: app
      image: busybox
      args: ["sh", "-c", "touch /tmp/healthy && sleep 3600"]
      livenessProbe:
        exec:
          command: ["cat", "/tmp/healthy"]
        periodSeconds: 5
`

func TestExecLivenessRestartsContainer(t *testing.T) {
	c := NewCluster()
	apply(t, c, "p.yaml", livenessPod)
	c.Settle()
	p := c.Pod("default", "liveness")
	if !p.Status.Ready || podRestarts(p) != 0 {
		t.Fatalf("expected a healthy pod, got %s restarts=%d", PodDisplayStatus(p), podRestarts(p))
	}
	mustRun(t, c, "kubectl exec liveness -- rm /tmp/healthy")
	c.Settle()
	p = c.Pod("default", "liveness")
	if podRestarts(p) != 1 || !p.Status.Ready {
		t.Fatalf("expected exactly one restart and a ready pod, got restarts=%d status=%s", podRestarts(p), PodDisplayStatus(p))
	}
	if out := mustRun(t, c, "kubectl describe pod liveness"); !strings.Contains(out, "failed liveness probe, will be restarted") {
		t.Fatalf("describe lacks the Killing event:\n%s", out)
	}
}

const slowDeploy = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: slow
spec:
  replicas: 1
  selector:
    matchLabels: {app: slow}
  template:
    metadata:
      labels: {app: slow}
    spec:
      containers:
        - name: api
          image: kubelab/slow-api:1.0
          livenessProbe:
            httpGet: {path: /healthz, port: 8080}
`

func TestSlowStartNeedsStartupProbe(t *testing.T) {
	c := NewCluster()
	apply(t, c, "slow.yaml", slowDeploy)
	c.Settle()
	p := firstPod(c, "slow-")
	if PodDisplayStatus(p) != "CrashLoopBackOff" {
		t.Fatalf("liveness should kill the slow app before it starts, got %s", PodDisplayStatus(p))
	}
	fixed := strings.Replace(slowDeploy, "          livenessProbe:", "          startupProbe:\n            httpGet: {path: /healthz, port: 8080}\n            failureThreshold: 12\n            periodSeconds: 10\n          livenessProbe:", 1)
	apply(t, c, "slow.yaml", fixed)
	c.Settle()
	d := c.Deployment("default", "slow")
	if d.Status.AvailableReplicas != 1 || c.rolloutInProgress(d) {
		t.Fatalf("startup probe should protect the slow start: available=%d", d.Status.AvailableReplicas)
	}
}

func TestReadinessFollowsDependency(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create deployment orders --image=kubelab/orders-api:1.0")
	apply(t, c, "probe.yaml", `apiVersion: apps/v1
kind: Deployment
metadata:
  name: orders
spec:
  replicas: 1
  selector:
    matchLabels: {app: orders}
  template:
    metadata:
      labels: {app: orders}
    spec:
      containers:
        - name: orders-api
          image: kubelab/orders-api:1.0
          readinessProbe:
            httpGet: {path: /ready, port: 8080}
          livenessProbe:
            httpGet: {path: /healthz, port: 8080}
`)
	c.Settle()
	p := firstPod(c, "orders-")
	if p.Status.Ready || PodDisplayStatus(p) != "Running" {
		t.Fatalf("expected Running but not Ready, got %s ready=%v", PodDisplayStatus(p), p.Status.Ready)
	}
	mustRun(t, c, "kubectl create deployment orders-db --image=postgres:16", "kubectl set env deployment/orders-db POSTGRES_PASSWORD=x", "kubectl expose deployment orders-db --port=5432")
	c.Settle()
	p = firstPod(c, "orders-")
	for _, x := range c.PodsIn("default") {
		if strings.HasPrefix(x.Metadata.Name, "orders-") && !strings.HasPrefix(x.Metadata.Name, "orders-db") {
			p = x
		}
	}
	if !p.Status.Ready || podRestarts(p) != 0 {
		t.Fatalf("expected ready once the database is up, got ready=%v restarts=%d", p.Status.Ready, podRestarts(p))
	}
}

func TestHPAScalesWithLoad(t *testing.T) {
	c := NewCluster()
	mustRun(t, c,
		"kubectl create deployment web --image=nginx --replicas=2",
		"kubectl set resources deployment/web --requests=cpu=100m",
		"kubectl expose deployment web --port=80",
		"kubectl autoscale deployment web --min=2 --max=8 --cpu-percent=50")
	c.Settle()
	if d := c.Deployment("default", "web"); d.Spec.Replicas != 2 {
		t.Fatalf("idle: expected 2 replicas, got %d", d.Spec.Replicas)
	}
	mustRun(t, c, "kubectl run load --image=kubelab/load-generator -- http://web")
	c.Settle()
	c.Settle()
	d := c.Deployment("default", "web")
	if d.Spec.Replicas != 8 {
		t.Fatalf("under load: expected 8 replicas, got %d (%s)", d.Spec.Replicas, mustRun(t, c, "kubectl get hpa"))
	}
	if out := mustRun(t, c, "kubectl get hpa"); !strings.Contains(out, "cpu: ") || !strings.Contains(out, "/50%") {
		t.Fatalf("unexpected hpa output:\n%s", out)
	}
	mustRun(t, c, "kubectl delete pod load")
	c.Settle()
	c.Settle()
	if d := c.Deployment("default", "web"); d.Spec.Replicas != 2 {
		t.Fatalf("after load: expected 2 replicas, got %d", d.Spec.Replicas)
	}
}

func TestHPANeedsRequests(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create deployment web --image=nginx", "kubectl autoscale deployment web --max=5 --cpu-percent=50")
	c.Settle()
	out := mustRun(t, c, "kubectl describe hpa web")
	if !strings.Contains(out, "missing request for cpu") || !strings.Contains(mustRun(t, c, "kubectl get hpa"), "<unknown>") {
		t.Fatalf("expected a missing-request condition:\n%s", out)
	}
}

const ingressController = `apiVersion: v1
kind: Namespace
metadata:
  name: ingress-nginx
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ingress-nginx-controller
  namespace: ingress-nginx
spec:
  replicas: 1
  selector:
    matchLabels: {app.kubernetes.io/name: ingress-nginx}
  template:
    metadata:
      labels: {app.kubernetes.io/name: ingress-nginx}
    spec:
      containers:
        - name: controller
          image: registry.k8s.io/ingress-nginx/controller:v1.11.2
---
apiVersion: v1
kind: Service
metadata:
  name: ingress-nginx-controller
  namespace: ingress-nginx
spec:
  type: LoadBalancer
  selector: {app.kubernetes.io/name: ingress-nginx}
  ports:
    - {name: http, port: 80}
    - {name: https, port: 443}
---
apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata:
  name: nginx
spec:
  controller: k8s.io/ingress-nginx
`

func TestIngressRouting(t *testing.T) {
	c := NewCluster()
	mustRun(t, c,
		"kubectl create deployment web --image=kubelab/web-frontend:1.0",
		"kubectl expose deployment web --port=80 --target-port=3000",
		"kubectl create deployment api --image=kubelab/hello-api:1.0",
		"kubectl set env deployment/api APP_MODE=production",
		"kubectl expose deployment api --port=80 --target-port=8080",
		`kubectl create ingress shop --class=nginx --rule=shop.example.com/api*=api:80 --rule=shop.example.com/*=web:80`)
	c.Settle()
	if out := mustRun(t, c, "kubectl get ingress shop"); strings.Contains(out, "203.0.113") {
		t.Fatalf("no controller yet, but the ingress has an address:\n%s", out)
	}
	mustFail(t, c, "curl http://shop.example.com/", "Could not resolve host")
	apply(t, c, "ingress-nginx.yaml", ingressController)
	c.Settle()
	if out := mustRun(t, c, "kubectl get ingress shop"); !strings.Contains(out, "203.0.113") {
		t.Fatalf("the ingress should have the controller's address:\n%s", out)
	}
	if out := mustRun(t, c, "curl http://shop.example.com/api/orders"); !strings.Contains(out, `"path":"/api/orders"`) {
		t.Fatalf("/api should reach the API: %s", out)
	}
	if out := mustRun(t, c, "curl http://shop.example.com/"); !strings.Contains(out, "Kubelab Shop") {
		t.Fatalf("/ should reach the frontend: %s", out)
	}
	if out := mustRun(t, c, "curl http://other.example.com/"); !strings.Contains(out, "404 Not Found") {
		t.Fatalf("unknown host should 404: %s", out)
	}
	// Inside the cluster with a Host header.
	mustRun(t, c, "kubectl run client --image=busybox -- sleep 3600")
	c.Settle()
	if out := mustRun(t, c, `kubectl exec client -- wget -qO- --header="Host: shop.example.com" http://ingress-nginx-controller.ingress-nginx/api`); !strings.Contains(out, "hello from kubelab") {
		t.Fatalf("in-cluster request through the controller: %s", out)
	}
	// TLS.
	c.Files["tls.crt"] = "-----BEGIN CERTIFICATE-----\nkubelab-cert CN=shop.example.com SAN=shop.example.com ISSUER=KubeLab Lab CA\n-----END CERTIFICATE-----\n"
	c.Files["tls.key"] = "-----BEGIN PRIVATE KEY-----\nkubelab-demo-key\n-----END PRIVATE KEY-----\n"
	mustFail(t, c, "curl https://shop.example.com/", "self-signed")
	mustRun(t, c, "kubectl create secret tls shop-tls --cert=tls.crt --key=tls.key")
	mustRun(t, c, "kubectl delete ingress shop", `kubectl create ingress shop --class=nginx --rule=shop.example.com/api*=api:80,tls=shop-tls --rule=shop.example.com/*=web:80`)
	c.Settle()
	if out := mustRun(t, c, "curl -v https://shop.example.com/"); !strings.Contains(out, "subject: CN=shop.example.com") || !strings.Contains(out, "Kubelab Shop") {
		t.Fatalf("https: %s", out)
	}
	if out := mustRun(t, c, "curl -i http://shop.example.com/"); !strings.Contains(out, "308 Permanent Redirect") {
		t.Fatalf("http with TLS configured should redirect: %s", out)
	}
}

func TestNodePortAndLoadBalancerFromOutside(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create deployment web --image=nginx", "kubectl expose deployment web --port=80 --type=NodePort")
	c.Settle()
	s := c.Service("default", "web")
	if out := mustRun(t, c, "curl http://172.18.0.3:"+itoa(s.Spec.Ports[0].NodePort)); !strings.Contains(out, "Welcome to nginx") {
		t.Fatalf("nodeport: %s", out)
	}
	mustFail(t, c, "curl http://"+s.Spec.ClusterIP, "only reachable from inside the cluster")
}

func TestRBAC(t *testing.T) {
	c := NewCluster()
	mustRun(t, c,
		"kubectl create namespace dev",
		"kubectl create serviceaccount reader -n dev",
		"kubectl create role pod-reader -n dev --verb=get,list,watch --resource=pods",
		"kubectl create rolebinding read-pods -n dev --role=pod-reader --serviceaccount=dev:reader")
	if out := mustRun(t, c, "kubectl auth can-i list pods -n dev --as=system:serviceaccount:dev:reader"); out != "yes" {
		t.Fatalf("can-i list pods: %s", out)
	}
	if out := mustRun(t, c, "kubectl auth can-i delete pods -n dev --as=system:serviceaccount:dev:reader"); out != "no" {
		t.Fatalf("can-i delete pods: %s", out)
	}
	if out := mustRun(t, c, "kubectl auth can-i list pods -n default --as=system:serviceaccount:dev:reader"); out != "no" {
		t.Fatalf("other namespace: %s", out)
	}
	mustRun(t, c, "kubectl get pods -n dev --as=system:serviceaccount:dev:reader")
	mustFail(t, c, "kubectl get secrets -n dev --as=system:serviceaccount:dev:reader", `cannot list resource "secrets"`)
	mustFail(t, c, "kubectl create deployment x --image=nginx -n dev --as=system:serviceaccount:dev:reader", "forbidden")
	// kubectl inside a Pod uses the Pod's ServiceAccount.
	apply(t, c, "kc.yaml", `apiVersion: v1
kind: Pod
metadata:
  name: tool
  namespace: dev
spec:
  serviceAccountName: reader
  containers:
    - name: kubectl
      image: bitnami/kubectl
      command: ["sleep", "3600"]
`)
	c.Settle()
	mustRun(t, c, "kubectl exec tool -n dev -- kubectl get pods")
	mustFail(t, c, "kubectl exec tool -n dev -- kubectl delete pod tool", `cannot delete resource "pods"`)
	mustFail(t, c, `kubectl run x -n dev --image=nginx --overrides={} `, "")
}

func TestServiceAccountMustExist(t *testing.T) {
	c := NewCluster()
	apply(t, c, "d.yaml", `apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  selector:
    matchLabels: {app: app}
  template:
    metadata:
      labels: {app: app}
    spec:
      serviceAccountName: ghost
      containers:
        - name: app
          image: nginx
`)
	c.Settle()
	if out := mustRun(t, c, "kubectl describe rs"); !strings.Contains(out, `serviceaccount "ghost" not found`) {
		t.Fatalf("expected FailedCreate for the missing ServiceAccount:\n%s", out)
	}
}

func TestPodSecurityAndRunAsNonRoot(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create namespace secure", "kubectl label namespace secure pod-security.kubernetes.io/enforce=restricted")
	mustFail(t, c, "kubectl run web -n secure --image=nginx", `violates PodSecurity "restricted:latest"`)
	apply(t, c, "ok.yaml", `apiVersion: v1
kind: Pod
metadata:
  name: web
  namespace: secure
spec:
  securityContext:
    runAsNonRoot: true
    seccompProfile:
      type: RuntimeDefault
  containers:
    - name: web
      image: nginxinc/nginx-unprivileged:1.27
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        capabilities:
          drop: ["ALL"]
      volumeMounts:
        - {name: tmp, mountPath: /tmp}
  volumes:
    - name: tmp
      emptyDir: {}
`)
	c.Settle()
	p := c.Pod("secure", "web")
	if !p.Status.Ready {
		t.Fatalf("restricted pod should run: %s %s", PodDisplayStatus(p), p.Status.ContainerStatuses[0].Message)
	}
	if out := mustRun(t, c, "kubectl exec web -n secure -- id"); !strings.HasPrefix(out, "uid=101") {
		t.Fatalf("id: %s", out)
	}
	mustFail(t, c, `kubectl exec web -n secure -- sh -c "echo x > /etc/x"`, "Read-only file system")
	// runAsNonRoot with a root image.
	apply(t, c, "root.yaml", `apiVersion: v1
kind: Pod
metadata:
  name: rooty
spec:
  securityContext:
    runAsNonRoot: true
  containers:
    - name: web
      image: nginx
`)
	c.Settle()
	if st := PodDisplayStatus(c.Pod("default", "rooty")); st != "CreateContainerConfigError" {
		t.Fatalf("expected CreateContainerConfigError, got %s", st)
	}
}

func TestNetworkPolicy(t *testing.T) {
	c := NewCluster()
	mustRun(t, c,
		"kubectl create deployment db --image=redis",
		"kubectl expose deployment db --port=6379",
		"kubectl create deployment web --image=nginx",
		"kubectl expose deployment web --port=80",
		"kubectl run client --image=busybox --labels=role=client -- sleep 3600",
		"kubectl run api --image=busybox --labels=app=api -- sleep 3600")
	c.Settle()
	mustRun(t, c, "kubectl exec client -- wget -qO- http://web")
	apply(t, c, "deny.yaml", `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: web-allow-api
spec:
  podSelector:
    matchLabels: {app: web}
  ingress:
    - from:
        - podSelector:
            matchLabels: {app: api}
      ports:
        - port: 80
`)
	mustFail(t, c, "kubectl exec client -- wget -qO- -T 2 http://web", "dropped")
	mustRun(t, c, "kubectl exec api -- wget -qO- http://web")
	// Egress lockdown breaks DNS unless port 53 is allowed.
	apply(t, c, "egress.yaml", `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: api-egress
spec:
  podSelector:
    matchLabels: {app: api}
  policyTypes: [Egress]
  egress:
    - to:
        - podSelector:
            matchLabels: {app: web}
`)
	mustFail(t, c, "kubectl exec api -- wget -qO- http://web", "Could not resolve host")
	apply(t, c, "egress.yaml", `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: api-egress
spec:
  podSelector:
    matchLabels: {app: api}
  policyTypes: [Egress]
  egress:
    - to:
        - podSelector:
            matchLabels: {app: web}
    - to:
        - namespaceSelector: {}
      ports:
        - {port: 53, protocol: UDP}
`)
	mustRun(t, c, "kubectl exec api -- wget -qO- http://web")
}

func TestHelmLifecycle(t *testing.T) {
	c := NewCluster()
	mustFail(t, c, "helm install shop kubelab/webapp", "repo kubelab not found")
	mustRun(t, c, "helm repo add kubelab https://charts.kubelab.test")
	if out := mustRun(t, c, "helm search repo kubelab"); !strings.Contains(out, "kubelab/webapp") || !strings.Contains(out, "0.2.0") {
		t.Fatalf("search: %s", out)
	}
	out := mustRun(t, c, "helm template shop kubelab/webapp --set replicaCount=3")
	if !strings.Contains(out, "replicas: 3") || !strings.Contains(out, "name: shop-webapp") || !strings.Contains(out, "# Source: webapp/templates/service.yaml") {
		t.Fatalf("template:\n%s", out)
	}
	mustRun(t, c, "helm install shop kubelab/webapp --version 0.1.0")
	c.Settle()
	d := c.Deployment("default", "shop-webapp")
	if d == nil || d.Spec.Template.Spec.Containers[0].Image != "nginx:1.26" || d.Status.AvailableReplicas != 2 {
		t.Fatalf("install: %+v", d)
	}
	if d.Metadata.Labels[helmManagedBy] != "Helm" {
		t.Fatalf("missing managed-by label: %v", d.Metadata.Labels)
	}
	if c.Secret("default", "sh.helm.release.v1.shop.v1") == nil {
		t.Fatal("missing release secret")
	}
	mustRun(t, c, "helm upgrade shop kubelab/webapp --set replicaCount=3")
	c.Settle()
	d = c.Deployment("default", "shop-webapp")
	if d.Spec.Replicas != 3 || d.Spec.Template.Spec.Containers[0].Image != "nginx:1.27" {
		t.Fatalf("upgrade: replicas=%d image=%s", d.Spec.Replicas, d.Spec.Template.Spec.Containers[0].Image)
	}
	// --set without --reuse-values drops earlier overrides.
	mustRun(t, c, "helm upgrade shop kubelab/webapp --set image.tag=9.9")
	c.Settle()
	if d.Spec.Replicas != 2 {
		t.Fatalf("expected replicaCount back to the default 2, got %d", d.Spec.Replicas)
	}
	hist := mustRun(t, c, "helm history shop")
	if !strings.Contains(hist, "Upgrade complete") || strings.Count(hist, "\n") != 3 {
		t.Fatalf("history:\n%s", hist)
	}
	mustRun(t, c, "helm rollback shop 2")
	c.Settle()
	d = c.Deployment("default", "shop-webapp")
	if d.Spec.Replicas != 3 || d.Spec.Template.Spec.Containers[0].Image != "nginx:1.27" || d.Status.AvailableReplicas != 3 {
		t.Fatalf("rollback: replicas=%d image=%s", d.Spec.Replicas, d.Spec.Template.Spec.Containers[0].Image)
	}
	if out := mustRun(t, c, "helm get values shop"); !strings.Contains(out, "replicaCount: 3") {
		t.Fatalf("values after rollback: %s", out)
	}
	mustFail(t, c, "helm install db kubelab/postgresql", "auth.password")
	mustRun(t, c, "helm uninstall shop")
	if c.Deployment("default", "shop-webapp") != nil || c.Service("default", "shop-webapp") != nil {
		t.Fatal("uninstall should delete the release's objects")
	}
}

func TestHelmAtomicRollsBack(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "helm repo add kubelab https://charts.kubelab.test", "helm install shop kubelab/webapp")
	c.Settle()
	mustFail(t, c, "helm upgrade shop kubelab/webapp --set image.tag=9.9 --atomic", "rolled back")
	c.Settle()
	d := c.Deployment("default", "shop-webapp")
	if d.Spec.Template.Spec.Containers[0].Image != "nginx:1.27" || d.Status.AvailableReplicas != 2 {
		t.Fatalf("atomic upgrade should roll back: %s", d.Spec.Template.Spec.Containers[0].Image)
	}
}

func TestCordonAndDrain(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create deployment web --image=nginx --replicas=4")
	c.Settle()
	mustRun(t, c, "kubectl cordon worker-2")
	out := mustRun(t, c, "kubectl drain worker-2 --ignore-daemonsets")
	if !strings.Contains(out, "drained") {
		t.Fatal(out)
	}
	c.Settle()
	for _, p := range c.PodsIn("default") {
		if p.Spec.NodeName != "worker-1" {
			t.Fatalf("%s is on %s after the drain", p.Metadata.Name, p.Spec.NodeName)
		}
	}
	if d := c.Deployment("default", "web"); d.Status.AvailableReplicas != 4 {
		t.Fatalf("replacements should run on worker-1, available=%d", d.Status.AvailableReplicas)
	}
}

func TestLogsPrevious(t *testing.T) {
	c := NewCluster()
	mustRun(t, c, "kubectl create deployment tx --image=kubelab/transaction-service:1.1")
	mustRun(t, c, "kubectl set env deployment/tx DB_PASSWORD=x")
	c.Settle()
	p := firstPod(c, "tx-")
	if PodDisplayStatus(p) != "CrashLoopBackOff" {
		t.Fatalf("expected a crash loop, got %s", PodDisplayStatus(p))
	}
	if out := mustRun(t, c, "kubectl logs "+p.Metadata.Name+" --previous"); !strings.Contains(out, "migration 0042") {
		t.Fatalf("logs --previous: %s", out)
	}
}

func TestCapstoneGatewayDiscovery(t *testing.T) {
	c := NewCluster()
	mustRun(t, c,
		"kubectl create deployment postgres --image=postgres:16", "kubectl set env deployment/postgres POSTGRES_PASSWORD=pw", "kubectl expose deployment postgres --port=5432",
		"kubectl create deployment redis --image=redis:7", "kubectl expose deployment redis --port=6379",
		"kubectl create deployment rabbitmq --image=rabbitmq:3", "kubectl expose deployment rabbitmq --port=5672",
		"kubectl create deployment auth --image=kubelab/auth-service:1.0", "kubectl set env deployment/auth JWT_SECRET=s", "kubectl expose deployment auth --port=8080",
		"kubectl create deployment transactions --image=kubelab/transaction-service:1.0", "kubectl set env deployment/transactions DB_PASSWORD=pw", "kubectl expose deployment transactions --port=8080",
		"kubectl create deployment gateway --image=kubelab/api-gateway:1.0", "kubectl expose deployment gateway --port=80 --target-port=8080 --type=LoadBalancer",
	)
	c.Settle()
	lb := c.Service("default", "gateway").ExternalIP
	out := mustRun(t, c, "curl http://"+lb+"/transactions/recent")
	if !strings.Contains(out, `"service":"transactions"`) {
		t.Fatalf("gateway should reach transactions: %s", out)
	}
	mustRun(t, c, "kubectl scale deployment redis --replicas=0")
	c.Settle()
	if out := mustRun(t, c, "curl http://"+lb+"/auth/login"); !strings.Contains(out, "dependency unavailable") {
		t.Fatalf("auth without redis should report the dependency: %s", out)
	}
}
