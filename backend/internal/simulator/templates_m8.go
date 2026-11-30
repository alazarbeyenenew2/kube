package simulator

// Lab templates for Module 8 (health checks and autoscaling).

const livenessPodYAML = `apiVersion: v1
kind: Pod
metadata:
  name: liveness
spec:
  containers:
    - name: app
      image: busybox
      # Creates /tmp/healthy when the container starts, then keeps running.
      args: ["sh", "-c", "touch /tmp/healthy && sleep 3600"]
      livenessProbe:
        exec:
          command: ["cat", "/tmp/healthy"]
        periodSeconds: 5
        failureThreshold: 3
`

const ordersAPIYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: orders
spec:
  replicas: 2
  selector:
    matchLabels:
      app: orders
  template:
    metadata:
      labels:
        app: orders
    spec:
      containers:
        - name: orders-api
          image: kubelab/orders-api:1.0
          env:
            - name: DB_HOST
              value: orders-db
          ports:
            - containerPort: 8080
          readinessProbe:
            httpGet:
              path: /ready
              port: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: orders
spec:
  selector:
    app: orders
  ports:
    - port: 80
      targetPort: 8080
`

const ordersDBYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: orders-db
spec:
  replicas: 1
  selector:
    matchLabels:
      app: orders-db
  template:
    metadata:
      labels:
        app: orders-db
    spec:
      containers:
        - name: postgres
          image: postgres:16
          env:
            - name: POSTGRES_PASSWORD
              value: lab-only-password
          ports:
            - containerPort: 5432
---
apiVersion: v1
kind: Service
metadata:
  name: orders-db
spec:
  selector:
    app: orders-db
  ports:
    - port: 5432
`

const slowAPIYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: slow-api
spec:
  replicas: 1
  selector:
    matchLabels:
      app: slow-api
  template:
    metadata:
      labels:
        app: slow-api
    spec:
      containers:
        - name: api
          image: kubelab/slow-api:1.0
          ports:
            - containerPort: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
            periodSeconds: 10
            failureThreshold: 3
`

const apiNoProbesYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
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
          image: kubelab/orders-api:1.0
          env:
            - name: DB_HOST
              value: orders-db
          ports:
            - containerPort: 8080
`

const reportsYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: reports
spec:
  replicas: 2
  selector:
    matchLabels:
      app: reports
  template:
    metadata:
      labels:
        app: reports
    spec:
      containers:
        - name: reports
          image: kubelab/slow-api:1.0
          ports:
            - containerPort: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
`

func init() {
	for id, t := range map[string]LabTemplate{
		"probes-liveness": {Description: "A manifest for a Pod with an exec liveness probe, ready to apply.",
			Files: map[string]string{"liveness.yaml": livenessPodYAML}},
		"orders-readiness": {Description: "An orders API with readiness and liveness probes whose database hasn't been deployed yet.",
			Files:    map[string]string{"orders.yaml": ordersAPIYAML, "orders-db.yaml": ordersDBYAML},
			Commands: []string{"kubectl apply -f orders.yaml"}},
		"slow-start": {Description: "A slow-starting API whose liveness probe kills it before it is up.",
			Files:    map[string]string{"slow-api.yaml": slowAPIYAML},
			Commands: []string{"kubectl apply -f slow-api.yaml"}},
		"hpa-web": {Description: "A two-replica web Deployment without resource requests, behind a Service.",
			Commands: []string{"kubectl create deployment web --image=nginx:1.27 --replicas=2 --port=80", "kubectl expose deployment web --port=80"}},
		"api-no-probes": {Description: "An API and its database, running without any probes.",
			Files:    map[string]string{"api.yaml": apiNoProbesYAML, "orders-db.yaml": ordersDBYAML},
			Commands: []string{"kubectl apply -f orders-db.yaml", "kubectl apply -f api.yaml", "kubectl expose deployment api --port=80 --target-port=8080"}},
		"checkout-load": {Description: "A checkout Deployment under steady load from a load generator, without any autoscaling.",
			Commands: []string{"kubectl create deployment checkout --image=nginx:1.27 --replicas=2 --port=80", "kubectl expose deployment checkout --port=80",
				"kubectl run load --image=kubelab/load-generator:1.0 -- http://checkout"}},
		"reports-crashloop": {Description: "A slow-starting reports service stuck in CrashLoopBackOff because of its liveness probe.",
			Files:    map[string]string{"reports.yaml": reportsYAML},
			Commands: []string{"kubectl apply -f reports.yaml"}},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}
