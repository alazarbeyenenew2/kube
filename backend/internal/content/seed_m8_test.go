package content

import "strings"

// Reference solutions for Module 8 (health checks and autoscaling).

const slowAPIWithStartup = `apiVersion: apps/v1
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
          startupProbe:
            httpGet:
              path: /healthz
              port: 8080
            periodSeconds: 10
            failureThreshold: 12
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
            periodSeconds: 10
            failureThreshold: 3
`

const apiWithProbes = `apiVersion: apps/v1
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
          readinessProbe:
            httpGet:
              path: /ready
              port: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
`

var reportsFixed = strings.NewReplacer("name: slow-api", "name: reports", "app: slow-api", "app: reports", "replicas: 1", "replicas: 2").Replace(slowAPIWithStartup)

func init() {
	for k, v := range map[string]map[string][]step{
		"liveness-probes": {
			"apply-liveness": {c("kubectl apply -f liveness.yaml")},
			"break-liveness": {c("kubectl exec liveness -- rm /tmp/healthy")},
		},
		"readiness-probes": {
			"fix-dependency": {c("kubectl apply -f orders-db.yaml")},
		},
		"startup-probes": {
			"add-startup-probe": {{file: "slow-api.yaml", contents: slowAPIWithStartup}},
		},
		"horizontal-pod-autoscaler": {
			"create-hpa":    {c("kubectl autoscale deployment web --min=2 --max=8 --cpu-percent=50")},
			"add-requests":  {c("kubectl set resources deployment/web --requests=cpu=100m --limits=cpu=500m")},
			"generate-load": {c("kubectl run load --image=kubelab/load-generator:1.0 -- http://web")},
		},
	} {
		exerciseSolutions[k] = v
	}
	for k, v := range map[string][]step{
		"probe-the-api": {{file: "api.yaml", contents: apiWithProbes}},
		"autoscale-checkout": {
			c("kubectl autoscale deployment checkout --min=2 --max=6 --cpu-percent=60"),
			c("kubectl set resources deployment/checkout --requests=cpu=100m"),
		},
		"slow-start-rescue": {{file: "reports.yaml", contents: reportsFixed}},
	} {
		challengeSolutions[k] = v
	}
}
