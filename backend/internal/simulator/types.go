// Package simulator implements an educational, deterministic, in-memory
// Kubernetes cluster. It never executes host commands: learner input is
// parsed and applied only to the virtual state held in a Cluster value.
package simulator

import "time"

// ObjectMeta mirrors the subset of Kubernetes metadata the simulator supports.
type ObjectMeta struct {
	Name              string            `json:"name" yaml:"name"`
	Namespace         string            `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	UID               string            `json:"uid" yaml:"uid"`
	Labels            map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
	Annotations       map[string]string `json:"annotations,omitempty" yaml:"annotations,omitempty"`
	CreationTimestamp time.Time         `json:"creationTimestamp" yaml:"creationTimestamp"`
	CreatedTick       int64             `json:"createdTick" yaml:"-"`
	OwnerReferences   []OwnerReference  `json:"ownerReferences,omitempty" yaml:"ownerReferences,omitempty"`
	Generation        int64             `json:"generation,omitempty" yaml:"generation,omitempty"`
}

type OwnerReference struct {
	Kind string `json:"kind" yaml:"kind"`
	Name string `json:"name" yaml:"name"`
	UID  string `json:"uid" yaml:"uid"`
}

type ContainerPort struct {
	Name          string `json:"name,omitempty" yaml:"name,omitempty"`
	ContainerPort int    `json:"containerPort" yaml:"containerPort"`
	Protocol      string `json:"protocol,omitempty" yaml:"protocol,omitempty"`
}

type KeyRef struct {
	Name string `json:"name" yaml:"name"`
	Key  string `json:"key" yaml:"key"`
}

type EnvVarSource struct {
	ConfigMapKeyRef *KeyRef `json:"configMapKeyRef,omitempty" yaml:"configMapKeyRef,omitempty"`
	SecretKeyRef    *KeyRef `json:"secretKeyRef,omitempty" yaml:"secretKeyRef,omitempty"`
}

type EnvVar struct {
	Name      string        `json:"name" yaml:"name"`
	Value     string        `json:"value,omitempty" yaml:"value,omitempty"`
	ValueFrom *EnvVarSource `json:"valueFrom,omitempty" yaml:"valueFrom,omitempty"`
}

type NameRef struct {
	Name string `json:"name" yaml:"name"`
}

type EnvFromSource struct {
	ConfigMapRef *NameRef `json:"configMapRef,omitempty" yaml:"configMapRef,omitempty"`
	SecretRef    *NameRef `json:"secretRef,omitempty" yaml:"secretRef,omitempty"`
}

type ResourceRequirements struct {
	Requests map[string]string `json:"requests,omitempty" yaml:"requests,omitempty"`
	Limits   map[string]string `json:"limits,omitempty" yaml:"limits,omitempty"`
}

type VolumeMount struct {
	Name      string `json:"name" yaml:"name"`
	MountPath string `json:"mountPath" yaml:"mountPath"`
	ReadOnly  bool   `json:"readOnly,omitempty" yaml:"readOnly,omitempty"`
}

type HTTPGetAction struct {
	Path string `json:"path,omitempty" yaml:"path,omitempty"`
	Port int    `json:"port" yaml:"port"`
}

type TCPSocketAction struct {
	Port int `json:"port" yaml:"port"`
}

type ExecAction struct {
	Command []string `json:"command" yaml:"command"`
}

type Probe struct {
	HTTPGet             *HTTPGetAction   `json:"httpGet,omitempty" yaml:"httpGet,omitempty"`
	TCPSocket           *TCPSocketAction `json:"tcpSocket,omitempty" yaml:"tcpSocket,omitempty"`
	Exec                *ExecAction      `json:"exec,omitempty" yaml:"exec,omitempty"`
	InitialDelaySeconds int              `json:"initialDelaySeconds,omitempty" yaml:"initialDelaySeconds,omitempty"`
	PeriodSeconds       int              `json:"periodSeconds,omitempty" yaml:"periodSeconds,omitempty"`
	TimeoutSeconds      int              `json:"timeoutSeconds,omitempty" yaml:"timeoutSeconds,omitempty"`
	FailureThreshold    int              `json:"failureThreshold,omitempty" yaml:"failureThreshold,omitempty"`
	SuccessThreshold    int              `json:"successThreshold,omitempty" yaml:"successThreshold,omitempty"`
}

// Capabilities adds or drops Linux capabilities.
type Capabilities struct {
	Add  []string `json:"add,omitempty" yaml:"add,omitempty"`
	Drop []string `json:"drop,omitempty" yaml:"drop,omitempty"`
}

type SeccompProfile struct {
	Type string `json:"type" yaml:"type"`
}

// SecurityContext is the container-level security settings subset.
type SecurityContext struct {
	RunAsUser                *int64          `json:"runAsUser,omitempty" yaml:"runAsUser,omitempty"`
	RunAsGroup               *int64          `json:"runAsGroup,omitempty" yaml:"runAsGroup,omitempty"`
	RunAsNonRoot             *bool           `json:"runAsNonRoot,omitempty" yaml:"runAsNonRoot,omitempty"`
	ReadOnlyRootFilesystem   *bool           `json:"readOnlyRootFilesystem,omitempty" yaml:"readOnlyRootFilesystem,omitempty"`
	AllowPrivilegeEscalation *bool           `json:"allowPrivilegeEscalation,omitempty" yaml:"allowPrivilegeEscalation,omitempty"`
	Privileged               *bool           `json:"privileged,omitempty" yaml:"privileged,omitempty"`
	Capabilities             *Capabilities   `json:"capabilities,omitempty" yaml:"capabilities,omitempty"`
	SeccompProfile           *SeccompProfile `json:"seccompProfile,omitempty" yaml:"seccompProfile,omitempty"`
}

// PodSecurityContext holds Pod-wide security settings.
type PodSecurityContext struct {
	RunAsUser      *int64          `json:"runAsUser,omitempty" yaml:"runAsUser,omitempty"`
	RunAsGroup     *int64          `json:"runAsGroup,omitempty" yaml:"runAsGroup,omitempty"`
	RunAsNonRoot   *bool           `json:"runAsNonRoot,omitempty" yaml:"runAsNonRoot,omitempty"`
	FSGroup        *int64          `json:"fsGroup,omitempty" yaml:"fsGroup,omitempty"`
	SeccompProfile *SeccompProfile `json:"seccompProfile,omitempty" yaml:"seccompProfile,omitempty"`
}

type Container struct {
	Name            string               `json:"name" yaml:"name"`
	Image           string               `json:"image" yaml:"image"`
	Command         []string             `json:"command,omitempty" yaml:"command,omitempty"`
	Args            []string             `json:"args,omitempty" yaml:"args,omitempty"`
	Ports           []ContainerPort      `json:"ports,omitempty" yaml:"ports,omitempty"`
	Env             []EnvVar             `json:"env,omitempty" yaml:"env,omitempty"`
	EnvFrom         []EnvFromSource      `json:"envFrom,omitempty" yaml:"envFrom,omitempty"`
	Resources       ResourceRequirements `json:"resources,omitempty" yaml:"resources,omitempty"`
	VolumeMounts    []VolumeMount        `json:"volumeMounts,omitempty" yaml:"volumeMounts,omitempty"`
	ReadinessProbe  *Probe               `json:"readinessProbe,omitempty" yaml:"readinessProbe,omitempty"`
	LivenessProbe   *Probe               `json:"livenessProbe,omitempty" yaml:"livenessProbe,omitempty"`
	StartupProbe    *Probe               `json:"startupProbe,omitempty" yaml:"startupProbe,omitempty"`
	SecurityContext *SecurityContext     `json:"securityContext,omitempty" yaml:"securityContext,omitempty"`
}

type ConfigMapVolumeSource struct {
	Name string `json:"name" yaml:"name"`
}

type SecretVolumeSource struct {
	SecretName string `json:"secretName" yaml:"secretName"`
}

type PVCVolumeSource struct {
	ClaimName string `json:"claimName" yaml:"claimName"`
	ReadOnly  bool   `json:"readOnly,omitempty" yaml:"readOnly,omitempty"`
}

type Volume struct {
	Name                  string                 `json:"name" yaml:"name"`
	ConfigMap             *ConfigMapVolumeSource `json:"configMap,omitempty" yaml:"configMap,omitempty"`
	Secret                *SecretVolumeSource    `json:"secret,omitempty" yaml:"secret,omitempty"`
	EmptyDir              *struct{}              `json:"emptyDir,omitempty" yaml:"emptyDir,omitempty"`
	PersistentVolumeClaim *PVCVolumeSource       `json:"persistentVolumeClaim,omitempty" yaml:"persistentVolumeClaim,omitempty"`
}

type PodSpec struct {
	Containers    []Container `json:"containers" yaml:"containers"`
	Volumes       []Volume    `json:"volumes,omitempty" yaml:"volumes,omitempty"`
	RestartPolicy string      `json:"restartPolicy,omitempty" yaml:"restartPolicy,omitempty"`
	NodeName      string      `json:"nodeName,omitempty" yaml:"nodeName,omitempty"`
	// ServiceAccountName is the identity the Pod's processes use with the API server.
	ServiceAccountName           string              `json:"serviceAccountName,omitempty" yaml:"serviceAccountName,omitempty"`
	AutomountServiceAccountToken *bool               `json:"automountServiceAccountToken,omitempty" yaml:"automountServiceAccountToken,omitempty"`
	SecurityContext              *PodSecurityContext `json:"securityContext,omitempty" yaml:"securityContext,omitempty"`
	NodeSelector                 map[string]string   `json:"nodeSelector,omitempty" yaml:"nodeSelector,omitempty"`
	HostNetwork                  bool                `json:"hostNetwork,omitempty" yaml:"hostNetwork,omitempty"`
	HostPID                      bool                `json:"hostPID,omitempty" yaml:"hostPID,omitempty"`
	HostIPC                      bool                `json:"hostIPC,omitempty" yaml:"hostIPC,omitempty"`
}

type ContainerStatus struct {
	Name         string `json:"name"`
	Image        string `json:"image"`
	Ready        bool   `json:"ready"`
	RestartCount int    `json:"restartCount"`
	State        string `json:"state"`  // waiting | running | terminated
	Reason       string `json:"reason"` // ContainerCreating, ErrImagePull, CrashLoopBackOff, ...
	Message      string `json:"message,omitempty"`
	// LastState and ExitCode describe the most recent termination.
	LastState string `json:"lastState,omitempty"`
	ExitCode  int    `json:"exitCode,omitempty"`
	// Started is true once the startup probe (if any) has succeeded.
	Started bool `json:"started,omitempty"`
	// StartTick is the tick the current container instance started running.
	StartTick int64 `json:"startTick,omitempty"`
	// ProbeFailures counts consecutive liveness failures of a running app.
	ProbeFailures int `json:"probeFailures,omitempty"`
	// ProbeLoop marks a container the kubelet keeps killing because a probe
	// can never pass; it stays in CrashLoopBackOff until the Pod is replaced.
	ProbeLoop bool `json:"probeLoop,omitempty"`
	// PreviousLogs are the log lines of the last terminated instance.
	PreviousLogs []string `json:"previousLogs,omitempty"`
}

type PodStatus struct {
	Phase             string            `json:"phase"`
	Reason            string            `json:"reason,omitempty"`
	Ready             bool              `json:"ready"`
	PodIP             string            `json:"podIP,omitempty"`
	ContainerStatuses []ContainerStatus `json:"containerStatuses,omitempty"`
	StartedTick       int64             `json:"startedTick,omitempty"`
	LastTick          int64             `json:"lastTick"`
}

type Pod struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     PodSpec    `json:"spec"`
	Status   PodStatus  `json:"status"`
	// FS is the Pod's simulated writable storage, never rendered in manifests:
	// emptyDir contents per volume and each container's writable layer.
	FS *PodFS `json:"fs,omitempty"`
}

// PodFS holds files written with kubectl exec. Paths in EmptyDirs are
// relative to the volume root; paths in Layers are absolute.
type PodFS struct {
	EmptyDirs map[string]map[string]string `json:"emptyDirs,omitempty"`
	Layers    map[string]map[string]string `json:"layers,omitempty"`
	// LayerRestarts records the container restart count when its layer was
	// written: a restarted container starts from a clean image filesystem.
	LayerRestarts map[string]int `json:"layerRestarts,omitempty"`
}

type LabelSelector struct {
	MatchLabels map[string]string `json:"matchLabels,omitempty" yaml:"matchLabels,omitempty"`
}

type PodTemplate struct {
	Metadata struct {
		Labels      map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
		Annotations map[string]string `json:"annotations,omitempty" yaml:"annotations,omitempty"`
	} `json:"metadata" yaml:"metadata"`
	Spec PodSpec `json:"spec" yaml:"spec"`
}

type DeploymentSpec struct {
	Replicas int           `json:"replicas"`
	Selector LabelSelector `json:"selector"`
	Template PodTemplate   `json:"template"`
	Strategy string        `json:"strategy"`
}

type DeploymentStatus struct {
	Replicas            int   `json:"replicas"`
	ReadyReplicas       int   `json:"readyReplicas"`
	AvailableReplicas   int   `json:"availableReplicas"`
	UpdatedReplicas     int   `json:"updatedReplicas"`
	UnavailableReplicas int   `json:"unavailableReplicas"`
	ObservedGeneration  int64 `json:"observedGeneration"`
}

type Deployment struct {
	Metadata ObjectMeta       `json:"metadata"`
	Spec     DeploymentSpec   `json:"spec"`
	Status   DeploymentStatus `json:"status"`
	// Revision is the current rollout revision; ChangeCause records what triggered it.
	Revision int `json:"revision"`
}

type ReplicaSet struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     struct {
		Replicas int           `json:"replicas"`
		Selector LabelSelector `json:"selector"`
		Template PodTemplate   `json:"template"`
	} `json:"spec"`
	Status struct {
		Replicas          int `json:"replicas"`
		ReadyReplicas     int `json:"readyReplicas"`
		AvailableReplicas int `json:"availableReplicas"`
	} `json:"status"`
	Revision     int    `json:"revision"`
	TemplateHash string `json:"templateHash"`
	ChangeCause  string `json:"changeCause,omitempty"`
	// CreateError is the last reason the API server rejected a new Pod
	// (quota, LimitRange); empty once Pods can be created again.
	CreateError string `json:"createError,omitempty"`
	CreateTick  int64  `json:"createTick,omitempty"`
}

type ServicePort struct {
	Name       string `json:"name,omitempty" yaml:"name,omitempty"`
	Protocol   string `json:"protocol,omitempty" yaml:"protocol,omitempty"`
	Port       int    `json:"port" yaml:"port"`
	TargetPort int    `json:"targetPort,omitempty" yaml:"targetPort,omitempty"`
	NodePort   int    `json:"nodePort,omitempty" yaml:"nodePort,omitempty"`
}

type Service struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     struct {
		Type      string            `json:"type"`
		Selector  map[string]string `json:"selector"`
		Ports     []ServicePort     `json:"ports"`
		ClusterIP string            `json:"clusterIP"`
	} `json:"spec"`
	ExternalIP string `json:"externalIP,omitempty"`
}

// Endpoint is one ready Pod address selected by a Service.
type Endpoint struct {
	PodName string `json:"podName"`
	IP      string `json:"ip"`
	Port    int    `json:"port"`
	Node    string `json:"node"`
}

type ConfigMap struct {
	Metadata ObjectMeta        `json:"metadata"`
	Data     map[string]string `json:"data"`
}

type Secret struct {
	Metadata ObjectMeta `json:"metadata"`
	Type     string     `json:"type"`
	// Data holds plain values internally; it is base64-encoded when rendered,
	// exactly as Kubernetes does. Base64 is encoding, not encryption.
	Data map[string]string `json:"data"`
}

type Namespace struct {
	Metadata ObjectMeta `json:"metadata"`
}

type Node struct {
	Name         string            `json:"name"`
	Roles        string            `json:"roles"`
	Labels       map[string]string `json:"labels"`
	InternalIP   string            `json:"internalIP"`
	PodCIDR      string            `json:"podCIDR"`
	CPUMilli     int               `json:"cpuMilli"`
	MemoryMi     int               `json:"memoryMi"`
	Schedulable  bool              `json:"schedulable"`
	Ready        bool              `json:"ready"`
	Version      string            `json:"version"`
	CreationTime time.Time         `json:"creationTimestamp"`
	NextIP       int               `json:"nextIP"`
}

type Event struct {
	Tick      int64     `json:"tick"`
	Time      time.Time `json:"time"`
	Namespace string    `json:"namespace"`
	Type      string    `json:"type"` // Normal | Warning
	Reason    string    `json:"reason"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Message   string    `json:"message"`
	Count     int       `json:"count"`
}
