package content

// Reference solutions for Module 10 (RBAC and security).

const restrictedAPI = `apiVersion: apps/v1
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
      securityContext:
        runAsNonRoot: true
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: web
          image: nginxinc/nginx-unprivileged:1.27
          ports:
            - containerPort: 8080
          securityContext:
            allowPrivilegeEscalation: false
            capabilities:
              drop: ["ALL"]
`

const webAllowAll = `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: web-allow-all
  namespace: shop
spec:
  podSelector:
    matchLabels:
      app: web
  ingress:
    - {}
`

const dbAllowAPI = `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: db-allow-api
  namespace: shop
spec:
  podSelector:
    matchLabels:
      app: db
  ingress:
    - from:
        - podSelector:
            matchLabels:
              app: api
      ports:
        - port: 6379
`

func init() {
	for k, v := range map[string]map[string][]step{
		"authn-and-serviceaccounts": {
			"create-sa": {c("kubectl create serviceaccount ci-bot -n dev")},
		},
		"roles-and-bindings": {
			"apply-role":  {c("kubectl apply -f pod-reader.yaml")},
			"from-inside": {c("kubectl apply -f toolbox.yaml")},
			"bind-view":   {c("kubectl create rolebinding ci-bot-view -n dev --clusterrole=view --serviceaccount=dev:ci-bot")},
		},
		"security-contexts": {
			"fix-api": {{file: "api.yaml", contents: restrictedAPI}},
		},
		"network-policies": {
			"default-deny":     {c("kubectl apply -f default-deny.yaml")},
			"allow-web-to-api": {c("kubectl apply -f api-allow-web.yaml")},
			"public-web":       {{file: "web-allow-all.yaml", contents: webAllowAll}},
		},
	} {
		exerciseSolutions[k] = v
	}
	for k, v := range map[string][]step{
		"read-only-bot": {
			c("kubectl create serviceaccount pod-viewer -n dev"),
			c("kubectl create role pod-reader -n dev --verb=get,list,watch --resource=pods,pods/log"),
			c("kubectl create rolebinding pod-viewer-binding -n dev --role=pod-reader --serviceaccount=dev:pod-viewer"),
		},
		"lock-down-payments": {
			{file: "api.yaml", contents: restrictedAPI},
			c("kubectl delete service api -n payments"),
			c("kubectl expose deployment api -n payments --port=80 --target-port=8080"),
		},
		"isolate-database": {{file: "db-allow-api.yaml", contents: dbAllowAPI}},
	} {
		challengeSolutions[k] = v
	}
}
