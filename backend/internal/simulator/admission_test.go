package simulator

import (
	"strings"
	"testing"
)

const teamLimits = `apiVersion: v1
kind: LimitRange
metadata:
  name: defaults
spec:
  limits:
    - type: Container
      default:
        cpu: 200m
        memory: 256Mi
      defaultRequest:
        cpu: 100m
        memory: 128Mi
      max:
        memory: 512Mi
`

func TestLimitRangeDefaultsAndBounds(t *testing.T) {
	c := NewCluster()
	c.Files["limits.yaml"] = teamLimits
	run(t, c, "kubectl apply -f limits.yaml")
	run(t, c, "kubectl run web --image=nginx")
	ct := c.Pod("default", "web").Spec.Containers[0]
	if ct.Resources.Limits["memory"] != "256Mi" || ct.Resources.Requests["cpu"] != "100m" {
		t.Fatalf("LimitRange defaults not applied: %+v", ct.Resources)
	}
	if out := runErr(t, c, "kubectl run big --image=nginx --limits=memory=1Gi"); !strings.Contains(out, "maximum memory usage per Container is 512Mi, but limit is 1Gi") {
		t.Errorf("got %s", out)
	}
	if out := run(t, c, "kubectl describe namespace default"); !strings.Contains(out, "Resource Limits") || !strings.Contains(out, "256Mi") {
		t.Errorf("describe namespace:\n%s", out)
	}
	c.Files["bad.yaml"] = strings.Replace(teamLimits, "memory: 512Mi", "memory: 100Mi", 1)
	if out := runErr(t, c, "kubectl apply -f bad.yaml"); !strings.Contains(out, "greater than max") {
		t.Errorf("default above max must be rejected: %s", out)
	}
}

func TestRequestDefaultsToLimit(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl run web --image=nginx --limits=cpu=300m,memory=64Mi")
	if r := c.Pod("default", "web").Spec.Containers[0].Resources.Requests; r["cpu"] != "300m" || r["memory"] != "64Mi" {
		t.Fatalf("requests should default to limits, got %v", r)
	}
	if out := run(t, c, "kubectl describe pod web"); !strings.Contains(out, "Guaranteed") {
		t.Errorf("equal requests and limits mean QoS Guaranteed:\n%s", out)
	}
}

func TestQuotaBlocksPodsUntilFixed(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create namespace team-a")
	run(t, c, "kubectl create quota team-quota -n team-a --hard=pods=3,requests.cpu=500m")
	run(t, c, "kubectl create deployment web -n team-a --image=nginx --replicas=2")
	c.Settle()
	if len(c.PodsIn("team-a")) != 0 {
		t.Fatal("pods without cpu requests must be rejected by a requests.cpu quota")
	}
	out := runErr(t, c, "kubectl rollout status deployment/web -n team-a")
	if !strings.Contains(out, "must specify requests.cpu") {
		t.Errorf("rollout status should surface the admission error:\n%s", out)
	}
	if out := run(t, c, "kubectl describe deployment web -n team-a"); !strings.Contains(out, "ReplicaFailure True    FailedCreate") {
		t.Errorf("describe deployment:\n%s", out)
	}
	c.Files["limits.yaml"] = teamLimits
	run(t, c, "kubectl apply -f limits.yaml -n team-a")
	c.Settle()
	if n := len(c.PodsIn("team-a")); n != 2 {
		t.Fatalf("a LimitRange default should let the ReplicaSet create its Pods, got %d", n)
	}
	run(t, c, "kubectl scale deployment web -n team-a --replicas=5")
	c.Settle()
	d := c.Deployment("team-a", "web")
	if d.Status.Replicas != 3 || !c.RolloutStuck(d) {
		t.Fatalf("the pods quota caps the Deployment at 3 (got %d)", d.Status.Replicas)
	}
	if out := run(t, c, "kubectl get quota -n team-a"); !strings.Contains(out, "pods: 3/3") || !strings.Contains(out, "requests.cpu: 300m/500m") {
		t.Errorf("get quota:\n%s", out)
	}
	if out := run(t, c, "kubectl describe rs -n team-a"); !strings.Contains(out, `pods "web-`) || !strings.Contains(out, "exceeded quota: team-quota, requested: pods=1, used: pods=3, limited: pods=3") {
		t.Errorf("describe rs:\n%s", out)
	}
	run(t, c, "kubectl create quota extra -n team-a --hard=configmaps=1")
	run(t, c, "kubectl delete quota team-quota -n team-a")
	c.Settle()
	if d.Status.AvailableReplicas != 5 {
		t.Errorf("removing the quota should let the rollout finish, got %d available", d.Status.AvailableReplicas)
	}
	run(t, c, "kubectl create configmap a -n team-a --from-literal=x=1")
	if out := runErr(t, c, "kubectl create configmap b -n team-a --from-literal=x=1"); !strings.Contains(out, "exceeded quota: extra") {
		t.Errorf("count quota: %s", out)
	}
}

func TestStorageQuota(t *testing.T) {
	c := NewCluster()
	run(t, c, "kubectl create quota disk --hard=requests.storage=1Gi")
	c.Files["pvc.yaml"] = strings.Replace(claimYAML, "1Gi", "2Gi", 1)
	if out := runErr(t, c, "kubectl apply -f pvc.yaml"); !strings.Contains(out, "requested: requests.storage=2Gi") {
		t.Errorf("got %s", out)
	}
}

const workerYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: report-worker
spec:
  selector:
    matchLabels: {app: report-worker}
  template:
    metadata:
      labels: {app: report-worker}
    spec:
      containers:
        - name: worker
          image: kubelab/report-worker:1.0
          resources:
            limits: {memory: 128Mi, cpu: 100m}
`

func TestMemoryLimitOOMKillsAndCPULimitThrottles(t *testing.T) {
	c := NewCluster()
	c.Files["worker.yaml"] = workerYAML
	run(t, c, "kubectl apply -f worker.yaml")
	c.Settle()
	p := c.DeploymentPods(c.Deployment("default", "report-worker"))[0]
	if st := PodDisplayStatus(p); st != "CrashLoopBackOff" && st != "OOMKilled" {
		t.Fatalf("expected an OOM crash loop, got %s", st)
	}
	desc := run(t, c, "kubectl describe pod "+p.Metadata.Name)
	if !strings.Contains(desc, "OOMKilled") || !strings.Contains(desc, "137") {
		t.Errorf("describe should show the OOM kill:\n%s", desc)
	}
	if logs := run(t, c, "kubectl logs "+p.Metadata.Name); strings.Contains(logs, "FATAL") || strings.Contains(logs, "chunk\":2") {
		t.Errorf("the log should stop where the process was killed:\n%s", logs)
	}
	runErr(t, c, "kubectl top pod "+p.Metadata.Name)
	run(t, c, "kubectl set resources deployment/report-worker --limits=memory=512Mi")
	c.Settle()
	if d := c.Deployment("default", "report-worker"); d.Status.AvailableReplicas != 1 {
		t.Fatal("raising the memory limit should fix the crash loop")
	}
	out := run(t, c, "kubectl top pods")
	if !strings.Contains(out, "100m") || !strings.Contains(out, "300Mi") {
		t.Errorf("top should show memory use and CPU throttled at the 100m limit:\n%s", out)
	}
	if out := run(t, c, "kubectl top nodes --sort-by=memory"); !strings.HasPrefix(strings.Split(out, "\n")[1], "control-plane") {
		t.Errorf("top nodes:\n%s", out)
	}
}
