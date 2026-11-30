package simulator

// Lab templates for Module 9 (Ingress and external access).

// IngressNginxManifest is a trimmed-down version of the ingress-nginx
// "deploy.yaml": the real one adds RBAC, a ConfigMap and admission webhooks.
const IngressNginxManifest = `# Trimmed-down ingress-nginx install (the real deploy.yaml also has RBAC,
# a ConfigMap and admission webhooks).
apiVersion: v1
kind: Namespace
metadata:
  name: ingress-nginx
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ingress-nginx-controller
  namespace: ingress-nginx
spec:
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: ingress-nginx
  template:
    metadata:
      labels:
        app.kubernetes.io/name: ingress-nginx
    spec:
      containers:
        - name: controller
          image: registry.k8s.io/ingress-nginx/controller:v1.11.2
          ports:
            - containerPort: 80
            - containerPort: 443
          readinessProbe:
            httpGet:
              path: /healthz
              port: 10254
---
apiVersion: v1
kind: Service
metadata:
  name: ingress-nginx-controller
  namespace: ingress-nginx
spec:
  type: LoadBalancer
  selector:
    app.kubernetes.io/name: ingress-nginx
  ports:
    - name: http
      port: 80
      targetPort: 80
    - name: https
      port: 443
      targetPort: 443
---
apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata:
  name: nginx
spec:
  controller: k8s.io/ingress-nginx
`

const shopRootIngress = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  ingressClassName: nginx
  rules:
    - host: shop.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: web
                port:
                  number: 80
`

const shopFullIngress = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  ingressClassName: nginx
  rules:
    - host: shop.example.com
      http:
        paths:
          - path: /api
            pathType: Prefix
            backend:
              service:
                name: api
                port:
                  number: 80
          - path: /
            pathType: Prefix
            backend:
              service:
                name: web
                port:
                  number: 80
`

const brokenShopIngress = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  ingressClassName: nginx-public
  rules:
    - host: shop.example.com
      http:
        paths:
          - path: /api
            pathType: Exact
            backend:
              service:
                name: api
                port:
                  number: 80
          - path: /
            pathType: Prefix
            backend:
              service:
                name: web
                port:
                  number: 3000
`

// Demo certificates: the lab's trust store contains "KubeLab Lab CA", so
// certificates it issued are trusted by curl in the terminal.
const shopCert = `-----BEGIN CERTIFICATE-----
kubelab-cert CN=shop.example.com SAN=shop.example.com ISSUER=KubeLab Lab CA
MIIDkzCCAnugAwIBAgIUfakeKubeLabDemoCertificateOnlyForTheSimulator
-----END CERTIFICATE-----
`

const shopKey = `-----BEGIN PRIVATE KEY-----
MIIEvAIBADANBgkqhkiG9w0BAQEFAASCBKYwggSiAgEAAoIBAQDfakeKubeLabDemoKey
-----END PRIVATE KEY-----
`

var shopAppsCommands = []string{
	"kubectl create deployment web --image=kubelab/web-frontend:1.0 --replicas=2 --port=3000",
	"kubectl expose deployment web --port=80 --target-port=3000",
	"kubectl create deployment api --image=kubelab/hello-api:1.0 --replicas=2 --port=8080",
	"kubectl set env deployment/api APP_MODE=production",
	"kubectl expose deployment api --port=80 --target-port=8080",
}

func withCommands(base []string, more ...string) []string {
	return append(append([]string{}, base...), more...)
}

func init() {
	for id, t := range map[string]LabTemplate{
		"exposure-basics": {Description: "A web Deployment with two nginx replicas behind a ClusterIP Service.",
			Commands: []string{"kubectl create deployment web --image=nginx:1.27 --replicas=2 --port=80", "kubectl expose deployment web --port=80"}},
		"shop-apps": {Description: "A shop frontend and API behind ClusterIP Services, plus manifests for an Ingress and the ingress-nginx controller.",
			Files:    map[string]string{"ingress-nginx.yaml": IngressNginxManifest, "shop-ingress.yaml": shopRootIngress},
			Commands: shopAppsCommands},
		"routing-lab": {Description: "ingress-nginx, a shop frontend and API, a blog, and an Ingress that routes everything to the frontend.",
			Files: map[string]string{"ingress-nginx.yaml": IngressNginxManifest, "shop-ingress.yaml": shopRootIngress},
			Commands: withCommands(shopAppsCommands, "kubectl apply -f ingress-nginx.yaml", "kubectl apply -f shop-ingress.yaml",
				"kubectl create deployment blog --image=httpd:2.4 --port=80", "kubectl expose deployment blog --port=80")},
		"tls-lab": {Description: "The shop behind ingress-nginx on plain HTTP, with a certificate and key for shop.example.com.",
			Files:    map[string]string{"ingress-nginx.yaml": IngressNginxManifest, "shop-ingress.yaml": shopFullIngress, "tls.crt": shopCert, "tls.key": shopKey},
			Commands: withCommands(shopAppsCommands, "kubectl apply -f ingress-nginx.yaml", "kubectl apply -f shop-ingress.yaml")},
		"two-sites": {Description: "ingress-nginx and two Deployments, store and blog, that nobody can reach yet.",
			Files: map[string]string{"ingress-nginx.yaml": IngressNginxManifest},
			Commands: []string{"kubectl apply -f ingress-nginx.yaml", "kubectl create deployment store --image=kubelab/web-frontend:1.0 --replicas=2 --port=3000",
				"kubectl create deployment blog --image=httpd:2.4 --port=80"}},
		"broken-ingress": {Description: "The shop behind ingress-nginx with an Ingress that routes nothing correctly.",
			Files:    map[string]string{"ingress-nginx.yaml": IngressNginxManifest, "shop-ingress.yaml": brokenShopIngress},
			Commands: withCommands(shopAppsCommands, "kubectl apply -f ingress-nginx.yaml", "kubectl apply -f shop-ingress.yaml")},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}
