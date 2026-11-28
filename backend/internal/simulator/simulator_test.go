package simulator

import (
	"strings"
	"testing"
)

func run(t *testing.T, c *Cluster, cmd string) string {
	t.Helper()
	r := c.Execute(cmd)
	if r.Error {
		t.Fatalf("%s: unexpected error: %s", cmd, r.Output)
	}
	return r.Output
}

func runErr(t *testing.T, c *Cluster, cmd string) string {
	t.Helper()
	r := c.Execute(cmd)
	if !r.Error {
		t.Fatalf("%s: expected an error, got: %s", cmd, r.Output)
	}
	return r.Output
}

func countPods(c *Cluster, prefix string, ready bool) int {
	n := 0
	for _, p := range c.PodsIn("default") {
		if strings.HasPrefix(p.Metadata.Name, prefix) && (!ready || p.Status.Ready) {
			n++
		}
	}
	return n
}

func TestGetNodes(t *testing.T) {
	c := NewCluster()
	out := run(t, c, "kubectl get nodes")
	for _, n := range []string{"control-plane", "worker-1", "worker-2", "Ready"} {
		if !strings.Contains(out, n) {
			t.Errorf("missing %q in:\n%s", n, out)
		}
	}
}

func TestRunPodLifecycle(t *testing.T) {
	c := NewCluster()
	out := run(t, c, "kubectl run web --image=nginx --port=80")
	if out != "pod/web created" {
		t.Fatalf("got %q", out)
	}
	out = run(t, c, "kubectl get pods")
	if !strings.Contains(out, "ContainerCreating") {
		t.Errorf("expected ContainerCreating right after creation:\n%s", out)
	}
	out = run(t, c, "kubectl get pods")
	if !strings.Contains(out, "Running") || !strings.Contains(out, "1/1") {
		t.Errorf("expected Running 1/1:\n%s", out)
	}
	desc := run(t, c, "kubectl describe pod web")
	for _, s := range []string{"Image:", "nginx", "80/TCP", "Scheduled", "Started"} {
		if !strings.Contains(desc, s) {
			t.Errorf("describe missing %q", s)
		}
	}
	logs := run(t, c, "kubectl logs web")
	if !strings.Contains(logs, "start worker processes") {
		t.Errorf("unexpected logs: %s", logs)
	}
	runErr(t, c, "kubectl run web --image=nginx")
	run(t, c, "kubectl delete pod web")
	if c.Pod("default", "web") != nil {
		t.Error("bare pod should be gone after delete")
	}
}

func TestDeploymentCreatesReplicas(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=3")
	c.Settle()
	if n := countPods(c, "web-", true); n != 3 {
		t.Fatalf("expected 3 ready pods, got %d", n)
	}
	if len(c.ReplicaSetsIn("default")) != 1 {
		t.Fatalf("expected one ReplicaSet")
	}
	d := c.Deployment("default", "web")
	if d.Status.AvailableReplicas != 3 {
		t.Fatalf("available = %d", d.Status.AvailableReplicas)
	}
}

func TestScaleDown(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=3")
	c.Settle()
	run(t, c, "kubectl scale deployment web --replicas=1")
	c.Settle()
	if n := countPods(c, "web-", false); n != 1 {
		t.Fatalf("expected 1 pod after scale down, got %d", n)
	}
}

func TestDeletedOwnedPodIsReplaced(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=2")
	c.Settle()
	victim := c.PodsIn("default")[0].Metadata.Name
	run(t, c, "kubectl delete pod "+victim)
	if c.Pod("default", victim) != nil {
		t.Fatal("pod should be deleted")
	}
	if n := countPods(c, "web-", false); n != 2 {
		t.Fatalf("replacement not created, got %d pods", n)
	}
	c.Settle()
	if n := countPods(c, "web-", true); n != 2 {
		t.Fatalf("replacement not ready, got %d", n)
	}
}

func TestServiceSelectsOnlyMatchingPods(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=2 --port=80")
	run(t, c, "kubectl run other --image=nginx --labels=app=other")
	run(t, c, "kubectl expose deployment web --port=80 --name=web-service")
	c.Settle()
	s := c.Service("default", "web-service")
	eps := c.Endpoints(s)
	if len(eps) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(eps))
	}
	for _, e := range eps {
		if !strings.HasPrefix(e.PodName, "web-") {
			t.Errorf("unexpected endpoint %s", e.PodName)
		}
	}
	out := run(t, c, "kubectl get endpoints web-service")
	if strings.Count(out, ":80") != 2 {
		t.Errorf("endpoints output:\n%s", out)
	}
}

func TestSelectorMismatchHasNoEndpoints(t *testing.T) {
	c, err := NewFromTemplate("selector-mismatch")
	if err != nil {
		t.Fatal(err)
	}
	s := c.Service("default", "web-service")
	if n := len(c.Endpoints(s)); n != 0 {
		t.Fatalf("expected 0 endpoints, got %d", n)
	}
	out := run(t, c, "kubectl describe service web-service")
	if !strings.Contains(out, "Endpoints:") || !strings.Contains(out, "<none>") {
		t.Errorf("describe should show no endpoints:\n%s", out)
	}
}

func TestMissingImageProducesPullError(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl run bad --image=ngnix")
	c.Settle()
	out := run(t, c, "kubectl get pod bad")
	if !strings.Contains(out, "ImagePullBackOff") {
		t.Fatalf("expected ImagePullBackOff:\n%s", out)
	}
	ev := run(t, c, "kubectl get events")
	if !strings.Contains(ev, "Failed") {
		t.Errorf("expected a Failed event:\n%s", ev)
	}
}

func TestInvalidYAMLReturnsLineError(t *testing.T) {
	c := NewCluster()
	c.Files["pod.yaml"] = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\nspec:\n  containers:\n    - name: web\n      imagee: nginx\n"
	out := runErr(t, c, "kubectl apply -f pod.yaml")
	if !strings.Contains(out, "line 8") || !strings.Contains(out, `did you mean "image"`) {
		t.Fatalf("expected line-level error with suggestion, got:\n%s", out)
	}
	if c.Pod("default", "web") != nil {
		t.Fatal("invalid manifest must not create anything")
	}
	c.Files["bad.yaml"] = "apiVersion: v1\nkind: Deployment\nmetadata:\n  name: x\n"
	out = runErr(t, c, "kubectl apply -f bad.yaml")
	if !strings.Contains(out, "apps/v1") {
		t.Errorf("expected apiVersion hint: %s", out)
	}
}

func TestApplyDeploymentYAMLAndUpdate(t *testing.T) {
	c := NewCluster()
	c.Files["d.yaml"] = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
        - name: nginx
          image: nginx:1.26
          ports:
            - containerPort: 80
`
	if out := run(t, c, "kubectl apply -f d.yaml"); out != "deployment.apps/web created" {
		t.Fatalf("got %q", out)
	}
	if out := run(t, c, "kubectl apply -f d.yaml"); out != "deployment.apps/web unchanged" {
		t.Fatalf("got %q", out)
	}
	c.Settle()
	c.Files["d.yaml"] = strings.Replace(c.Files["d.yaml"], "nginx:1.26", "nginx:1.27", 1)
	if out := run(t, c, "kubectl apply -f d.yaml"); out != "deployment.apps/web configured" {
		t.Fatalf("got %q", out)
	}
	out := run(t, c, "kubectl rollout status deployment/web")
	if !strings.Contains(out, "successfully rolled out") {
		t.Fatalf("rollout status:\n%s", out)
	}
	for _, p := range c.PodsIn("default") {
		if p.Spec.Containers[0].Image != "nginx:1.27" {
			t.Errorf("pod %s still on %s", p.Metadata.Name, p.Spec.Containers[0].Image)
		}
	}
	hist := run(t, c, "kubectl rollout history deployment/web")
	if !strings.Contains(hist, "2") {
		t.Errorf("history:\n%s", hist)
	}
	run(t, c, "kubectl rollout undo deployment/web")
	c.Settle()
	if img := c.Deployment("default", "web").Spec.Template.Spec.Containers[0].Image; img != "nginx:1.26" {
		t.Errorf("undo did not restore image, got %s", img)
	}
}

func TestStuckRolloutKeepsOldPods(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx:1.26 --replicas=4")
	c.Settle()
	run(t, c, "kubectl set image deployment/web nginx=nginx:9.9")
	out := runErr(t, c, "kubectl rollout status deployment/web")
	if !strings.Contains(out, "progress deadline") {
		t.Errorf("expected stuck rollout:\n%s", out)
	}
	if ready := c.Deployment("default", "web").Status.AvailableReplicas; ready < 3 {
		t.Errorf("rolling update should keep most old pods available, got %d", ready)
	}
}

func TestResetIsDeterministic(t *testing.T) {
	a, _ := NewFromTemplate("deployment-web")
	b, _ := NewFromTemplate("deployment-web")
	if len(a.Pods) != len(b.Pods) {
		t.Fatal("templates differ")
	}
	for k := range a.Pods {
		if _, ok := b.Pods[k]; !ok {
			t.Fatalf("pod %s missing in second build: names must be deterministic", k)
		}
	}
}

func TestConfigMapAndSecretEnv(t *testing.T) {
	c, _ := NewFromTemplate("missing-config")
	out := run(t, c, "kubectl get pods")
	if !strings.Contains(out, "CreateContainerConfigError") {
		t.Fatalf("expected config error:\n%s", out)
	}
	run(t, c, "kubectl create configmap api-config --from-literal=APP_MODE=production")
	c.Settle()
	if n := countPods(c, "api-", true); n != 2 {
		t.Fatalf("pods should recover after ConfigMap exists, ready=%d\n%s", n, run(t, c, "kubectl get pods"))
	}
	pod := c.PodsIn("default")[0].Metadata.Name
	env := run(t, c, "kubectl exec "+pod+" -- printenv APP_MODE")
	if env != "production" {
		t.Errorf("env = %q", env)
	}
	run(t, c, "kubectl create secret generic db --from-literal=password=s3cr3t")
	desc := run(t, c, "kubectl describe secret db")
	if strings.Contains(desc, "s3cr3t") {
		t.Error("describe must not reveal secret values")
	}
}

func TestServiceDNSAndCurl(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=2 --port=80")
	run(t, c, "kubectl expose deployment web --port=80")
	run(t, c, "kubectl run client --image=busybox -- sleep 3600")
	c.Settle()
	out := run(t, c, "kubectl exec client -- wget -qO- http://web")
	if !strings.Contains(out, "Welcome to nginx") {
		t.Fatalf("curl through service failed: %s", out)
	}
	out = runErr(t, c, "kubectl exec client -- curl http://nope")
	if !strings.Contains(out, "Could not resolve host") {
		t.Errorf("unexpected: %s", out)
	}
}

func TestTargetPortMismatch(t *testing.T) {
	c, err := NewFromTemplate("target-port")
	if err != nil {
		t.Fatal(err)
	}
	run(t, c, "kubectl run client --image=busybox -- sleep 3600")
	c.Settle()
	out := runErr(t, c, "kubectl exec client -- curl http://api")
	if !strings.Contains(out, "Connection refused") {
		t.Errorf("expected refused: %s", out)
	}
}

func TestLabelChangeOrphansPod(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create deployment web --image=nginx --replicas=2")
	c.Settle()
	victim := c.PodsIn("default")[0].Metadata.Name
	run(t, c, "kubectl label pod "+victim+" app=debug --overwrite")
	c.Settle()
	if n := len(c.PodsIn("default")); n != 3 {
		t.Fatalf("expected orphan + 2 managed pods, got %d", n)
	}
	if len(c.Pod("default", victim).Metadata.OwnerReferences) != 0 {
		t.Error("relabelled pod should be orphaned")
	}
}

func TestShellIsNeverInvoked(t *testing.T) {
	c := NewCluster()
	for _, cmd := range []string{"rm -rf /", "kubectl get pods; rm -rf /", "kubectl get pods | grep x", "bash", "$(whoami)"} {
		r := c.Execute(cmd)
		if !r.Error {
			t.Errorf("%q should be rejected", cmd)
		}
	}
	if r := c.Execute(strings.Repeat("a", MaxCommandLength+1)); !r.Error {
		t.Error("long command should be rejected")
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	c, _ := NewFromTemplate("deployment-web")
	b, err := c.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	c2, err := Load(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(c2.Pods) != len(c.Pods) || c2.Tick != c.Tick {
		t.Fatal("snapshot lost state")
	}
	run(t, c2, "kubectl scale deployment web --replicas=3")
	c2.Settle()
	if len(c2.PodsIn("default")) != 3 {
		t.Fatal("restored cluster should keep reconciling")
	}
}

func TestDryRunYAML(t *testing.T) {
	c := NewCluster()
	out := run(t, c, "kubectl create deployment web --image=nginx --dry-run=client -o yaml")
	if !strings.Contains(out, "kind: Deployment") || c.Deployment("default", "web") != nil {
		t.Fatalf("dry run output wrong or created object:\n%s", out)
	}
	c.Files["gen.yaml"] = out
	if r := c.Execute("kubectl apply -f gen.yaml"); r.Error {
		t.Fatalf("generated manifest should apply cleanly: %s", r.Output)
	}
}

func TestAllTemplatesBuild(t *testing.T) {
	for _, tpl := range Templates() {
		if _, err := NewFromTemplate(tpl.ID); err != nil {
			t.Errorf("%s: %v", tpl.ID, err)
		}
	}
}

func TestCrashLoop(t *testing.T) {
	c, _ := NewFromTemplate("crashloop-db")
	c.Advance()
	c.Advance()
	out := run(t, c, "kubectl get pods")
	if !strings.Contains(out, "CrashLoopBackOff") {
		t.Fatalf("expected CrashLoopBackOff:\n%s", out)
	}
	logs := run(t, c, "kubectl logs deployment/db")
	if !strings.Contains(logs, "POSTGRES_PASSWORD") {
		t.Errorf("logs should explain the crash: %s", logs)
	}
	run(t, c, "kubectl set env deployment/db POSTGRES_PASSWORD=example")
	c.Settle()
	if c.Deployment("default", "db").Status.AvailableReplicas != 1 {
		t.Fatalf("db should recover:\n%s", run(t, c, "kubectl get pods"))
	}
}
