package content

import (
	"strings"

	sim "kubelab/internal/simulator"
)

// Reference solutions for Module 13 (production project).

const bankSecret = "kubectl create secret generic bank-secrets -n bank --from-literal=POSTGRES_PASSWORD=pw --from-literal=DB_PASSWORD=pw --from-literal=JWT_SECRET=jwt"

var (
	redisServiceFixed  = strings.Replace(sim.BankManifest("redis-service.yaml"), "app: redis-cache", "app: redis", 1)
	txIngressFixed     = strings.Replace(sim.BankManifest("transactions-ingress.yaml"), "        - podSelector:\n            matchLabels:\n              app: auth\n", "        - podSelector:\n            matchLabels:\n              app: auth\n        - podSelector:\n            matchLabels:\n              app: gateway\n", 1)
	notificationsSetup = []step{
		c("kubectl create serviceaccount notifications -n bank"),
		c("kubectl create role configmap-reader -n bank --verb=get,list,watch --resource=configmaps"),
		c("kubectl create rolebinding notifications-configmaps -n bank --role=configmap-reader --serviceaccount=bank:notifications"),
		c("kubectl set serviceaccount deployment/notifications notifications -n bank"),
	}
)

func init() {
	for k, v := range map[string]map[string][]step{
		"project-brief": {
			"bank-config": {c("kubectl create namespace bank"), c("kubectl apply -f bank-config.yaml"), c(bankSecret)},
		},
		"data-tier": {
			"deploy-data": {c("kubectl apply -f data.yaml")},
		},
		"backend-services": {
			"deploy-services": {{file: "services.yaml", contents: sim.BankServicesManifest(true, "")}},
		},
		"edge-scaling-access": {
			"expose-gateway":         {c("kubectl apply -f gateway.yaml"), c(`kubectl create ingress bank -n bank --class=nginx --rule="bank.example.com/*=gateway:80"`)},
			"autoscale-gateway":      {c("kubectl autoscale deployment gateway -n bank --min=2 --max=5 --cpu-percent=70")},
			"notifications-identity": notificationsSetup,
		},
		"release-drill": {
			"drill": {c("kubectl set image deployment/transactions -n bank transactions=kubelab/transaction-service:1.1"), settle(), c("kubectl rollout undo deployment/transactions -n bank")},
		},
	} {
		exerciseSolutions[k] = v
	}
	deploy := []step{
		c("kubectl create namespace bank"),
		c("kubectl apply -f bank-config.yaml"),
		c(bankSecret),
		c("kubectl apply -f data.yaml"),
		{file: "services.yaml", contents: sim.BankServicesManifest(true, "")},
		c("kubectl apply -f gateway.yaml"),
		c(`kubectl create ingress bank -n bank --class=nginx --rule="bank.example.com/*=gateway:80"`),
		c("kubectl autoscale deployment gateway -n bank --min=2 --max=5 --cpu-percent=70"),
	}
	challengeSolutions["bank-deploy"] = append(deploy, notificationsSetup...)
	challengeSolutions["bank-incident"] = []step{
		{file: "redis-service.yaml", contents: redisServiceFixed},
		{file: "transactions-ingress.yaml", contents: txIngressFixed},
		c("kubectl rollout undo deployment/transactions -n bank"),
	}
}
