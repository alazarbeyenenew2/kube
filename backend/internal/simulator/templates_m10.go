package simulator

import "strings"

// Lab templates for Module 10 (RBAC and security).

const toolboxPodYAML = `apiVersion: v1
kind: Pod
metadata:
  name: toolbox
  namespace: dev
spec:
  serviceAccountName: ci-bot
  containers:
    - name: kubectl
      image: bitnami/kubectl:1.31
      command: ["sleep", "infinity"]
`

const podReaderRoleYAML = `apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: pod-reader
  namespace: dev
rules:
  - apiGroups: [""]          # "" is the core group: pods, services, secrets...
    resources: ["pods", "pods/log"]
    verbs: ["get", "list", "watch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: ci-bot-reads-pods
  namespace: dev
subjects:
  - kind: ServiceAccount
    name: ci-bot
    namespace: dev
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: pod-reader
`

const paymentsAPIYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  namespace: payments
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
        - name: web
          image: nginx:1.27
          ports:
            - containerPort: 80
`

const netpolAppsCommands = `kubectl create namespace shop
kubectl create deployment web -n shop --image=nginx:1.27 --replicas=2 --port=80
kubectl expose deployment web -n shop --port=80
kubectl create deployment api -n shop --image=kubelab/hello-api:1.0 --replicas=2 --port=8080
kubectl set env deployment/api -n shop APP_MODE=production
kubectl expose deployment api -n shop --port=80 --target-port=8080
kubectl create deployment db -n shop --image=redis:7 --port=6379
kubectl expose deployment db -n shop --port=6379
kubectl run debug --image=busybox:1.36 -- sleep 3600`

const defaultDenyYAML = `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-ingress
  namespace: shop
spec:
  podSelector: {}          # every Pod in the namespace
  policyTypes:
    - Ingress              # ...is isolated for incoming traffic; no rules = nothing allowed
`

const webToAPIYAML = `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: api-allow-web
  namespace: shop
spec:
  podSelector:
    matchLabels:
      app: api
  ingress:
    - from:
        - podSelector:
            matchLabels:
              app: web
      ports:
        - protocol: TCP
          port: 8080
`

func lines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func init() {
	devCommands := []string{"kubectl create namespace dev", "kubectl create deployment web -n dev --image=nginx:1.27 --replicas=2 --port=80",
		"kubectl create configmap app-config -n dev --from-literal=MODE=dev", "kubectl create secret generic db-creds -n dev --from-literal=password=s3cr3t"}
	for id, t := range map[string]LabTemplate{
		"rbac-dev": {Description: "A dev namespace with a web Deployment, a ConfigMap and a Secret.",
			Commands: devCommands},
		"rbac-roles": {Description: "The dev namespace and a ci-bot ServiceAccount without any permissions, plus Role and Pod manifests.",
			Files:    map[string]string{"pod-reader.yaml": podReaderRoleYAML, "toolbox.yaml": toolboxPodYAML},
			Commands: withCommands(devCommands, "kubectl create serviceaccount ci-bot -n dev")},
		"secure-workloads": {Description: "A payments namespace that enforces the restricted Pod Security Standard, and a Deployment manifest that breaks it.",
			Files: map[string]string{"api.yaml": paymentsAPIYAML},
			Commands: []string{"kubectl create namespace payments", "kubectl label namespace payments pod-security.kubernetes.io/enforce=restricted",
				"kubectl apply -f api.yaml"}},
		"netpol-lab": {Description: "A shop namespace with web, api and db, a debug Pod in default, and NetworkPolicy manifests.",
			Files:    map[string]string{"default-deny.yaml": defaultDenyYAML, "api-allow-web.yaml": webToAPIYAML},
			Commands: lines(netpolAppsCommands)},
		"rbac-monitoring": {Description: "dev and staging namespaces with workloads, and a monitoring namespace.",
			Commands: withCommands(devCommands, "kubectl create namespace staging", "kubectl create deployment web -n staging --image=nginx:1.27",
				"kubectl create namespace monitoring")},
		"payments-restricted": {Description: "The payments namespace enforces the restricted Pod Security Standard; its api Deployment can't create any Pods.",
			Files: map[string]string{"api.yaml": paymentsAPIYAML},
			Commands: []string{"kubectl create namespace payments", "kubectl label namespace payments pod-security.kubernetes.io/enforce=restricted",
				"kubectl apply -f api.yaml", "kubectl expose deployment api -n payments --port=80", "kubectl run client --image=busybox:1.36 -- sleep 3600"}},
		"netpol-challenge": {Description: "A shop namespace with web, api and a Redis db that every Pod in the cluster can reach.",
			Commands: lines(netpolAppsCommands)},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}
