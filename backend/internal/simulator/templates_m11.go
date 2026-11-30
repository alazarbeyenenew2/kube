package simulator

// Lab templates for Module 11 (Helm).

const shopValuesYAML = `# Values for the shop release. Anything not set here keeps the chart's default.
replicaCount: 3

service:
  type: NodePort

resources:
  requests:
    cpu: 50m
    memory: 32Mi
`

func init() {
	addRepo := "helm repo add kubelab https://charts.kubelab.test"
	for id, t := range map[string]LabTemplate{
		"helm-start": {Description: "An empty cluster and a Helm client without any chart repositories."},
		"helm-values": {Description: "The kubelab chart repository is added, and shop-values.yaml is ready in the editor.",
			Files:    map[string]string{"shop-values.yaml": shopValuesYAML},
			Commands: []string{addRepo}},
		"helm-installed": {Description: "Release shop of kubelab/webapp 0.1.0 with three replicas.",
			Commands: []string{addRepo, "helm install shop kubelab/webapp --version 0.1.0 --set replicaCount=3"}},
		"helm-releases": {Description: "Two releases: shop in default and old-demo in the demo namespace.",
			Commands: []string{addRepo, "helm install shop kubelab/webapp", "helm install old-demo kubelab/webapp -n demo --create-namespace --set replicaCount=1"}},
		"helm-catalog": {Description: "The kubelab chart repository is added; nothing is installed yet.",
			Commands: []string{addRepo}},
		"helm-bad-upgrade": {Description: "Release shop: revision 1 worked, revision 2 set an image tag that doesn't exist.",
			Commands: []string{addRepo, "helm install shop kubelab/webapp --version 0.1.0", "helm upgrade shop kubelab/webapp --version 0.1.0 --set image.tag=1.99"}},
	} {
		t.ID = id
		labTemplates[id] = t
	}
}
