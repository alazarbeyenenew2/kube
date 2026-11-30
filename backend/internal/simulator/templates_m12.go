package simulator

// Lab templates for Module 12 (observability and troubleshooting).

const shopServiceTypo = `apiVersion: v1
kind: Service
metadata:
  name: shop
spec:
  selector:
    app: shopp
  ports:
    - port: 80
      targetPort: 80
`

const checkoutYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: checkout
  namespace: shop
spec:
  replicas: 2
  selector:
    matchLabels:
      app: checkout
  template:
    metadata:
      labels:
        app: checkout
    spec:
      containers:
        - name: checkout
          image: kubelab/hello-api:1.0
          ports:
            - containerPort: 8080
          env:
            - name: APP_MODE
              valueFrom:
                configMapKeyRef:
                  name: checkout-config
                  key: APP_MODE
          readinessProbe:
            httpGet:
              path: /readyz
              port: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: checkout
  namespace: shop
spec:
  selector:
    app: check-out
  ports:
    - port: 80
      targetPort: 8080
`

func init() {
	for id, t := range map[string]LabTemplate{
		"events-lab": {Description: "A web Deployment whose new image tag doesn't exist, and a healthy cache.",
			Commands: []string{"kubectl create deployment cache --image=redis:7", "kubectl create deployment web --image=nginx:1.277 --replicas=2"}},
		"crashloops": {Description: "Two Deployments in CrashLoopBackOff for different reasons.",
			Commands: []string{"kubectl create deployment api --image=kubelab/hello-api:1.0", "kubectl create deployment payments --image=kubelab/transaction-service:1.1",
				"kubectl set env deployment/payments DB_PASSWORD=lab-only"}},
		"pending-lab": {Description: "worker-2 is cordoned, and a Deployment can't find room for its Pods.",
			Commands: []string{"kubectl cordon worker-2", "kubectl create deployment big --image=nginx:1.27 --replicas=3", "kubectl set resources deployment/big --requests=cpu=800m"}},
		"svc-selector": {Description: "A shop Deployment whose Service selects nothing, and a client Pod.",
			Files:    map[string]string{"shop-service.yaml": shopServiceTypo},
			Commands: []string{"kubectl create deployment shop --image=nginx:1.27 --replicas=2 --port=80", "kubectl apply -f shop-service.yaml", "kubectl run client --image=busybox:1.36 -- sleep 3600"}},
		"incident-checkout": {Description: "The checkout service in the shop namespace is down; several things are wrong.",
			Files: map[string]string{"checkout.yaml": checkoutYAML},
			Commands: []string{"kubectl create namespace shop", "kubectl create configmap checkout-config -n shop --from-literal=app_mode=production",
				"kubectl apply -f checkout.yaml", "kubectl run client -n shop --image=busybox:1.36 -- sleep 3600"}},
		"maintenance": {Description: "After node maintenance, the web Deployment can only run part of its replicas.",
			Commands: []string{"kubectl cordon worker-2", "kubectl create deployment reserved --image=nginx:1.27", "kubectl set resources deployment/reserved --requests=cpu=1200m",
				"kubectl create deployment web --image=nginx:1.27 --replicas=3", "kubectl set resources deployment/web --requests=cpu=300m"}},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}
