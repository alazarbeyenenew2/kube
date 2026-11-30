package simulator

import (
	"encoding/json"
	"strings"
	"testing"
)

const claimYAML = `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: data
spec:
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
`

const writerPodYAML = `apiVersion: v1
kind: Pod
metadata:
  name: writer
spec:
  containers:
    - name: app
      image: nginx
      volumeMounts:
        - name: data
          mountPath: /data
        - name: scratch
          mountPath: /scratch
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: data
    - name: scratch
      emptyDir: {}
`

const webStatefulSetYAML = `apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  clusterIP: None
  selector:
    app: web
  ports:
    - port: 80
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: web
spec:
  serviceName: web
  replicas: 3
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
          volumeMounts:
            - name: www
              mountPath: /usr/share/nginx/html
  volumeClaimTemplates:
    - metadata:
        name: www
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 1Gi
`

func TestDefaultStorageClassWaitsForFirstConsumer(t *testing.T) {
	c := NewCluster()
	if out := run(t, c, "kubectl get storageclass"); !strings.Contains(out, "standard (default)") || !strings.Contains(out, "WaitForFirstConsumer") {
		t.Fatalf("default class missing:\n%s", out)
	}
	c.Files["pvc.yaml"] = claimYAML
	run(t, c, "kubectl apply -f pvc.yaml")
	c.Settle()
	pvc := c.PVC("default", "data")
	if pvc.Status.Phase != "Pending" || pvc.className() != "standard" {
		t.Fatalf("claim should wait for a consumer with the default class, got %s/%q", pvc.Status.Phase, pvc.className())
	}
	if out := run(t, c, "kubectl describe pvc data"); !strings.Contains(out, "waiting for first consumer") {
		t.Errorf("describe should explain the wait:\n%s", out)
	}
	if len(c.PersistentVolumes) != 0 {
		t.Fatal("no volume should be provisioned before a Pod uses the claim")
	}
	c.Files["pod.yaml"] = writerPodYAML
	run(t, c, "kubectl apply -f pod.yaml")
	c.Settle()
	if pvc.Status.Phase != "Bound" || pvc.Status.Capacity != "1Gi" {
		t.Fatalf("claim should bind once a Pod uses it: %+v", pvc.Status)
	}
	pv := c.BoundVolume(pvc)
	p := c.Pod("default", "writer")
	if !p.Status.Ready || pv.Spec.Node != p.Spec.NodeName || !pv.Dynamic || pv.Spec.ReclaimPolicy != "Delete" {
		t.Fatalf("pod %s on %s, pv node %q dynamic=%v reclaim=%s", PodDisplayStatus(p), p.Spec.NodeName, pv.Spec.Node, pv.Dynamic, pv.Spec.ReclaimPolicy)
	}
}

func TestDataLifetimeDependsOnWhereItIsWritten(t *testing.T) {
	c := NewCluster()
	c.Files["pvc.yaml"] = claimYAML
	c.Files["pod.yaml"] = writerPodYAML
	run(t, c, "kubectl apply -f pvc.yaml -f pod.yaml")
	c.Settle()
	out := run(t, c, `kubectl exec writer -- sh -c "echo saved > /data/notes.txt && echo temp > /scratch/t.txt && echo layer > /tmp/l.txt && cat /data/notes.txt"`)
	if out != "saved" {
		t.Fatalf("got %q", out)
	}
	if out := run(t, c, "kubectl exec writer -- cat /scratch/t.txt /tmp/l.txt"); out != "temp\nlayer" {
		t.Fatalf("got %q", out)
	}
	// A container restart wipes only the writable layer.
	c.Pod("default", "writer").Status.ContainerStatuses[0].RestartCount++
	if out := run(t, c, "kubectl exec writer -- cat /scratch/t.txt"); out != "temp" {
		t.Errorf("emptyDir must survive a container restart, got %q", out)
	}
	runErr(t, c, "kubectl exec writer -- cat /tmp/l.txt")

	// Replacing the Pod keeps only what was on the PersistentVolume.
	run(t, c, "kubectl delete pod writer")
	run(t, c, "kubectl apply -f pod.yaml")
	c.Settle()
	if out := run(t, c, "kubectl exec writer -- cat /data/notes.txt"); out != "saved" {
		t.Errorf("PVC data must survive Pod replacement, got %q", out)
	}
	runErr(t, c, "kubectl exec writer -- cat /scratch/t.txt")
	if out := run(t, c, "kubectl exec writer -- ls /data"); out != "notes.txt" {
		t.Errorf("ls /data = %q", out)
	}
	if out := run(t, c, "kubectl exec writer -- df -h"); !strings.Contains(out, "/data") || !strings.Contains(out, "1.0G") {
		t.Errorf("df should show the 1Gi volume:\n%s", out)
	}
}

func TestClaimProtectionAndReclaim(t *testing.T) {
	c := NewCluster()
	c.Files["pvc.yaml"] = claimYAML
	c.Files["pod.yaml"] = writerPodYAML
	run(t, c, "kubectl apply -f pvc.yaml -f pod.yaml")
	c.Settle()
	pvName := c.PVC("default", "data").Spec.VolumeName
	run(t, c, "kubectl delete pvc data")
	if out := run(t, c, "kubectl get pvc data"); !strings.Contains(out, "Terminating") {
		t.Fatalf("an in-use claim must stay Terminating:\n%s", out)
	}
	run(t, c, "kubectl delete pod writer")
	c.Settle()
	if c.PVC("default", "data") != nil || c.PV(pvName) != nil {
		t.Fatal("claim and its Delete-policy volume should be gone once no Pod uses them")
	}
}

func TestStaticVolumeBindingAndRetain(t *testing.T) {
	c := NewCluster()
	c.Files["pv.yaml"] = `apiVersion: v1
kind: PersistentVolume
metadata:
  name: small
spec:
  storageClassName: manual
  capacity: {storage: 500Mi}
  accessModes: ["ReadWriteOnce"]
  hostPath: {path: /mnt/small}
---
apiVersion: v1
kind: PersistentVolume
metadata:
  name: big
spec:
  storageClassName: manual
  capacity: {storage: 5Gi}
  accessModes: ["ReadWriteOnce"]
  hostPath: {path: /mnt/big}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: claim
spec:
  storageClassName: manual
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
`
	run(t, c, "kubectl apply -f pv.yaml")
	pvc := c.PVC("default", "claim")
	if pvc.Spec.VolumeName != "big" || pvc.Status.Capacity != "5Gi" {
		t.Fatalf("claim should bind to the only volume large enough: %q %q", pvc.Spec.VolumeName, pvc.Status.Capacity)
	}
	run(t, c, "kubectl delete pvc claim")
	c.Settle()
	if pv := c.PV("big"); pv == nil || pv.Status.Phase != "Released" {
		t.Fatal("a Retain volume must be kept as Released after its claim is deleted")
	}
	if out := run(t, c, "kubectl get pv"); !strings.Contains(out, "Released") || !strings.Contains(out, "Available") {
		t.Errorf("get pv:\n%s", out)
	}
}

func TestUnsatisfiableClaimsKeepPodsPending(t *testing.T) {
	c := NewCluster()
	c.Files["app.yaml"] = strings.Replace(claimYAML, "spec:\n", "spec:\n  storageClassName: fast-ssd\n", 1) + "---\n" + writerPodYAML
	run(t, c, "kubectl apply -f app.yaml")
	c.Settle()
	if out := run(t, c, "kubectl describe pvc data"); !strings.Contains(out, `storageclass.storage.k8s.io "fast-ssd" not found`) {
		t.Errorf("describe pvc should name the missing class:\n%s", out)
	}
	if out := run(t, c, "kubectl describe pod writer"); !strings.Contains(out, "unbound immediate PersistentVolumeClaims") {
		t.Errorf("describe pod should explain the scheduling failure:\n%s", out)
	}
	// Claims are immutable: fix it by recreating the claim.
	c.Files["fixed.yaml"] = claimYAML
	if out := runErr(t, c, "kubectl apply -f fixed.yaml"); !strings.Contains(out, "immutable") {
		t.Errorf("changing the class should be refused: %s", out)
	}
	run(t, c, "kubectl delete pvc data") // the Pod isn't scheduled, so nothing protects the claim
	run(t, c, "kubectl apply -f fixed.yaml")
	c.Settle()
	if p := c.Pod("default", "writer"); !p.Status.Ready {
		t.Fatalf("pod should start after the claim is fixed: %s", PodDisplayStatus(p))
	}

	c2 := NewCluster()
	c2.Files["rwx.yaml"] = strings.Replace(claimYAML, "ReadWriteOnce", "ReadWriteMany", 1) + "---\n" + writerPodYAML
	run(t, c2, "kubectl apply -f rwx.yaml")
	c2.Settle()
	if out := run(t, c2, "kubectl describe pvc data"); !strings.Contains(out, "NodePath only supports ReadWriteOnce") {
		t.Errorf("local-path can't provide RWX:\n%s", out)
	}
}

func TestClaimValidationAndExpansion(t *testing.T) {
	c := NewCluster()
	c.Files["bad.yaml"] = strings.Replace(claimYAML, "storage: 1Gi", "storage: lots", 1)
	if out := runErr(t, c, "kubectl apply -f bad.yaml"); !strings.Contains(out, "positive quantity") {
		t.Errorf("got %s", out)
	}
	c.Files["typo.yaml"] = strings.Replace(claimYAML, "accessModes", "accesModes", 1)
	if out := runErr(t, c, "kubectl apply -f typo.yaml"); !strings.Contains(out, `did you mean "accessModes"`) {
		t.Errorf("got %s", out)
	}
	c.Files["pvc.yaml"] = claimYAML
	c.Files["pod.yaml"] = writerPodYAML
	run(t, c, "kubectl apply -f pvc.yaml -f pod.yaml")
	c.Settle()
	c.Files["bigger.yaml"] = strings.Replace(claimYAML, "1Gi", "2Gi", 1)
	if out := runErr(t, c, "kubectl apply -f bigger.yaml"); !strings.Contains(out, "must support resize") {
		t.Errorf("standard does not allow expansion: %s", out)
	}
	c.Files["smaller.yaml"] = strings.Replace(claimYAML, "1Gi", "500Mi", 1)
	if out := runErr(t, c, "kubectl apply -f smaller.yaml"); !strings.Contains(out, "can not be less") {
		t.Errorf("shrinking must be refused: %s", out)
	}
	c.Files["sc.yaml"] = `apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: expandable
provisioner: rancher.io/local-path
allowVolumeExpansion: true
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: grow
spec:
  storageClassName: expandable
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
`
	run(t, c, "kubectl apply -f sc.yaml")
	c.Files["grow.yaml"] = strings.Replace(c.Files["sc.yaml"], "storage: 1Gi", "storage: 3Gi", 1)
	run(t, c, "kubectl apply -f grow.yaml")
	if got := c.PVC("default", "grow").Status.Capacity; got != "3Gi" {
		t.Errorf("expanded capacity = %q", got)
	}
}

func TestReadOnlyMounts(t *testing.T) {
	c := NewCluster()
	c.Files["pvc.yaml"] = claimYAML
	c.Files["pod.yaml"] = strings.Replace(writerPodYAML, "mountPath: /data\n", "mountPath: /data\n          readOnly: true\n", 1)
	run(t, c, "kubectl create configmap cfg --from-literal=A=1")
	run(t, c, "kubectl apply -f pvc.yaml -f pod.yaml")
	c.Settle()
	if out := runErr(t, c, `kubectl exec writer -- sh -c "echo x > /data/f"`); !strings.Contains(out, "Read-only file system") {
		t.Errorf("got %s", out)
	}
	if out := runErr(t, c, "kubectl exec writer -- touch /data/f"); !strings.Contains(out, "Read-only") {
		t.Errorf("got %s", out)
	}
}

func TestStatefulSetIdentityAndStorage(t *testing.T) {
	c := NewCluster()
	c.Files["web.yaml"] = webStatefulSetYAML
	run(t, c, "kubectl apply -f web.yaml")
	c.Reconcile()
	if n := len(c.PodsIn("default")); n != 1 {
		t.Fatalf("OrderedReady must start with one Pod, got %d", n)
	}
	c.Settle()
	for i, name := range []string{"web-0", "web-1", "web-2"} {
		p := c.Pod("default", name)
		if p == nil || !p.Status.Ready {
			t.Fatalf("%s not ready", name)
		}
		if p.Metadata.Labels[podIndexLabel] != string(rune('0'+i)) {
			t.Errorf("%s pod-index label = %q", name, p.Metadata.Labels[podIndexLabel])
		}
		if pvc := c.PVC("default", "www-"+name); pvc == nil || pvc.Status.Phase != "Bound" {
			t.Fatalf("claim www-%s should be Bound", name)
		}
	}
	if out := run(t, c, "kubectl get sts web"); !strings.Contains(out, "3/3") {
		t.Errorf("get sts:\n%s", out)
	}

	// Stable storage: a replaced Pod gets the same name and the same claim.
	run(t, c, `kubectl exec web-1 -- sh -c "echo i-am-web-1 > /usr/share/nginx/html/index.html"`)
	run(t, c, "kubectl delete pod web-1")
	c.Settle()
	if out := run(t, c, "kubectl exec web-1 -- cat /usr/share/nginx/html/index.html"); out != "i-am-web-1" {
		t.Errorf("web-1 lost its data: %q", out)
	}

	// Stable network identity through the headless Service.
	run(t, c, "kubectl run client --image=busybox -- sleep 3600")
	c.Settle()
	out := run(t, c, "kubectl exec client -- nslookup web-2.web")
	if !strings.Contains(out, "web-2.web.default.svc.cluster.local") || !strings.Contains(out, c.Pod("default", "web-2").Status.PodIP) {
		t.Errorf("per-Pod DNS:\n%s", out)
	}
	if out := run(t, c, "kubectl exec client -- nslookup web"); strings.Count(out, "Address: 10.244.") != 3 {
		t.Errorf("headless Service should resolve to every Pod:\n%s", out)
	}
	if out := run(t, c, "kubectl get svc web"); !strings.Contains(out, "None") {
		t.Errorf("headless service should show ClusterIP None:\n%s", out)
	}

	// Scaling down removes the highest ordinal and keeps its claim.
	run(t, c, "kubectl scale statefulset web --replicas=2")
	c.Settle()
	if c.Pod("default", "web-2") != nil || c.PVC("default", "www-web-2") == nil {
		t.Fatal("scale down must delete web-2 but keep www-web-2")
	}
	run(t, c, "kubectl delete statefulset web")
	c.Settle()
	if len(c.PVCsIn("default")) != 3 {
		t.Errorf("deleting the StatefulSet must keep its claims, got %d", len(c.PVCsIn("default")))
	}
}

func TestStatefulSetRollingUpdateGoesHighestFirst(t *testing.T) {
	c := NewCluster()
	c.Files["web.yaml"] = webStatefulSetYAML
	run(t, c, "kubectl apply -f web.yaml")
	c.Settle()
	old := c.Pod("default", "web-0").Metadata.UID
	c.Files["web.yaml"] = strings.Replace(webStatefulSetYAML, "nginx:1.26", "nginx:1.27", 1)
	run(t, c, "kubectl apply -f web.yaml")
	c.Reconcile()
	if c.Pod("default", "web-2").Spec.Containers[0].Image != "nginx:1.27" || c.Pod("default", "web-0").Spec.Containers[0].Image != "nginx:1.26" {
		t.Fatal("web-2 must be updated first while web-0 still runs the old image")
	}
	out := run(t, c, "kubectl rollout status sts/web")
	if !strings.Contains(out, "rolling update complete") {
		t.Fatalf("rollout status:\n%s", out)
	}
	if p := c.Pod("default", "web-0"); p.Metadata.UID == old || p.Spec.Containers[0].Image != "nginx:1.27" {
		t.Error("web-0 should have been replaced last")
	}
	c.Files["web.yaml"] = strings.Replace(webStatefulSetYAML, "storage: 1Gi", "storage: 2Gi", 1)
	if out := runErr(t, c, "kubectl apply -f web.yaml"); !strings.Contains(out, "Forbidden") {
		t.Errorf("volumeClaimTemplates are immutable: %s", out)
	}
}

func TestStorageSnapshotRoundTrip(t *testing.T) {
	c := NewCluster()
	c.Files["pvc.yaml"] = claimYAML
	c.Files["pod.yaml"] = writerPodYAML
	run(t, c, "kubectl apply -f pvc.yaml -f pod.yaml")
	c.Settle()
	run(t, c, `kubectl exec writer -- sh -c "echo persisted > /data/a"`)
	snap, _ := c.Snapshot()
	c2, err := Load(snap)
	if err != nil {
		t.Fatal(err)
	}
	if out := run(t, c2, "kubectl exec writer -- cat /data/a"); out != "persisted" {
		t.Errorf("got %q", out)
	}

	// Labs saved before storage support existed get the default class on load.
	var raw map[string]any
	_ = json.Unmarshal(snap, &raw)
	for _, k := range []string{"storageClasses", "persistentVolumes", "persistentVolumeClaims", "statefulSets"} {
		delete(raw, k)
	}
	old, _ := json.Marshal(raw)
	c3, err := Load(old)
	if err != nil || c3.StorageClass("standard") == nil {
		t.Fatalf("old snapshot should gain the default StorageClass: %v", err)
	}
}
