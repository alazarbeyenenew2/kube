package content

import "strings"

// Reference solutions for Module 12 (observability and troubleshooting).

const shopServiceFixed = `apiVersion: v1
kind: Service
metadata:
  name: shop
spec:
  selector:
    app: shop
  ports:
    - port: 80
      targetPort: 80
`

const checkoutBroken = `apiVersion: apps/v1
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

var checkoutFixed = strings.NewReplacer("path: /readyz", "path: /ready", "app: check-out", "app: checkout").Replace(checkoutBroken)

func init() {
	for k, v := range map[string]map[string][]step{
		"events-and-describe": {
			"find-warnings": {c("kubectl set image deployment/web nginx=nginx:1.27")},
		},
		"logs-and-crashloops": {
			"fix-config-crash": {c("kubectl set env deployment/api APP_MODE=production")},
			"fix-bad-release":  {c("kubectl set image deployment/payments transaction-service=kubelab/transaction-service:1.0")},
		},
		"pending-pods": {
			"fix-pending": {c("kubectl uncordon worker-2")},
		},
		"service-and-resource-problems": {
			"fix-selector": {{file: "shop-service.yaml", contents: shopServiceFixed}},
		},
	} {
		exerciseSolutions[k] = v
	}
	for k, v := range map[string][]step{
		"incident-checkout": {
			c("kubectl delete configmap checkout-config -n shop"),
			c("kubectl create configmap checkout-config -n shop --from-literal=APP_MODE=production"),
			{file: "checkout.yaml", contents: checkoutFixed},
		},
		"after-maintenance": {c("kubectl uncordon worker-2")},
	} {
		challengeSolutions[k] = v
	}
}
