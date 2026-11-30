package simulator

// Built-in chart repositories. Templates use the same functions and
// conventions as real Helm charts (helpers in _helpers.tpl, include,
// nindent, toYaml, required, default), so what learners read here is what
// they will read in charts on Artifact Hub.

const webappHelpers = `{{- define "webapp.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "webapp.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "webapp.labels" -}}
{{ include "webapp.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}
`

const webappDeployment = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "webapp.fullname" . }}
  labels:
    {{- include "webapp.labels" . | nindent 4 }}
spec:
  {{- if not .Values.autoscaling.enabled }}
  replicas: {{ .Values.replicaCount }}
  {{- end }}
  selector:
    matchLabels:
      {{- include "webapp.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "webapp.selectorLabels" . | nindent 8 }}
    spec:
      containers:
        - name: {{ .Chart.Name }}
          image: "{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}"
          ports:
            - name: http
              containerPort: {{ .Values.containerPort }}
          {{- with .Values.env }}
          env:
            {{- range $name, $value := . }}
            - name: {{ $name }}
              value: {{ $value | quote }}
            {{- end }}
          {{- end }}
          readinessProbe:
            httpGet:
              path: {{ .Values.probePath }}
              port: {{ .Values.containerPort }}
          {{- with .Values.resources }}
          resources:
            {{- toYaml . | nindent 12 }}
          {{- end }}
`

const webappService = `apiVersion: v1
kind: Service
metadata:
  name: {{ include "webapp.fullname" . }}
  labels:
    {{- include "webapp.labels" . | nindent 4 }}
spec:
  type: {{ .Values.service.type }}
  selector:
    {{- include "webapp.selectorLabels" . | nindent 4 }}
  ports:
    - name: http
      port: {{ .Values.service.port }}
      targetPort: {{ .Values.containerPort }}
`

const webappIngress = `{{- if .Values.ingress.enabled -}}
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: {{ include "webapp.fullname" . }}
  labels:
    {{- include "webapp.labels" . | nindent 4 }}
spec:
  ingressClassName: {{ .Values.ingress.className }}
  rules:
    - host: {{ required "ingress.host is required when ingress.enabled is true" .Values.ingress.host }}
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: {{ include "webapp.fullname" . }}
                port:
                  number: {{ .Values.service.port }}
{{- end }}
`

const webappHPA = `{{- if .Values.autoscaling.enabled -}}
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: {{ include "webapp.fullname" . }}
  labels:
    {{- include "webapp.labels" . | nindent 4 }}
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: {{ include "webapp.fullname" . }}
  minReplicas: {{ .Values.autoscaling.minReplicas }}
  maxReplicas: {{ .Values.autoscaling.maxReplicas }}
  metrics:
    - type: Resource
      resource:
        name: cpu
        target:
          type: Utilization
          averageUtilization: {{ .Values.autoscaling.targetCPUUtilizationPercentage }}
{{- end }}
`

const webappNotes = `{{ .Chart.Name }} {{ .Chart.AppVersion }} is running as release "{{ .Release.Name }}" in namespace "{{ .Release.Namespace }}".
{{- if .Values.ingress.enabled }}

Open it from your machine:
  curl http://{{ .Values.ingress.host }}/
{{- else }}

Inside the cluster it answers at:
  http://{{ include "webapp.fullname" . }}.{{ .Release.Namespace }}:{{ .Values.service.port }}
{{- end }}

See what was created:
  kubectl get all -l app.kubernetes.io/instance={{ .Release.Name }} -n {{ .Release.Namespace }}
`

const webappValues = `# Default values for webapp. Override them with -f my-values.yaml or --set key=value.

replicaCount: 2

image:
  repository: nginx
  # Defaults to the chart's appVersion when empty.
  tag: ""

containerPort: 80
probePath: /

service:
  type: ClusterIP
  port: 80

# Extra environment variables, e.g.
# env:
#   APP_MODE: production
env: {}

# Requests and limits for the container, e.g.
# resources:
#   requests:
#     cpu: 100m
#     memory: 64Mi
resources: {}

ingress:
  enabled: false
  className: nginx
  host: ""

autoscaling:
  enabled: false
  minReplicas: 2
  maxReplicas: 6
  targetCPUUtilizationPercentage: 70
`

const webappReadme = `# webapp

A small, general-purpose chart for a stateless web application:
a Deployment, a Service and, optionally, an Ingress and a HorizontalPodAutoscaler.

## Install

    helm install shop kubelab/webapp --set replicaCount=3

## Values

| Key | Default | Meaning |
|-----|---------|---------|
| replicaCount | 2 | Pods to run (ignored when autoscaling.enabled) |
| image.repository | nginx | Container image |
| image.tag | "" | Image tag; empty means the chart's appVersion |
| containerPort | 80 | Port the container listens on |
| probePath | / | HTTP path of the readiness probe |
| service.type | ClusterIP | ClusterIP, NodePort or LoadBalancer |
| service.port | 80 | Service port |
| env | {} | Environment variables (name: value) |
| resources | {} | Container requests and limits |
| ingress.enabled | false | Create an Ingress |
| ingress.className | nginx | IngressClass to use |
| ingress.host | "" | Host name (required when ingress.enabled) |
| autoscaling.enabled | false | Create a HorizontalPodAutoscaler |
| autoscaling.minReplicas / maxReplicas | 2 / 6 | Replica bounds |
| autoscaling.targetCPUUtilizationPercentage | 70 | Target CPU utilization |
`

func webappChart(version, appVersion string) helmChart {
	return helmChart{Repo: "kubelab", Name: "webapp", Version: version, AppVersion: appVersion,
		Description: "A stateless web application: Deployment, Service, optional Ingress and HPA",
		Values:      webappValues, Readme: webappReadme,
		Templates: map[string]string{"templates/_helpers.tpl": webappHelpers, "templates/deployment.yaml": webappDeployment, "templates/service.yaml": webappService,
			"templates/ingress.yaml": webappIngress, "templates/hpa.yaml": webappHPA, "templates/NOTES.txt": webappNotes}}
}

const postgresTemplates = `{{- define "pg.fullname" -}}
{{- printf "%s-postgresql" .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- define "pg.labels" -}}
app.kubernetes.io/name: postgresql
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
`

const postgresSecret = `apiVersion: v1
kind: Secret
metadata:
  name: {{ include "pg.fullname" . }}
  labels:
    {{- include "pg.labels" . | nindent 4 }}
type: Opaque
data:
  postgres-password: {{ required "A database password is required: set auth.password (e.g. --set auth.password=...)" .Values.auth.password | b64enc | quote }}
`

const postgresServices = `apiVersion: v1
kind: Service
metadata:
  name: {{ include "pg.fullname" . }}
  labels:
    {{- include "pg.labels" . | nindent 4 }}
spec:
  selector:
    {{- include "pg.labels" . | nindent 4 }}
  ports:
    - name: postgres
      port: 5432
---
apiVersion: v1
kind: Service
metadata:
  name: {{ include "pg.fullname" . }}-hl
  labels:
    {{- include "pg.labels" . | nindent 4 }}
spec:
  clusterIP: None
  selector:
    {{- include "pg.labels" . | nindent 4 }}
  ports:
    - name: postgres
      port: 5432
`

const postgresStatefulSet = `apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: {{ include "pg.fullname" . }}
  labels:
    {{- include "pg.labels" . | nindent 4 }}
spec:
  serviceName: {{ include "pg.fullname" . }}-hl
  replicas: 1
  selector:
    matchLabels:
      {{- include "pg.labels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "pg.labels" . | nindent 8 }}
    spec:
      containers:
        - name: postgresql
          image: "postgres:{{ .Values.image.tag }}"
          ports:
            - containerPort: 5432
          env:
            - name: POSTGRES_DB
              value: {{ .Values.auth.database | quote }}
            - name: POSTGRES_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: {{ include "pg.fullname" . }}
                  key: postgres-password
          readinessProbe:
            tcpSocket:
              port: 5432
          {{- with .Values.resources }}
          resources:
            {{- toYaml . | nindent 12 }}
          {{- end }}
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
            storage: {{ .Values.persistence.size }}
`

const postgresNotes = `PostgreSQL {{ .Chart.AppVersion }} is starting as release "{{ .Release.Name }}".

Connect from inside the cluster:
  host: {{ include "pg.fullname" . }}.{{ .Release.Namespace }}  port: 5432  database: {{ .Values.auth.database }}
The password is in Secret {{ include "pg.fullname" . }}, key postgres-password.
`

const postgresValues = `image:
  tag: "16"

auth:
  # Required. There is deliberately no default password.
  password: ""
  database: app

persistence:
  size: 1Gi

resources: {}
`

const ingressNginxTemplates = `{{- define "ingress-nginx.labels" -}}
app.kubernetes.io/name: ingress-nginx
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: controller
{{- end -}}
`

const ingressNginxDeployment = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Release.Name }}-controller
  labels:
    {{- include "ingress-nginx.labels" . | nindent 4 }}
spec:
  replicas: {{ .Values.controller.replicaCount }}
  selector:
    matchLabels:
      {{- include "ingress-nginx.labels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "ingress-nginx.labels" . | nindent 8 }}
    spec:
      containers:
        - name: controller
          image: "registry.k8s.io/ingress-nginx/controller:{{ .Values.controller.image.tag }}"
          ports:
            - name: http
              containerPort: 80
            - name: https
              containerPort: 443
          readinessProbe:
            httpGet:
              path: /healthz
              port: 10254
          resources:
            requests:
              cpu: 100m
              memory: 90Mi
`

const ingressNginxService = `apiVersion: v1
kind: Service
metadata:
  name: {{ .Release.Name }}-controller
  labels:
    {{- include "ingress-nginx.labels" . | nindent 4 }}
spec:
  type: {{ .Values.controller.service.type }}
  selector:
    {{- include "ingress-nginx.labels" . | nindent 4 }}
  ports:
    - name: http
      port: 80
      targetPort: 80
    - name: https
      port: 443
      targetPort: 443
`

const ingressNginxClass = `apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata:
  name: {{ .Values.controller.ingressClassResource.name }}
  labels:
    {{- include "ingress-nginx.labels" . | nindent 4 }}
  {{- if .Values.controller.ingressClassResource.default }}
  annotations:
    ingressclass.kubernetes.io/is-default-class: "true"
  {{- end }}
spec:
  controller: k8s.io/ingress-nginx
`

const ingressNginxValues = `controller:
  replicaCount: 1
  image:
    tag: v1.11.2
  service:
    type: LoadBalancer
  ingressClassResource:
    name: nginx
    default: false
`

var helmCharts = []helmChart{
	webappChart("0.1.0", "1.26"),
	webappChart("0.2.0", "1.27"),
	{Repo: "kubelab", Name: "postgresql", Version: "1.4.0", AppVersion: "16", Description: "PostgreSQL in a StatefulSet with a persistent volume",
		Values: postgresValues, Readme: "# postgresql\n\nA single PostgreSQL instance in a StatefulSet with its own PersistentVolumeClaim.\nauth.password is required.\n",
		Templates: map[string]string{"templates/_helpers.tpl": postgresTemplates, "templates/secret.yaml": postgresSecret, "templates/services.yaml": postgresServices,
			"templates/statefulset.yaml": postgresStatefulSet, "templates/NOTES.txt": postgresNotes}},
	{Repo: "ingress-nginx", Name: "ingress-nginx", Version: "4.11.2", AppVersion: "1.11.2", Description: "Ingress controller for Kubernetes using NGINX as a reverse proxy and load balancer",
		Values: ingressNginxValues, Readme: "# ingress-nginx\n\nInstalls the NGINX ingress controller, a LoadBalancer Service and the `nginx` IngressClass.\n",
		Templates: map[string]string{"templates/_helpers.tpl": ingressNginxTemplates, "templates/controller-deployment.yaml": ingressNginxDeployment,
			"templates/controller-service.yaml": ingressNginxService, "templates/controller-ingressclass.yaml": ingressNginxClass,
			"templates/NOTES.txt": "The ingress-nginx controller has been installed.\nIt may take a moment for the LoadBalancer IP to be available:\n  kubectl get service --namespace {{ .Release.Namespace }} {{ .Release.Name }}-controller\n"}},
}
