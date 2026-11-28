package simulator

import (
	"fmt"
	"sort"
)

// LabTemplate is a reproducible starting state for a lab.
type LabTemplate struct {
	ID          string
	Description string
	Files       map[string]string
	Commands    []string
}

var labTemplates = map[string]LabTemplate{
	"empty": {ID: "empty", Description: "A fresh cluster with one control-plane node and two workers."},
	"pod-nginx": {ID: "pod-nginx", Description: "A running nginx Pod to inspect.",
		Commands: []string{"kubectl run nginx --image=nginx:1.27 --port=80"}},
	"deployment-web": {ID: "deployment-web", Description: "A web Deployment with two nginx replicas.",
		Commands: []string{"kubectl create deployment web --image=nginx:1.26 --replicas=2 --port=80"}},
	"broken-cache": {ID: "broken-cache", Description: "A cache Pod whose image tag does not exist.",
		Commands: []string{"kubectl run cache --image=redis:9.9-beta --labels=app=cache"}},
	"broken-image": {ID: "broken-image", Description: "A Deployment whose image name has a typo.",
		Commands: []string{"kubectl create deployment shop --image=ngnix:1.27 --replicas=2 --port=80"}},
	"selector-mismatch": {ID: "selector-mismatch", Description: "A Service whose selector does not match its Pods.",
		Files: map[string]string{"web-service.yaml": `apiVersion: v1
kind: Service
metadata:
  name: web-service
spec:
  selector:
    app: webapp
  ports:
    - port: 80
      targetPort: 80
`},
		Commands: []string{
			"kubectl create deployment web --image=nginx:1.27 --replicas=2 --port=80",
			"kubectl apply -f web-service.yaml",
		}},
	"missing-config": {ID: "missing-config", Description: "An API Deployment that references a ConfigMap that doesn't exist.",
		Files: map[string]string{"api.yaml": `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  labels:
    app: api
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
          image: kubelab/hello-api:1.0
          ports:
            - containerPort: 8080
          env:
            - name: APP_MODE
              valueFrom:
                configMapKeyRef:
                  name: api-config
                  key: APP_MODE
`},
		Commands: []string{"kubectl apply -f api.yaml"}},
	"crashloop-db": {ID: "crashloop-db", Description: "A PostgreSQL Deployment that crashes on start.",
		Commands: []string{"kubectl create deployment db --image=postgres:16 --port=5432"}},
	"target-port": {ID: "target-port", Description: "A Service pointing at the wrong container port.",
		Commands: []string{
			"kubectl create deployment api --image=kubelab/hello-api:1.0 --replicas=2 --port=8080",
			"kubectl set env deployment/api APP_MODE=production",
			"kubectl expose deployment api --port=80 --target-port=80",
		}},
}

// Templates lists available lab template IDs.
func Templates() []LabTemplate {
	out := []LabTemplate{}
	for _, t := range labTemplates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// TemplateExists reports whether an ID is a known template.
func TemplateExists(id string) bool { _, ok := labTemplates[id]; return ok }

// NewFromTemplate builds a cluster in the template's starting state.
func NewFromTemplate(id string) (*Cluster, error) {
	t, ok := labTemplates[id]
	if !ok {
		return nil, fmt.Errorf("unknown lab template %q", id)
	}
	c := NewCluster()
	for name, content := range t.Files {
		c.Files[name] = content
	}
	for _, cmd := range t.Commands {
		if r := c.Execute(cmd); r.Error {
			return nil, fmt.Errorf("template %s: %s: %s", id, cmd, r.Output)
		}
	}
	c.Settle()
	c.CommandCount = 0
	return c, nil
}
