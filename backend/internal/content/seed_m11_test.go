package content

// Reference solutions for Module 11 (Helm).

func init() {
	for k, v := range map[string]map[string][]step{
		"what-helm-solves": {
			"add-repo": {c("helm repo add kubelab https://charts.kubelab.test")},
		},
		"templates-and-values": {
			"install-with-values": {c("helm install shop kubelab/webapp -f shop-values.yaml")},
		},
		"upgrade-and-rollback": {
			"upgrade-chart": {c("helm upgrade shop kubelab/webapp --version 0.2.0 --reuse-values")},
			"bad-upgrade":   {c("helm upgrade shop kubelab/webapp --reuse-values --set image.tag=1.99"), settle(), c("helm rollback shop 2")},
		},
		"release-management": {
			"uninstall": {c("helm uninstall old-demo -n demo")},
		},
	} {
		exerciseSolutions[k] = v
	}
	for k, v := range map[string][]step{
		"helm-catalog": {
			c("helm install catalog kubelab/webapp --version 0.1.0 -n catalog --create-namespace --set replicaCount=3 --set service.type=NodePort"),
			c("helm upgrade catalog kubelab/webapp --version 0.2.0 -n catalog --reuse-values"),
		},
		"helm-rollback-drill": {c("helm rollback shop 1")},
	} {
		challengeSolutions[k] = v
	}
}
