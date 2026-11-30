package simulator

import "strings"

const helpText = `kubelab simulated terminal — every command runs against a virtual cluster.
Nothing here touches a real machine, so feel free to experiment.

Inspect
  kubectl get nodes|pods|deployments|replicasets|statefulsets|services|endpoints|configmaps|secrets|
              pvc|pv|storageclasses|namespaces|events|all
      flags: -n NS, -A, -o wide|yaml|json|name|jsonpath=..., -l key=value, --show-labels
  kubectl describe pod|deployment|statefulset|service|node|configmap|secret|pvc|pv|storageclass NAME
  kubectl logs POD [-c CONTAINER] [--tail=N]      kubectl logs deployment/NAME
  kubectl exec POD -- env|printenv|ls|cat|df|touch|mkdir|rm|curl|wget|nslookup|hostname
  kubectl exec POD -- sh -c "echo hello > /data/hello.txt && cat /data/hello.txt"
  kubectl explain pod|deployment|statefulset|service|configmap|secret|pvc|pv|storageclass[.field.path]
  kubectl api-resources | version | cluster-info

Create & change
  kubectl run NAME --image=IMAGE [--port=80] [--labels=k=v] [--env=K=V] [--restart=Never]
  kubectl create deployment NAME --image=IMAGE [--replicas=N] [--port=P]
  kubectl create namespace|configmap|secret generic NAME [--from-literal=k=v]
  kubectl create service clusterip|nodeport NAME --tcp=PORT:TARGET
  kubectl apply|create|delete -f FILE            (write files in the YAML editor tab)
  kubectl expose deployment NAME --port=P [--target-port=T] [--name=N] [--type=NodePort]
  kubectl scale deployment|statefulset NAME --replicas=N
  kubectl set image deployment/NAME CONTAINER=IMAGE
  kubectl set env deployment/NAME KEY=VALUE | --from=configmap/NAME
  kubectl set resources deployment/NAME --requests=cpu=100m,memory=128Mi --limits=...
  kubectl rollout status|history|undo|restart deployment/NAME
  kubectl rollout status|restart statefulset/NAME
  kubectl label|annotate TYPE NAME key=value [key-] [--overwrite]
  kubectl delete TYPE NAME | TYPE --all | -l key=value
  kubectl config set-context --current --namespace=NS

Tip: add --dry-run=client -o yaml to run/create/expose to generate a manifest.

Terminal
  ls, cat FILE   list / show files saved from the YAML editor
  clear          clear the screen (or Ctrl+L)
  history        show previous commands (↑/↓ to navigate, Tab to complete)

Images in the virtual registry: nginx, httpd, redis, postgres, busybox, rabbitmq,
kubelab/hello-api, kubelab/web-frontend. Any other image fails to pull — on purpose.`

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
	"get":      "Display one or many resources.\n\nExamples:\n  kubectl get pods\n  kubectl get pods -o wide\n  kubectl get deployment web -o yaml\n  kubectl get pods -l app=web --show-labels\n  kubectl get all -A",
	"run":      "Create and run a particular image in a pod.\n\nExamples:\n  kubectl run web --image=nginx --port=80\n  kubectl run tools --image=busybox --restart=Never -- sleep 3600\n  kubectl run web --image=nginx --dry-run=client -o yaml",
	"create":   "Create a resource.\n\nExamples:\n  kubectl create deployment web --image=nginx --replicas=3\n  kubectl create namespace staging\n  kubectl create configmap app-config --from-literal=APP_MODE=production\n  kubectl create secret generic db-secret --from-literal=password=s3cr3t\n  kubectl create -f pod.yaml",
	"apply":    "Apply a configuration to a resource by file name. Creates it if it doesn't exist.\n\nExamples:\n  kubectl apply -f deployment.yaml\n  kubectl apply -f app.yaml -n staging",
	"expose":   "Expose a resource as a new Kubernetes Service.\n\nExamples:\n  kubectl expose deployment web --port=80 --target-port=80\n  kubectl expose deployment web --port=80 --name=web-service --type=NodePort",
	"scale":    "Set a new size for a deployment or statefulset.\n\nExamples:\n  kubectl scale deployment web --replicas=3\n  kubectl scale statefulset db --replicas=2",
	"rollout":  "Manage the rollout of a deployment.\n\nExamples:\n  kubectl rollout status deployment/web\n  kubectl rollout history deployment/web\n  kubectl rollout undo deployment/web [--to-revision=1]\n  kubectl rollout restart deployment/web",
	"set":      "Configure application resources.\n\nExamples:\n  kubectl set image deployment/web nginx=nginx:1.27\n  kubectl set env deployment/api --from=configmap/app-config\n  kubectl set resources deployment/web --requests=cpu=100m,memory=128Mi --limits=cpu=250m,memory=256Mi",
	"logs":     "Print the logs for a container in a pod.\n\nExamples:\n  kubectl logs web\n  kubectl logs deployment/web\n  kubectl logs web -c nginx --tail=5",
	"describe": "Show details of a specific resource, including recent events.\n\nExamples:\n  kubectl describe pod web\n  kubectl describe deployment web\n  kubectl describe service web-service",
	"exec":     "Execute a simulated command in a container.\n\nExamples:\n  kubectl exec web -- env\n  kubectl exec web -- curl http://web-service\n  kubectl exec web -- cat /etc/config/APP_MODE\n  kubectl exec web -- df -h\n  kubectl exec web -- sh -c \"echo hello > /data/hello.txt\"",
	"delete":   "Delete resources.\n\nExamples:\n  kubectl delete pod web\n  kubectl delete deployment web\n  kubectl delete -f app.yaml\n  kubectl delete pods -l app=web",
	"label":    "Update labels on a resource.\n\nExamples:\n  kubectl label pod web tier=frontend\n  kubectl label pod web tier=backend --overwrite\n  kubectl label pod web tier-",
}

const apiResources = `NAME                     SHORTNAMES   APIVERSION           NAMESPACED   KIND
configmaps               cm           v1                   true         ConfigMap
endpoints                ep           v1                   true         Endpoints
events                   ev           v1                   true         Event
namespaces               ns           v1                   false        Namespace
nodes                    no           v1                   false        Node
persistentvolumeclaims   pvc          v1                   true         PersistentVolumeClaim
persistentvolumes        pv           v1                   false        PersistentVolume
pods                     po           v1                   true         Pod
secrets                               v1                   true         Secret
services                 svc          v1                   true         Service
deployments              deploy       apps/v1              true         Deployment
replicasets              rs           apps/v1              true         ReplicaSet
statefulsets             sts          apps/v1              true         StatefulSet
storageclasses           sc           storage.k8s.io/v1    false        StorageClass

(simulator subset — a real cluster serves many more resources)`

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
  nodeName       <string>                   Set by the scheduler`,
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
  livenessProbe   <Probe>               When the container should be restarted`,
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
	if d, ok := explainDocs[full]; ok {
		return d, nil
	}
	if _, ok := explainDocs[head]; ok {
		return "", errf("error: field %q is not documented in the simulator. Try: kubectl explain %s, %s.spec", rest, head, head)
	}
	return "", errf("error: couldn't find resource for %q", q)
}
