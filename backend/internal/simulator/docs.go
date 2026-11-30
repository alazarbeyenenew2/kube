package simulator

import "strings"

const helpText = `kubelab simulated terminal — every command runs against a virtual cluster.
Nothing here touches a real machine, so feel free to experiment.

Inspect
  kubectl get nodes|pods|deployments|replicasets|statefulsets|services|endpoints|ingresses|hpa|
              configmaps|secrets|pvc|pv|storageclasses|resourcequotas|limitranges|networkpolicies|
              serviceaccounts|roles|rolebindings|clusterroles|clusterrolebindings|ingressclasses|
              namespaces|events|all
      flags: -n NS, -A, -o wide|yaml|json|name|jsonpath=..., -l key=value, --show-labels
  kubectl describe TYPE NAME                     (any type above)
  kubectl top pods|nodes [--containers] [--sort-by=cpu|memory]
  kubectl logs POD [-c CONTAINER] [--tail=N] [--previous]      kubectl logs deployment/NAME
  kubectl exec POD -- env|printenv|id|ls|cat|df|touch|mkdir|rm|curl|wget|nslookup|hostname
  kubectl exec POD -- sh -c "echo hello > /data/hello.txt && cat /data/hello.txt"
  kubectl explain pod|deployment|service|ingress|hpa|networkpolicy|role|...[.field.path]
  kubectl auth can-i VERB RESOURCE [-n NS] [--as=USER] [--list]     kubectl auth whoami
  kubectl api-resources | version | cluster-info

Create & change
  kubectl run NAME --image=IMAGE [--port=80] [--labels=k=v] [--env=K=V] [--restart=Never]
  kubectl create deployment NAME --image=IMAGE [--replicas=N] [--port=P]
  kubectl create namespace|configmap|secret generic NAME [--from-literal=k=v]
  kubectl create secret tls NAME --cert=tls.crt --key=tls.key
  kubectl create quota NAME --hard=pods=10,requests.cpu=1,requests.memory=1Gi
  kubectl create service clusterip|nodeport NAME --tcp=PORT:TARGET
  kubectl create ingress NAME --class=nginx --rule="host/path*=service:port[,tls=secret]"
  kubectl create serviceaccount NAME          kubectl create token SERVICEACCOUNT
  kubectl create role|clusterrole NAME --verb=get,list --resource=pods
  kubectl create rolebinding|clusterrolebinding NAME --role=R|--clusterrole=R --serviceaccount=NS:NAME|--user=U
  kubectl apply|create|delete -f FILE            (write files in the YAML editor tab)
  kubectl expose deployment NAME --port=P [--target-port=T] [--name=N] [--type=NodePort|LoadBalancer]
  kubectl scale deployment|statefulset NAME --replicas=N
  kubectl autoscale deployment NAME --min=2 --max=10 --cpu-percent=50
  kubectl set image|env|resources deployment/NAME ...
  kubectl rollout status|history|undo|restart deployment/NAME
  kubectl label|annotate TYPE NAME key=value [key-] [--overwrite]
  kubectl cordon|uncordon NODE      kubectl drain NODE --ignore-daemonsets
  kubectl delete TYPE NAME | TYPE --all | -l key=value
  kubectl config set-context --current --namespace=NS
  add --as=system:serviceaccount:NS:NAME to any command to act as that identity

Helm
  helm repo add kubelab https://charts.kubelab.test      helm search repo kubelab
  helm show values|chart|readme CHART                    helm template RELEASE CHART
  helm install|upgrade RELEASE CHART [-f values.yaml] [--set k=v] [--version V] [--reuse-values] [--atomic]
  helm list | status | history | rollback RELEASE [REV] | get values|manifest RELEASE | uninstall RELEASE

From your own machine (outside the cluster)
  curl [-v] [-i] [-k] [-H "Host: name"] http://HOST[:PORT]/PATH
      reaches NodePorts (node IP:port), LoadBalancer IPs and Ingress hosts (*.example.com)

Tip: add --dry-run=client -o yaml to run/create/expose to generate a manifest.

Terminal
  ls, cat FILE   list / show files saved from the YAML editor
  clear          clear the screen (or Ctrl+L)
  history        show previous commands (↑/↓ to navigate, Tab to complete)

Images in the virtual registry: nginx, nginxinc/nginx-unprivileged, httpd, redis, postgres, busybox,
rabbitmq, bitnami/kubectl, kubelab/hello-api, kubelab/web-frontend, kubelab/report-worker,
kubelab/slow-api, kubelab/orders-api, kubelab/load-generator, kubelab/api-gateway,
kubelab/auth-service, kubelab/transaction-service, kubelab/notification-service,
registry.k8s.io/ingress-nginx/controller. Any other image fails to pull — on purpose.`

const kubectlUsage = `kubectl controls the (simulated) Kubernetes cluster manager.

Basic Commands:
  create        Create a resource from a file or from stdin
  expose        Take a deployment, pod or service and expose it as a new Service
  run           Run a particular image on the cluster
  set           Set specific features on objects (image, env, resources)
  explain       Get documentation for a resource
  get           Display one or many resources
  delete        Delete resources by file names, resource and names, or by label selector

Deploy Commands:
  rollout       Manage the rollout of a resource
  scale         Set a new size for a deployment or replica set
  autoscale     Auto-scale a deployment with a HorizontalPodAutoscaler

Cluster Management Commands:
  top           Display resource (CPU/memory) usage
  cordon        Mark node as unschedulable
  uncordon      Mark node as schedulable
  drain         Drain node in preparation for maintenance
  auth          Inspect authorization (can-i, whoami)

Troubleshooting and Debugging Commands:
  describe      Show details of a specific resource or group of resources
  logs          Print the logs for a container in a pod
  exec          Execute a command in a container (simulated subset)

Advanced Commands:
  apply         Apply a configuration to a resource by file name

Settings Commands:
  label         Update the labels on a resource
  annotate      Update the annotations on a resource

Other Commands:
  api-resources Print the supported API resources on the server
  config        Modify kubeconfig context (namespace)
  version       Print the client and server version information

Type 'help' for examples.`

var verbHelp = map[string]string{
	"get":       "Display one or many resources.\n\nExamples:\n  kubectl get pods\n  kubectl get pods -o wide\n  kubectl get deployment web -o yaml\n  kubectl get pods -l app=web --show-labels\n  kubectl get all -A",
	"run":       "Create and run a particular image in a pod.\n\nExamples:\n  kubectl run web --image=nginx --port=80\n  kubectl run tools --image=busybox --restart=Never -- sleep 3600\n  kubectl run web --image=nginx --dry-run=client -o yaml",
	"create":    "Create a resource.\n\nExamples:\n  kubectl create deployment web --image=nginx --replicas=3\n  kubectl create namespace staging\n  kubectl create configmap app-config --from-literal=APP_MODE=production\n  kubectl create secret generic db-secret --from-literal=password=s3cr3t\n  kubectl create -f pod.yaml",
	"apply":     "Apply a configuration to a resource by file name. Creates it if it doesn't exist.\n\nExamples:\n  kubectl apply -f deployment.yaml\n  kubectl apply -f app.yaml -n staging",
	"expose":    "Expose a resource as a new Kubernetes Service.\n\nExamples:\n  kubectl expose deployment web --port=80 --target-port=80\n  kubectl expose deployment web --port=80 --name=web-service --type=NodePort",
	"scale":     "Set a new size for a deployment or statefulset.\n\nExamples:\n  kubectl scale deployment web --replicas=3\n  kubectl scale statefulset db --replicas=2",
	"rollout":   "Manage the rollout of a deployment.\n\nExamples:\n  kubectl rollout status deployment/web\n  kubectl rollout history deployment/web\n  kubectl rollout undo deployment/web [--to-revision=1]\n  kubectl rollout restart deployment/web",
	"set":       "Configure application resources.\n\nExamples:\n  kubectl set image deployment/web nginx=nginx:1.27\n  kubectl set env deployment/api --from=configmap/app-config\n  kubectl set resources deployment/web --requests=cpu=100m,memory=128Mi --limits=cpu=250m,memory=256Mi",
	"logs":      "Print the logs for a container in a pod.\n\nExamples:\n  kubectl logs web\n  kubectl logs deployment/web\n  kubectl logs web -c nginx --tail=5",
	"describe":  "Show details of a specific resource, including recent events.\n\nExamples:\n  kubectl describe pod web\n  kubectl describe deployment web\n  kubectl describe service web-service",
	"exec":      "Execute a simulated command in a container.\n\nExamples:\n  kubectl exec web -- env\n  kubectl exec web -- curl http://web-service\n  kubectl exec web -- cat /etc/config/APP_MODE\n  kubectl exec web -- df -h\n  kubectl exec web -- sh -c \"echo hello > /data/hello.txt\"",
	"delete":    "Delete resources.\n\nExamples:\n  kubectl delete pod web\n  kubectl delete deployment web\n  kubectl delete -f app.yaml\n  kubectl delete pods -l app=web",
	"autoscale": "Create a HorizontalPodAutoscaler for a deployment or statefulset.\n\nExamples:\n  kubectl autoscale deployment web --min=2 --max=10 --cpu-percent=50\n  kubectl get hpa\n  kubectl describe hpa web",
	"auth":      "Inspect authorization.\n\nExamples:\n  kubectl auth can-i list pods -n dev --as=system:serviceaccount:dev:reader\n  kubectl auth can-i delete deployments -n dev --as=jane\n  kubectl auth can-i --list -n dev --as=system:serviceaccount:dev:reader\n  kubectl auth whoami",
	"drain":     "Drain a node: cordon it and evict its Pods so their controllers recreate them elsewhere.\n\nExamples:\n  kubectl drain worker-2 --ignore-daemonsets\n  kubectl uncordon worker-2",
	"label":     "Update labels on a resource.\n\nExamples:\n  kubectl label pod web tier=frontend\n  kubectl label pod web tier=backend --overwrite\n  kubectl label pod web tier-",
}

const apiResources = `NAME                       SHORTNAMES   APIVERSION                     NAMESPACED   KIND
configmaps                 cm           v1                             true         ConfigMap
endpoints                  ep           v1                             true         Endpoints
events                     ev           v1                             true         Event
limitranges                limits       v1                             true         LimitRange
namespaces                 ns           v1                             false        Namespace
nodes                      no           v1                             false        Node
persistentvolumeclaims     pvc          v1                             true         PersistentVolumeClaim
persistentvolumes          pv           v1                             false        PersistentVolume
pods                       po           v1                             true         Pod
resourcequotas             quota        v1                             true         ResourceQuota
secrets                                 v1                             true         Secret
serviceaccounts            sa           v1                             true         ServiceAccount
services                   svc          v1                             true         Service
deployments                deploy       apps/v1                        true         Deployment
replicasets                rs           apps/v1                        true         ReplicaSet
statefulsets               sts          apps/v1                        true         StatefulSet
horizontalpodautoscalers   hpa          autoscaling/v2                 true         HorizontalPodAutoscaler
ingressclasses                          networking.k8s.io/v1           false        IngressClass
ingresses                  ing          networking.k8s.io/v1           true         Ingress
networkpolicies            netpol       networking.k8s.io/v1           true         NetworkPolicy
clusterrolebindings                     rbac.authorization.k8s.io/v1   false        ClusterRoleBinding
clusterroles                            rbac.authorization.k8s.io/v1   false        ClusterRole
rolebindings                            rbac.authorization.k8s.io/v1   true         RoleBinding
roles                                   rbac.authorization.k8s.io/v1   true         Role
storageclasses             sc           storage.k8s.io/v1              false        StorageClass

(simulator subset — a real cluster serves many more resources)`

const probeDoc = `KIND:     Pod
FIELD:    livenessProbe / readinessProbe / startupProbe <Probe>

DESCRIPTION:
    A periodic check the kubelet runs against a container. Liveness failures
    restart the container; readiness failures remove the Pod from Service
    endpoints; a startup probe delays the other two until it first succeeds.

FIELDS:
  httpGet.path / httpGet.port  <Object>   HTTP GET; 200-399 is success
  tcpSocket.port               <integer>  success if the port accepts a connection
  exec.command                 <[]string> success if the command exits 0
  initialDelaySeconds          <integer>  wait before the first probe (default 0)
  periodSeconds                <integer>  how often to probe (default 10)
  timeoutSeconds               <integer>  per-probe timeout (default 1)
  failureThreshold             <integer>  consecutive failures before acting (default 3)
  successThreshold             <integer>  consecutive successes to count as ready (default 1)`

var explainDocs = map[string]string{
	"pod": `KIND:       Pod
VERSION:    v1

DESCRIPTION:
    Pod is a collection of containers that can run on a host. It is the
    smallest deployable unit in Kubernetes. Containers in a Pod share a network
    namespace (one IP address) and can share volumes.

FIELDS:
  apiVersion  <string>   "v1"
  kind        <string>   "Pod"
  metadata    <Object>   Standard object metadata: name, namespace, labels, annotations
  spec        <Object>   Desired behaviour of the pod (containers, volumes, restartPolicy)
  status      <Object>   Most recently observed status (read-only, set by the cluster)`,
	"pod.spec": `KIND:     Pod
FIELD:    spec <PodSpec>

FIELDS:
  containers     <[]Container> -required-   List of containers belonging to the pod
  restartPolicy  <string>                   Always (default), OnFailure, Never
  volumes        <[]Volume>                 Volumes that containers can mount
  nodeName       <string>                   Set by the scheduler
  nodeSelector   <map[string]string>        Only schedule on nodes with these labels
  serviceAccountName  <string>              Identity of the Pod's processes (default: default)
  automountServiceAccountToken  <boolean>   Mount the ServiceAccount token (default true)
  securityContext     <Object>              runAsUser, runAsNonRoot, fsGroup, seccompProfile`,
	"pod.spec.containers": `KIND:     Pod
FIELD:    containers <[]Container>

FIELDS:
  name            <string> -required-   Container name (DNS label)
  image           <string> -required-   Container image, e.g. nginx:1.27
  command         <[]string>            Entrypoint override
  args            <[]string>            Arguments to the entrypoint
  ports           <[]ContainerPort>     containerPort, protocol, name (informational)
  env             <[]EnvVar>            name + value | valueFrom (configMapKeyRef, secretKeyRef)
  envFrom         <[]EnvFromSource>     configMapRef / secretRef: import all keys
  resources       <Object>              requests and limits for cpu / memory
  volumeMounts    <[]VolumeMount>       name, mountPath, readOnly
  readinessProbe  <Probe>               When the container is ready to receive traffic
  livenessProbe   <Probe>               When the container should be restarted
  startupProbe    <Probe>               Holds off the other probes until the app has started
  securityContext <Object>              runAsUser, runAsNonRoot, readOnlyRootFilesystem,
                                        allowPrivilegeEscalation, capabilities, privileged`,
	"pod.spec.containers.livenessprobe":  probeDoc,
	"pod.spec.containers.readinessprobe": probeDoc,
	"pod.spec.containers.startupprobe":   probeDoc,
	"pod.spec.containers.securitycontext": `KIND:     Pod
FIELD:    securityContext <SecurityContext>

FIELDS:
  runAsUser                 <integer>  UID of the process (overrides the image's USER)
  runAsGroup                <integer>  primary GID
  runAsNonRoot              <boolean>  refuse to start if the process would run as UID 0
  readOnlyRootFilesystem    <boolean>  the container's own filesystem is read-only; write to volumes
  allowPrivilegeEscalation  <boolean>  false: a process can't gain more privileges than its parent
  privileged                <boolean>  full access to the host's devices (avoid)
  capabilities.add / drop   <[]string> Linux capabilities, e.g. drop: ["ALL"]
  seccompProfile.type       <string>   RuntimeDefault, Localhost or Unconfined`,
	"deployment": `KIND:       Deployment
VERSION:    apps/v1

DESCRIPTION:
    Deployment enables declarative updates for Pods and ReplicaSets. You
    describe a desired state and the Deployment controller changes the actual
    state to match it at a controlled rate.

FIELDS:
  apiVersion  <string>   "apps/v1"
  kind        <string>   "Deployment"
  metadata    <Object>
  spec        <Object>   replicas, selector, template, strategy
  status      <Object>   replicas, readyReplicas, availableReplicas, updatedReplicas`,
	"deployment.spec": `KIND:     Deployment
FIELD:    spec <DeploymentSpec>

FIELDS:
  replicas  <integer>              Number of desired pods. Defaults to 1.
  selector  <LabelSelector> -required-  Must match template.metadata.labels
  template  <PodTemplateSpec> -required-  Pod metadata + spec stamped out for each replica
  strategy  <Object>               type: RollingUpdate (default) or Recreate`,
	"service": `KIND:       Service
VERSION:    v1

DESCRIPTION:
    Service is a named abstraction of a set of Pods selected by labels. It
    gets a stable virtual IP and DNS name and load-balances traffic to the
    ready Pods that match its selector.

FIELDS:
  apiVersion  <string>   "v1"
  kind        <string>   "Service"
  metadata    <Object>
  spec        <Object>   type, selector, ports`,
	"service.spec": `KIND:     Service
FIELD:    spec <ServiceSpec>

FIELDS:
  type      <string>          ClusterIP (default), NodePort, LoadBalancer
  selector  <map[string]string>  Route traffic to pods with these labels
  ports     <[]ServicePort> -required-  port (service port), targetPort (container port), nodePort, protocol, name`,
	"configmap": `KIND:       ConfigMap
VERSION:    v1

DESCRIPTION:
    ConfigMap holds non-confidential configuration data as key-value pairs.
    Pods consume it as environment variables or as files in a volume.

FIELDS:
  data  <map[string]string>  Configuration data`,
	"secret": `KIND:       Secret
VERSION:    v1

DESCRIPTION:
    Secret holds small amounts of sensitive data such as passwords or tokens.
    Values under data are base64-encoded (encoding, NOT encryption).

FIELDS:
  type        <string>             Opaque (default)
  data        <map[string]string>  base64-encoded values
  stringData  <map[string]string>  plain-text values, encoded on write`,
	"namespace": `KIND:       Namespace
VERSION:    v1

DESCRIPTION:
    Namespace provides a scope for names. Use namespaces to divide cluster
    resources between environments or teams (e.g. staging, production).`,
	"persistentvolumeclaim": `KIND:       PersistentVolumeClaim
VERSION:    v1

DESCRIPTION:
    PersistentVolumeClaim is a user's request for storage. Kubernetes binds it
    to a PersistentVolume — an existing one that fits, or a new one created by
    the claim's StorageClass. Pods mount the claim, never the volume directly.

FIELDS:
  spec.accessModes                <[]string> -required-  ReadWriteOnce, ReadOnlyMany, ReadWriteMany, ReadWriteOncePod
  spec.resources.requests.storage <string>   -required-  Requested size, e.g. 1Gi or 500Mi
  spec.storageClassName           <string>   StorageClass to provision from. Omit for the default class;
                                             "" means "bind only to a PersistentVolume without a class"
  spec.volumeName                 <string>   Bind to this specific PersistentVolume`,
	"persistentvolume": `KIND:       PersistentVolume
VERSION:    v1

DESCRIPTION:
    PersistentVolume is a piece of storage in the cluster, created by an
    administrator or dynamically by a StorageClass provisioner. It exists
    independently of any Pod. Cluster-scoped (no namespace).

FIELDS:
  spec.capacity.storage              <string>   -required-  Size, e.g. 5Gi
  spec.accessModes                   <[]string> -required-  How the volume can be mounted
  spec.persistentVolumeReclaimPolicy <string>   Retain (default for manual PVs) or Delete: what happens
                                                to the volume and its data when its claim is deleted
  spec.storageClassName              <string>   Only claims asking for this class can bind
  spec.hostPath.path                 <string>   Directory on the node that holds the data
  spec.claimRef                      <Object>   Reserve the volume for one claim (namespace, name)`,
	"storageclass": `KIND:       StorageClass
VERSION:    storage.k8s.io/v1

DESCRIPTION:
    StorageClass describes a "class" of storage and how to provision it on
    demand. Claims name a class; the class's provisioner creates the volume.

FIELDS:
  provisioner          <string> -required-  Who creates volumes (rancher.io/local-path in this lab;
                                            kubernetes.io/no-provisioner = manual PVs only)
  reclaimPolicy        <string>  Delete (default) or Retain, copied to every volume it creates
  volumeBindingMode    <string>  Immediate (default) or WaitForFirstConsumer: wait until a Pod uses
                                 the claim, so the volume is created where the Pod is scheduled
  allowVolumeExpansion <boolean> Whether claims can grow after creation`,
	"statefulset": `KIND:       StatefulSet
VERSION:    apps/v1

DESCRIPTION:
    StatefulSet manages Pods that need a stable identity: predictable names
    (web-0, web-1, ...), a stable DNS name through a headless Service, and a
    PersistentVolumeClaim per Pod that follows it across restarts.

FIELDS:
  spec.replicas             <integer>  Number of Pods (created in order: 0, 1, 2 ...)
  spec.serviceName          <string>   Headless Service that gives each Pod a DNS name
  spec.selector             <Object>   -required-  Must match spec.template.metadata.labels
  spec.template             <Object>   -required-  Pod template
  spec.volumeClaimTemplates <[]Object> One PersistentVolumeClaim per Pod: <template>-<set>-<ordinal>
  spec.podManagementPolicy  <string>   OrderedReady (default) or Parallel
  spec.updateStrategy.type  <string>   RollingUpdate (default; highest ordinal first) or OnDelete
  spec.persistentVolumeClaimRetentionPolicy  whenDeleted / whenScaled: Retain (default) or Delete`,
	"resourcequota": `KIND:       ResourceQuota
VERSION:    v1

DESCRIPTION:
    ResourceQuota caps what a whole namespace may consume. The API server
    rejects any new object that would push usage over a hard limit; objects
    that already exist are never changed.

FIELDS:
  spec.hard  <map[string]string> -required-  e.g. pods: "10", requests.cpu: "2", requests.memory: 4Gi,
                                             limits.cpu, limits.memory, requests.storage,
                                             services, configmaps, secrets, persistentvolumeclaims,
                                             count/deployments.apps
    Once a compute resource is limited, every new container must declare it.`,
	"limitrange": `KIND:       LimitRange
VERSION:    v1

DESCRIPTION:
    LimitRange sets per-container (or per-Pod, per-claim) defaults and bounds
    in a namespace. Defaults fill in requests and limits a container omits;
    min and max reject containers outside the range.

FIELDS:
  spec.limits[].type                  <string>  Container, Pod or PersistentVolumeClaim
  spec.limits[].default               <map>     default limits (cpu, memory)
  spec.limits[].defaultRequest        <map>     default requests (cpu, memory)
  spec.limits[].min / max             <map>     smallest request / largest limit allowed
  spec.limits[].maxLimitRequestRatio  <map>     largest allowed limit ÷ request`,

	"horizontalpodautoscaler": `KIND:       HorizontalPodAutoscaler
VERSION:    autoscaling/v2

DESCRIPTION:
    Automatically scales a Deployment or StatefulSet between minReplicas and
    maxReplicas so that the average resource use per Pod stays near a target.
    Utilization targets are a percentage of the Pods' requests.

FIELDS:
  spec.scaleTargetRef        <Object>   kind and name of the workload to scale
  spec.minReplicas           <integer>  lower bound (default 1)
  spec.maxReplicas           <integer>  upper bound (required)
  spec.metrics[].type        <string>   Resource (the simulator supports cpu and memory)
  spec.metrics[].resource.target.type                <string>   Utilization or AverageValue
  spec.metrics[].resource.target.averageUtilization  <integer>  percent of the request
  spec.behavior.scaleDown.stabilizationWindowSeconds <integer>  wait before scaling down`,
	"ingress": `KIND:       Ingress
VERSION:    networking.k8s.io/v1

DESCRIPTION:
    Ingress is a set of rules that route external HTTP(S) traffic to Services
    by host name and path. An ingress controller must be running to act on it.

FIELDS:
  spec.ingressClassName              <string>  which controller handles it (e.g. nginx)
  spec.rules[].host                  <string>  host name; *.example.com wildcards allowed
  spec.rules[].http.paths[].path     <string>  URL path
  spec.rules[].http.paths[].pathType <string>  Prefix, Exact or ImplementationSpecific
  spec.rules[].http.paths[].backend.service.name / port.number   the target Service
  spec.tls[].hosts / secretName      <Object>  terminate TLS with a kubernetes.io/tls Secret
  spec.defaultBackend                <Object>  where unmatched requests go`,
	"ingressclass": `KIND:       IngressClass
VERSION:    networking.k8s.io/v1

DESCRIPTION:
    Names an ingress controller implementation. Ingresses select one with
    spec.ingressClassName; the annotation ingressclass.kubernetes.io/is-default-class
    makes a class the default.

FIELDS:
  spec.controller  <string>  e.g. k8s.io/ingress-nginx`,
	"networkpolicy": `KIND:       NetworkPolicy
VERSION:    networking.k8s.io/v1

DESCRIPTION:
    Selects Pods and restricts which traffic may reach them (ingress) or leave
    them (egress). Once a Pod is selected for a direction, only traffic that
    some rule allows gets through. Policies only add allowances.

FIELDS:
  spec.podSelector          <Object>    the Pods this policy applies to ({} = all in the namespace)
  spec.policyTypes          <[]string>  Ingress, Egress
  spec.ingress[].from[]     <Object>    podSelector, namespaceSelector or ipBlock
  spec.ingress[].ports[]    <Object>    port and protocol
  spec.egress[].to[]        <Object>    podSelector, namespaceSelector or ipBlock
  spec.egress[].ports[]     <Object>    remember DNS: UDP/TCP 53 to kube-system`,
	"serviceaccount": `KIND:       ServiceAccount
VERSION:    v1

DESCRIPTION:
    An identity for processes that run in Pods. Pods use the ServiceAccount named
    in spec.serviceAccountName (default: "default"); its token is mounted at
    /var/run/secrets/kubernetes.io/serviceaccount. RBAC bindings grant it permissions.

FIELDS:
  automountServiceAccountToken  <boolean>  set false if the Pod never calls the API`,
	"role": `KIND:       Role
VERSION:    rbac.authorization.k8s.io/v1

DESCRIPTION:
    A namespaced set of permissions. Each rule allows verbs on resources in API
    groups. A ClusterRole has the same shape but is cluster-wide.

FIELDS:
  rules[].apiGroups      <[]string>  "" (core: pods, services, secrets...), "apps", "networking.k8s.io"...
  rules[].resources      <[]string>  pods, deployments, pods/log, pods/exec...
  rules[].verbs          <[]string>  get, list, watch, create, update, patch, delete
  rules[].resourceNames  <[]string>  limit the rule to named objects`,
	"rolebinding": `KIND:       RoleBinding
VERSION:    rbac.authorization.k8s.io/v1

DESCRIPTION:
    Grants the permissions of a Role (or a ClusterRole, limited to this
    namespace) to subjects. A ClusterRoleBinding grants cluster-wide.

FIELDS:
  roleRef.kind / name / apiGroup  <Object>    Role or ClusterRole; rbac.authorization.k8s.io
  subjects[].kind                 <string>    ServiceAccount, User or Group
  subjects[].name / namespace     <string>    who receives the permissions`,
	"replicaset": `KIND:       ReplicaSet
VERSION:    apps/v1

DESCRIPTION:
    ReplicaSet ensures that a specified number of pod replicas are running at
    any given time. You normally manage ReplicaSets through a Deployment.`,
}

func cmdExplain(a *Args) (string, error) {
	if len(a.Pos) == 0 {
		return "", errf("error: You must specify the type of resource to explain. Use \"kubectl api-resources\" for a complete list.")
	}
	q := strings.ToLower(a.Pos[0])
	head, rest, _ := strings.Cut(q, ".")
	if res, ok := resourceAliases[head]; ok {
		head = singular(res)
	}
	full := head
	if rest != "" {
		full += "." + rest
	}
	if head == "clusterrole" || head == "clusterrolebinding" {
		head = strings.TrimPrefix(head, "cluster")
		full = head
	}
	if d, ok := explainDocs[full]; ok {
		return d, nil
	}
	if _, ok := explainDocs[head]; ok {
		return "", errf("error: field %q is not documented in the simulator. Try: kubectl explain %s, %s.spec", rest, head, head)
	}
	return "", errf("error: couldn't find resource for %q", q)
}
