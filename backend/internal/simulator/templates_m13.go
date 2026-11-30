package simulator

import "strings"

// Lab templates for Module 13: the Kubelab Bank production project. Each
// lesson starts where the previous one ended.

const bankConfigYAML = `apiVersion: v1
kind: ConfigMap
metadata:
  name: bank-config
  namespace: bank
data:
  APP_ENV: production
  DATABASE_URL: postgres://bank@postgres:5432/bank
  REDIS_URL: redis://redis:6379
  AMQP_URL: amqp://rabbitmq:5672
  AUTH_URL: http://auth:8080
  TRANSACTIONS_URL: http://transactions:8080
`

const bankDataYAML = `# PostgreSQL: a StatefulSet with its own volume, behind a headless Service.
apiVersion: v1
kind: Service
metadata:
  name: postgres
  namespace: bank
spec:
  clusterIP: None
  selector:
    app: postgres
  ports:
    - port: 5432
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: postgres
  namespace: bank
spec:
  serviceName: postgres
  replicas: 1
  selector:
    matchLabels:
      app: postgres
  template:
    metadata:
      labels:
        app: postgres
    spec:
      containers:
        - name: postgres
          image: postgres:16
          env:
            - name: POSTGRES_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: bank-secrets
                  key: POSTGRES_PASSWORD
          ports:
            - containerPort: 5432
          readinessProbe:
            tcpSocket:
              port: 5432
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              memory: 256Mi
          volumeMounts:
            - name: data
              mountPath: /var/lib/postgresql/data
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 2Gi
---
# Redis: a cache, so a Deployment without persistent storage is fine.
apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis
  namespace: bank
spec:
  replicas: 1
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
        - name: redis
          image: redis:7
          ports:
            - containerPort: 6379
          readinessProbe:
            tcpSocket:
              port: 6379
          resources:
            requests:
              cpu: 50m
              memory: 32Mi
            limits:
              memory: 64Mi
---
apiVersion: v1
kind: Service
metadata:
  name: redis
  namespace: bank
spec:
  selector:
    app: redis
  ports:
    - port: 6379
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: rabbitmq
  namespace: bank
spec:
  replicas: 1
  selector:
    matchLabels:
      app: rabbitmq
  template:
    metadata:
      labels:
        app: rabbitmq
    spec:
      containers:
        - name: rabbitmq
          image: rabbitmq:3
          ports:
            - containerPort: 5672
          readinessProbe:
            tcpSocket:
              port: 5672
          resources:
            requests:
              cpu: 100m
              memory: 192Mi
            limits:
              memory: 256Mi
---
apiVersion: v1
kind: Service
metadata:
  name: rabbitmq
  namespace: bank
spec:
  selector:
    app: rabbitmq
  ports:
    - port: 5672
`

// bankServiceYAML renders one backend service. secret adds envFrom the bank-secrets Secret.
func bankServiceYAML(name, image string, secret bool, sa string) string {
	envFrom := "            - configMapRef:\n                name: bank-config\n"
	if secret {
		envFrom += "            - secretRef:\n                name: bank-secrets\n"
	}
	saLine := ""
	if sa != "" {
		saLine = "      serviceAccountName: " + sa + "\n"
	}
	return strings.NewReplacer("NAME", name, "IMAGE", image, "ENVFROM\n", envFrom, "SA\n", saLine).Replace(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: NAME
  namespace: bank
spec:
  replicas: 2
  selector:
    matchLabels:
      app: NAME
  template:
    metadata:
      labels:
        app: NAME
    spec:
SA
      containers:
        - name: NAME
          image: IMAGE
          ports:
            - containerPort: 8080
          envFrom:
ENVFROM
          readinessProbe:
            httpGet:
              path: /ready
              port: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
          resources:
            requests:
              cpu: 100m
              memory: 64Mi
            limits:
              cpu: 500m
              memory: 128Mi
---
apiVersion: v1
kind: Service
metadata:
  name: NAME
  namespace: bank
spec:
  selector:
    app: NAME
  ports:
    - port: 8080
`)
}

// bankServices: transactions deliberately lacks the Secret (DB_PASSWORD) in the starter files.
func bankServices(txSecret bool, notifySA string) string {
	return "# The three backend services. Each reads bank-config; auth also needs bank-secrets.\n" +
		bankServiceYAML("auth", "kubelab/auth-service:1.0", true, "") + "---\n" +
		bankServiceYAML("transactions", "kubelab/transaction-service:1.0", txSecret, "") + "---\n" +
		bankServiceYAML("notifications", "kubelab/notification-service:1.0", false, notifySA)
}

const bankGatewayYAML = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: gateway
  namespace: bank
spec:
  replicas: 2
  selector:
    matchLabels:
      app: gateway
  template:
    metadata:
      labels:
        app: gateway
    spec:
      containers:
        - name: gateway
          image: kubelab/api-gateway:1.0
          ports:
            - containerPort: 8080
          envFrom:
            - configMapRef:
                name: bank-config
          readinessProbe:
            httpGet:
              path: /ready
              port: 8080
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
          resources:
            requests:
              cpu: 100m
              memory: 64Mi
            limits:
              cpu: 500m
              memory: 128Mi
---
apiVersion: v1
kind: Service
metadata:
  name: gateway
  namespace: bank
spec:
  selector:
    app: gateway
  ports:
    - port: 80
      targetPort: 8080
`

const bankIngressYAML = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: bank
  namespace: bank
spec:
  ingressClassName: nginx
  rules:
    - host: bank.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: gateway
                port:
                  number: 80
`

const bankSecretCmd = "kubectl create secret generic bank-secrets -n bank --from-literal=POSTGRES_PASSWORD=pg-lab-pass --from-literal=DB_PASSWORD=pg-lab-pass --from-literal=JWT_SECRET=jwt-lab-secret"

const brokenRedisService = `apiVersion: v1
kind: Service
metadata:
  name: redis
  namespace: bank
spec:
  selector:
    app: redis-cache
  ports:
    - port: 6379
`

const txOnlyFromAuthPolicy = `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: transactions-ingress
  namespace: bank
spec:
  podSelector:
    matchLabels:
      app: transactions
  ingress:
    - from:
        - podSelector:
            matchLabels:
              app: auth
      ports:
        - port: 8080
`

func init() {
	base := []string{"kubectl apply -f ingress-nginx.yaml"}
	configured := withCommands(base, "kubectl create namespace bank", "kubectl apply -f bank-config.yaml", bankSecretCmd)
	data := withCommands(configured, "kubectl apply -f data.yaml")
	services := withCommands(data, "kubectl apply -f services.yaml")
	live := withCommands(services, "kubectl apply -f gateway.yaml", "kubectl apply -f ingress.yaml")
	files := func(extra map[string]string) map[string]string {
		m := map[string]string{"ingress-nginx.yaml": IngressNginxManifest, "bank-config.yaml": bankConfigYAML, "data.yaml": bankDataYAML}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	fixedServices := bankServices(true, "")
	for id, t := range map[string]LabTemplate{
		"bank-start": {Description: "A clean cluster with ingress-nginx, and the Kubelab Bank configuration manifest.",
			Files: files(nil), Commands: base},
		"bank-configured": {Description: "The bank namespace with its ConfigMap and Secret, plus the data tier manifest.",
			Files: files(nil), Commands: configured},
		"bank-data": {Description: "PostgreSQL, Redis and RabbitMQ running in bank, plus the backend services manifest.",
			Files: files(map[string]string{"services.yaml": bankServices(false, "")}), Commands: data},
		"bank-services": {Description: "The data tier and the auth, transactions and notifications services running, plus the gateway manifest.",
			Files: files(map[string]string{"services.yaml": fixedServices, "gateway.yaml": bankGatewayYAML}), Commands: services},
		"bank-live": {Description: "The whole bank running behind bank.example.com.",
			Files: files(map[string]string{"services.yaml": fixedServices, "gateway.yaml": bankGatewayYAML, "ingress.yaml": bankIngressYAML}), Commands: live},
		"bank-blank": {Description: "A clean cluster with ingress-nginx and the bank's starter manifests (incomplete on purpose).",
			Files: files(map[string]string{"services.yaml": bankServices(false, ""), "gateway.yaml": bankGatewayYAML}), Commands: base},
		"bank-incident": {Description: "The bank in production, after an eventful night.",
			Files: files(map[string]string{"services.yaml": fixedServices, "gateway.yaml": bankGatewayYAML, "ingress.yaml": bankIngressYAML,
				"redis-service.yaml": brokenRedisService, "transactions-ingress.yaml": txOnlyFromAuthPolicy}),
			Commands: withCommands(live, "kubectl apply -f redis-service.yaml", "kubectl apply -f transactions-ingress.yaml",
				"kubectl set image deployment/transactions -n bank transactions=kubelab/transaction-service:1.1")},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}

// BankServicesManifest returns services.yaml; txSecret adds bank-secrets to
// transactions (the fix learners make), notifySA sets notifications' ServiceAccount.
func BankServicesManifest(txSecret bool, notifySA string) string {
	return bankServices(txSecret, notifySA)
}

// BankManifest returns one of the capstone's other manifests by file name.
func BankManifest(name string) string {
	return map[string]string{"redis-service.yaml": brokenRedisService, "transactions-ingress.yaml": txOnlyFromAuthPolicy}[name]
}
