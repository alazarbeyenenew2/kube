package simulator

import (
	"fmt"
	"sort"
)

// LabTemplate is a reproducible starting state for a lab.
type LabTemplate struct {
	ID          string
	Description string
	Files       map[string]string
	Commands    []string
}

var labTemplates = map[string]LabTemplate{
	"empty": {ID: "empty", Description: "A fresh cluster with one control-plane node and two workers."},
	"pod-nginx": {ID: "pod-nginx", Description: "A running nginx Pod to inspect.",
		Commands: []string{"kubectl run nginx --image=nginx:1.27 --port=80"}},
	"deployment-web": {ID: "deployment-web", Description: "A web Deployment with two nginx replicas.",
		Commands: []string{"kubectl create deployment web --image=nginx:1.26 --replicas=2 --port=80"}},
	"broken-cache": {ID: "broken-cache", Description: "A cache Pod whose image tag does not exist.",
		Commands: []string{"kubectl run cache --image=redis:9.9-beta --labels=app=cache"}},
	"broken-image": {ID: "broken-image", Description: "A Deployment whose image name has a typo.",
		Commands: []string{"kubectl create deployment shop --image=ngnix:1.27 --replicas=2 --port=80"}},
	"selector-mismatch": {ID: "selector-mismatch", Description: "A Service whose selector does not match its Pods.",
		Files: map[string]string{"web-service.yaml": `apiVersion: v1
kind: Service
metadata:
  name: web-service
spec:
  selector:
    app: webapp
  ports:
    - port: 80
      targetPort: 80
`},
		Commands: []string{
			"kubectl create deployment web --image=nginx:1.27 --replicas=2 --port=80",
			"kubectl apply -f web-service.yaml",
		}},
	"missing-config": {ID: "missing-config", Description: "An API Deployment that references a ConfigMap that doesn't exist.",
		Files: map[string]string{"api.yaml": `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  labels:
    app: api
spec:
  replicas: 2
  selector:
    matchLabels:
      app: api
  template:
    metadata:
      labels:
        app: api
    spec:
      containers:
        - name: api
          image: kubelab/hello-api:1.0
          ports:
            - containerPort: 8080
          env:
            - name: APP_MODE
              valueFrom:
                configMapKeyRef:
                  name: api-config
                  key: APP_MODE
`},
		Commands: []string{"kubectl apply -f api.yaml"}},
	"crashloop-db": {ID: "crashloop-db", Description: "A PostgreSQL Deployment that crashes on start.",
		Commands: []string{"kubectl create deployment db --image=postgres:16 --port=5432"}},
	"target-port": {ID: "target-port", Description: "A Service pointing at the wrong container port.",
		Commands: []string{
			"kubectl create deployment api --image=kubelab/hello-api:1.0 --replicas=2 --port=8080",
			"kubectl set env deployment/api APP_MODE=production",
			"kubectl expose deployment api --port=80 --target-port=80",
		}},
	"storage-ephemeral": {ID: "storage-ephemeral", Description: "A manifest for a Pod with an emptyDir volume, ready to apply.",
		Files: map[string]string{"scratch-pod.yaml": `apiVersion: v1
kind: Pod
metadata:
  name: scratch
spec:
  containers:
    - name: app
      image: nginx
      volumeMounts:
        - name: cache
          mountPath: /cache
  volumes:
    - name: cache
      emptyDir: {}
`}},
	"storage-pvc": {ID: "storage-pvc", Description: "Manifests for a PersistentVolumeClaim and a Pod that mounts it.",
		Files: map[string]string{"data-pvc.yaml": `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: data
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
`, "writer-pod.yaml": `apiVersion: v1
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
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: data
`}},
	"storage-static": {ID: "storage-static", Description: "Manifests for a hand-made PersistentVolume and a claim that asks for it.",
		Files: map[string]string{"manual-pv.yaml": `apiVersion: v1
kind: PersistentVolume
metadata:
  name: manual-pv
spec:
  storageClassName: manual
  capacity:
    storage: 2Gi
  accessModes:
    - ReadWriteOnce
  persistentVolumeReclaimPolicy: Retain
  hostPath:
    path: /mnt/manual
`, "manual-claim.yaml": `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: manual-claim
spec:
  storageClassName: manual
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
`}},
	"storage-statefulset": {ID: "storage-statefulset", Description: "A manifest for a headless Service and a three-replica StatefulSet with per-Pod storage.",
		Files: map[string]string{"web.yaml": `apiVersion: v1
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
          image: nginx:1.27
          ports:
            - containerPort: 80
          volumeMounts:
            - name: www
              mountPath: /usr/share/nginx/html
  volumeClaimTemplates:
    - metadata:
        name: www
      spec:
        accessModes:
          - ReadWriteOnce
        resources:
          requests:
            storage: 1Gi
`}},
	"pending-pvc": {ID: "pending-pvc", Description: "A cache Deployment stuck in Pending because its claim asks for a StorageClass that doesn't exist.",
		Files: map[string]string{"cache.yaml": `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: cache-data
spec:
  storageClassName: fast-ssd
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cache
spec:
  replicas: 1
  selector:
    matchLabels:
      app: cache
  template:
    metadata:
      labels:
        app: cache
    spec:
      containers:
        - name: redis
          image: redis:7
          ports:
            - containerPort: 6379
          volumeMounts:
            - name: data
              mountPath: /data
      volumes:
        - name: data
          persistentVolumeClaim:
            claimName: cache-data
`},
		Commands: []string{"kubectl apply -f cache.yaml"}},
	"namespaces-teams": {ID: "namespaces-teams", Description: "Two team namespaces, each running a Deployment and a Service named web.",
		Commands: []string{
			"kubectl create namespace team-a",
			"kubectl create namespace team-b",
			"kubectl create deployment web -n team-a --image=nginx:1.27 --replicas=2 --port=80",
			"kubectl expose deployment web -n team-a --port=80",
			"kubectl create deployment web -n team-b --image=httpd:2.4 --port=80",
			"kubectl expose deployment web -n team-b --port=80",
		}},
	"resources-basics": {ID: "resources-basics", Description: "A shop Deployment with two replicas and no resource requests or limits.",
		Commands: []string{"kubectl create deployment shop --image=nginx:1.27 --replicas=2 --port=80"}},
	"team-namespace": {ID: "team-namespace", Description: "An empty team-a namespace plus a LimitRange and a ResourceQuota manifest, ready to apply.",
		Files: map[string]string{"limits.yaml": `apiVersion: v1
kind: LimitRange
metadata:
  name: defaults
  namespace: team-a
spec:
  limits:
    - type: Container
      defaultRequest:
        cpu: 100m
        memory: 64Mi
      default:
        cpu: 200m
        memory: 128Mi
      max:
        cpu: "1"
        memory: 512Mi
`, "quota.yaml": `apiVersion: v1
kind: ResourceQuota
metadata:
  name: team-a-quota
  namespace: team-a
spec:
  hard:
    pods: "4"
    requests.cpu: "1"
    requests.memory: 1Gi
    limits.cpu: "2"
    limits.memory: 2Gi
`},
		Commands: []string{"kubectl create namespace team-a"}},
	"oom-worker": {ID: "oom-worker", Description: "A report worker whose memory limit is too small for its workload.",
		Files: map[string]string{"worker.yaml": `apiVersion: apps/v1
kind: Deployment
metadata:
  name: report-worker
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: report-worker
  template:
    metadata:
      labels:
        app: report-worker
    spec:
      containers:
        - name: worker
          image: kubelab/report-worker:1.0
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              cpu: 200m
              memory: 128Mi
`},
		Commands: []string{"kubectl apply -f worker.yaml"}},
	"batch-oom": {ID: "batch-oom", Description: "A batch namespace with a LimitRange, and a report worker that keeps getting OOMKilled.",
		Files: map[string]string{"batch-limits.yaml": `apiVersion: v1
kind: LimitRange
metadata:
  name: batch-limits
  namespace: batch
spec:
  limits:
    - type: Container
      max:
        cpu: "1"
        memory: 512Mi
`, "worker.yaml": `apiVersion: apps/v1
kind: Deployment
metadata:
  name: report-worker
  namespace: batch
spec:
  replicas: 1
  selector:
    matchLabels:
      app: report-worker
  template:
    metadata:
      labels:
        app: report-worker
    spec:
      containers:
        - name: worker
          image: kubelab/report-worker:1.0
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              cpu: 200m
              memory: 128Mi
`},
		Commands: []string{"kubectl create namespace batch", "kubectl apply -f batch-limits.yaml", "kubectl apply -f worker.yaml"}},
	"team-b-onboarding": {ID: "team-b-onboarding", Description: "A team-b namespace whose api Deployment runs without any resource settings.",
		Commands: []string{"kubectl create namespace team-b", "kubectl create deployment api -n team-b --image=nginx:1.27 --replicas=2 --port=80"}},
}

// Templates lists available lab template IDs.
func Templates() []LabTemplate {
	out := []LabTemplate{}
	for _, t := range labTemplates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// TemplateExists reports whether an ID is a known template.
func TemplateExists(id string) bool { _, ok := labTemplates[id]; return ok }

// NewFromTemplate builds a cluster in the template's starting state.
func NewFromTemplate(id string) (*Cluster, error) {
	t, ok := labTemplates[id]
	if !ok {
		return nil, fmt.Errorf("unknown lab template %q", id)
	}
	c := NewCluster()
	for name, content := range t.Files {
		c.Files[name] = content
	}
	for _, cmd := range t.Commands {
		if r := c.Execute(cmd); r.Error {
			return nil, fmt.Errorf("template %s: %s: %s", id, cmd, r.Output)
		}
	}
	c.Settle()
	c.CommandCount = 0
	return c, nil
}
