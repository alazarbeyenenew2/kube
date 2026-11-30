package simulator

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------- schema

type ftype int

const (
	tString ftype = iota
	tInt
	tBool
	tStringMap
	tObject
	tList
	tEmptyObject
	tStringList
	tAny
)

type schema struct {
	t        ftype
	fields   map[string]*schema
	item     *schema
	required []string
	enum     []string
	note     string // explanation for fields the simulator deliberately ignores
}

func obj(req []string, fields map[string]*schema) *schema {
	return &schema{t: tObject, fields: fields, required: req}
}
func list(item *schema) *schema { return &schema{t: tList, item: item} }

var (
	sString   = &schema{t: tString}
	sInt      = &schema{t: tInt}
	sBool     = &schema{t: tBool}
	sStrMap   = &schema{t: tStringMap}
	sStrList  = &schema{t: tStringList}
	sEmptyObj = &schema{t: tEmptyObject}
	sAny      = &schema{t: tAny}
	sProtocol = &schema{t: tString, enum: []string{"TCP", "UDP", "SCTP"}}
	sQuantMap = &schema{t: tStringMap}
	sMetadata = obj([]string{"name"}, map[string]*schema{"name": sString, "namespace": sString, "labels": sStrMap, "annotations": sStrMap,
		"uid": sAny, "creationTimestamp": sAny, "generation": sAny, "resourceVersion": sAny, "managedFields": sAny, "ownerReferences": sAny})
	sTmplMeta = obj(nil, map[string]*schema{"labels": sStrMap, "annotations": sStrMap, "name": sString, "creationTimestamp": sAny})
	sKeyRef   = obj([]string{"name", "key"}, map[string]*schema{"name": sString, "key": sString, "optional": sBool})
	sNameRef  = obj([]string{"name"}, map[string]*schema{"name": sString, "optional": sBool})
	sProbe    = obj(nil, map[string]*schema{
		"httpGet":             obj([]string{"port"}, map[string]*schema{"path": sString, "port": sInt, "scheme": {t: tString, enum: []string{"HTTP"}}, "httpHeaders": sAny}),
		"tcpSocket":           obj([]string{"port"}, map[string]*schema{"port": sInt}),
		"exec":                obj([]string{"command"}, map[string]*schema{"command": sStrList}),
		"initialDelaySeconds": sInt, "periodSeconds": sInt, "timeoutSeconds": sInt, "failureThreshold": sInt, "successThreshold": sInt,
		"terminationGracePeriodSeconds": sAny,
	})
	sSeccomp   = obj([]string{"type"}, map[string]*schema{"type": {t: tString, enum: []string{"RuntimeDefault", "Unconfined", "Localhost"}}, "localhostProfile": sString})
	sCtrSecCtx = obj(nil, map[string]*schema{
		"runAsUser": sInt, "runAsGroup": sInt, "runAsNonRoot": sBool, "readOnlyRootFilesystem": sBool,
		"allowPrivilegeEscalation": sBool, "privileged": sBool, "seccompProfile": sSeccomp,
		"capabilities": obj(nil, map[string]*schema{"add": sStrList, "drop": sStrList}),
		"procMount":    sAny, "seLinuxOptions": sAny, "windowsOptions": sAny, "appArmorProfile": sAny,
	})
	sPodSecCtx = obj(nil, map[string]*schema{
		"runAsUser": sInt, "runAsGroup": sInt, "runAsNonRoot": sBool, "fsGroup": sInt, "seccompProfile": sSeccomp,
		"supplementalGroups": sAny, "fsGroupChangePolicy": sAny, "seLinuxOptions": sAny, "sysctls": sAny, "windowsOptions": sAny, "appArmorProfile": sAny,
	})
	sContainer = obj([]string{"name", "image"}, map[string]*schema{
		"name": sString, "image": sString, "command": sStrList, "args": sStrList,
		"imagePullPolicy": {t: tString, enum: []string{"Always", "IfNotPresent", "Never"}},
		"ports":           list(obj([]string{"containerPort"}, map[string]*schema{"name": sString, "containerPort": sInt, "protocol": sProtocol})),
		"env": list(obj([]string{"name"}, map[string]*schema{"name": sString, "value": sString,
			"valueFrom": obj(nil, map[string]*schema{"configMapKeyRef": sKeyRef, "secretKeyRef": sKeyRef})})),
		"envFrom":        list(obj(nil, map[string]*schema{"configMapRef": sNameRef, "secretRef": sNameRef, "prefix": sString})),
		"resources":      obj(nil, map[string]*schema{"requests": sQuantMap, "limits": sQuantMap}),
		"volumeMounts":   list(obj([]string{"name", "mountPath"}, map[string]*schema{"name": sString, "mountPath": sString, "readOnly": sBool})),
		"readinessProbe": sProbe, "livenessProbe": sProbe, "startupProbe": sProbe, "securityContext": sCtrSecCtx,
		"workingDir": sString, "terminationMessagePath": sAny, "terminationMessagePolicy": sAny,
	})
	sPodSpec = obj([]string{"containers"}, map[string]*schema{
		"containers":         list(sContainer),
		"restartPolicy":      {t: tString, enum: []string{"Always", "OnFailure", "Never"}},
		"nodeName":           sString,
		"serviceAccountName": sString, "automountServiceAccountToken": sBool, "securityContext": sPodSecCtx,
		"dnsPolicy": sAny, "schedulerName": sAny, "terminationGracePeriodSeconds": sAny, "nodeSelector": sStrMap,
		"hostNetwork": sBool, "hostPID": sBool, "hostIPC": sBool,
		"volumes": list(obj([]string{"name"}, map[string]*schema{"name": sString,
			"configMap":             obj([]string{"name"}, map[string]*schema{"name": sString}),
			"secret":                obj([]string{"secretName"}, map[string]*schema{"secretName": sString}),
			"emptyDir":              obj(nil, map[string]*schema{"medium": sString, "sizeLimit": sString}),
			"persistentVolumeClaim": obj([]string{"claimName"}, map[string]*schema{"claimName": sString, "readOnly": sBool})})),
	})
	sSelector   = obj([]string{"matchLabels"}, map[string]*schema{"matchLabels": sStrMap})
	sTemplate   = obj([]string{"metadata", "spec"}, map[string]*schema{"metadata": sTmplMeta, "spec": sPodSpec})
	sDeploySpec = obj([]string{"selector", "template"}, map[string]*schema{
		"replicas": sInt, "selector": sSelector, "template": sTemplate, "revisionHistoryLimit": sInt, "minReadySeconds": sInt,
		"progressDeadlineSeconds": sInt, "strategy": obj(nil, map[string]*schema{"type": {t: tString, enum: []string{"RollingUpdate", "Recreate"}},
			"rollingUpdate": obj(nil, map[string]*schema{"maxSurge": sString, "maxUnavailable": sString})}),
	})
	sServiceSpec = obj([]string{"ports"}, map[string]*schema{
		"type":     {t: tString, enum: []string{"ClusterIP", "NodePort", "LoadBalancer"}},
		"selector": sStrMap, "clusterIP": sAny, "clusterIPs": sAny, "ipFamilies": sAny, "ipFamilyPolicy": sAny, "sessionAffinity": sAny, "internalTrafficPolicy": sAny,
		"ports": list(obj([]string{"port"}, map[string]*schema{"name": sString, "port": sInt, "targetPort": sInt, "nodePort": sInt, "protocol": sProtocol})),
	})
	sAccessModes = list(&schema{t: tString, enum: []string{"ReadWriteOnce", "ReadOnlyMany", "ReadWriteMany", "ReadWriteOncePod"}})
	sClaimSpec   = obj([]string{"accessModes", "resources"}, map[string]*schema{
		"accessModes":      sAccessModes,
		"resources":        obj([]string{"requests"}, map[string]*schema{"requests": obj([]string{"storage"}, map[string]*schema{"storage": sString}), "limits": sAny}),
		"storageClassName": sString, "volumeName": sString,
		"volumeMode": {t: tString, enum: []string{"Filesystem"}},
	})
	sPVSpec = obj([]string{"capacity", "accessModes"}, map[string]*schema{
		"capacity":                      obj([]string{"storage"}, map[string]*schema{"storage": sString}),
		"accessModes":                   sAccessModes,
		"persistentVolumeReclaimPolicy": {t: tString, enum: []string{"Retain", "Delete"}},
		"storageClassName":              sString,
		"volumeMode":                    {t: tString, enum: []string{"Filesystem"}},
		"hostPath":                      obj([]string{"path"}, map[string]*schema{"path": sString, "type": sString}),
		"local":                         obj([]string{"path"}, map[string]*schema{"path": sString}),
		"claimRef":                      obj([]string{"name"}, map[string]*schema{"name": sString, "namespace": sString, "kind": sAny, "apiVersion": sAny, "uid": sAny, "resourceVersion": sAny}),
		"nodeAffinity":                  sAny, "mountOptions": sAny,
	})
	sStatefulSetSpec = obj([]string{"selector", "template"}, map[string]*schema{
		"replicas": sInt, "serviceName": sString, "selector": sSelector, "template": sTemplate,
		"volumeClaimTemplates": list(obj([]string{"metadata", "spec"}, map[string]*schema{
			"apiVersion": sAny, "kind": sAny,
			"metadata": obj([]string{"name"}, map[string]*schema{"name": sString, "labels": sStrMap, "annotations": sStrMap, "creationTimestamp": sAny}),
			"spec":     sClaimSpec, "status": sAny})),
		"podManagementPolicy": {t: tString, enum: []string{"OrderedReady", "Parallel"}},
		"updateStrategy": obj(nil, map[string]*schema{"type": {t: tString, enum: []string{"RollingUpdate", "OnDelete"}},
			"rollingUpdate": obj(nil, map[string]*schema{"partition": sInt, "maxUnavailable": sAny})}),
		"persistentVolumeClaimRetentionPolicy": obj(nil, map[string]*schema{"whenDeleted": {t: tString, enum: []string{"Retain", "Delete"}}, "whenScaled": {t: tString, enum: []string{"Retain", "Delete"}}}),
		"minReadySeconds":                      sInt, "revisionHistoryLimit": sInt, "ordinals": sAny,
	})
)

var (
	sIngBackend = obj([]string{"service"}, map[string]*schema{"service": obj([]string{"name", "port"}, map[string]*schema{"name": sString,
		"port": obj(nil, map[string]*schema{"number": sInt, "name": sString})})})
	sRules       = list(obj([]string{"verbs"}, map[string]*schema{"apiGroups": sStrList, "resources": sStrList, "verbs": sStrList, "resourceNames": sStrList}))
	sSubjects    = list(obj([]string{"kind", "name"}, map[string]*schema{"kind": {t: tString, enum: []string{"ServiceAccount", "User", "Group"}}, "name": sString, "namespace": sString, "apiGroup": sString}))
	sRoleRef     = obj([]string{"apiGroup", "kind", "name"}, map[string]*schema{"apiGroup": sString, "kind": {t: tString, enum: []string{"Role", "ClusterRole"}}, "name": sString})
	sOptSelector = obj(nil, map[string]*schema{"matchLabels": sStrMap})
	sPeer        = obj(nil, map[string]*schema{"podSelector": sOptSelector, "namespaceSelector": sOptSelector,
		"ipBlock": obj([]string{"cidr"}, map[string]*schema{"cidr": sString, "except": sStrList})})
	sNetPort = obj(nil, map[string]*schema{"protocol": {t: tString, enum: []string{"TCP", "UDP", "SCTP"}}, "port": sInt, "endPort": sInt})
)

type kindSchema struct {
	apiVersion string
	root       *schema
}

var kindSchemas = map[string]kindSchema{
	"Pod":        {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sPodSpec, "status": sAny})},
	"Deployment": {"apps/v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sDeploySpec, "status": sAny})},
	"Service":    {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sServiceSpec, "status": sAny})},
	"ConfigMap":  {"v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "data": sStrMap})},
	"Secret": {"v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"type": sString, "data": sStrMap, "stringData": sStrMap})},
	"Namespace":             {"v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sAny, "status": sAny})},
	"StatefulSet":           {"apps/v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sStatefulSetSpec, "status": sAny})},
	"PersistentVolumeClaim": {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sClaimSpec, "status": sAny})},
	"PersistentVolume":      {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "spec": sPVSpec, "status": sAny})},
	"ResourceQuota": {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"spec": obj([]string{"hard"}, map[string]*schema{"hard": sStrMap}), "status": sAny})},
	"LimitRange": {"v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"spec": obj([]string{"limits"}, map[string]*schema{"limits": list(obj([]string{"type"}, map[string]*schema{
			"type":    {t: tString, enum: []string{"Container", "Pod", "PersistentVolumeClaim"}},
			"default": sStrMap, "defaultRequest": sStrMap, "min": sStrMap, "max": sStrMap, "maxLimitRequestRatio": sStrMap}))})})},
	"HorizontalPodAutoscaler": {"autoscaling/v2", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "status": sAny,
		"spec": obj([]string{"scaleTargetRef", "maxReplicas"}, map[string]*schema{
			"scaleTargetRef": obj([]string{"kind", "name"}, map[string]*schema{"apiVersion": sString, "kind": sString, "name": sString}),
			"minReplicas":    sInt, "maxReplicas": sInt,
			"metrics": list(obj([]string{"type"}, map[string]*schema{"type": {t: tString, enum: []string{"Resource"}},
				"resource": obj([]string{"name", "target"}, map[string]*schema{"name": {t: tString, enum: []string{"cpu", "memory"}},
					"target": obj([]string{"type"}, map[string]*schema{"type": {t: tString, enum: []string{"Utilization", "AverageValue"}}, "averageUtilization": sInt, "averageValue": sString})})})),
			"behavior": obj(nil, map[string]*schema{"scaleDown": obj(nil, map[string]*schema{"stabilizationWindowSeconds": sInt})}),
		})})},
	"Ingress": {"networking.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "status": sAny,
		"spec": obj(nil, map[string]*schema{"ingressClassName": sString, "defaultBackend": sIngBackend,
			"tls": list(obj(nil, map[string]*schema{"hosts": sStrList, "secretName": sString})),
			"rules": list(obj(nil, map[string]*schema{"host": sString, "http": obj([]string{"paths"}, map[string]*schema{
				"paths": list(obj([]string{"backend"}, map[string]*schema{"path": sString, "pathType": sString, "backend": sIngBackend}))})}))})})},
	"IngressClass": {"networking.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"spec": obj([]string{"controller"}, map[string]*schema{"controller": sString})})},
	"ServiceAccount": {"v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"automountServiceAccountToken": sBool, "secrets": sAny, "imagePullSecrets": sAny})},
	"Role":        {"rbac.authorization.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "rules": sRules})},
	"ClusterRole": {"rbac.authorization.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata, "rules": sRules})},
	"RoleBinding": {"rbac.authorization.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "roleRef"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"subjects": sSubjects, "roleRef": sRoleRef})},
	"ClusterRoleBinding": {"rbac.authorization.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "roleRef"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"subjects": sSubjects, "roleRef": sRoleRef})},
	"NetworkPolicy": {"networking.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "spec"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"spec": obj([]string{"podSelector"}, map[string]*schema{"podSelector": sOptSelector, "policyTypes": sStrList,
			"ingress": list(obj(nil, map[string]*schema{"from": list(sPeer), "ports": list(sNetPort)})),
			"egress":  list(obj(nil, map[string]*schema{"to": list(sPeer), "ports": list(sNetPort)}))})})},
	"StorageClass": {"storage.k8s.io/v1", obj([]string{"apiVersion", "kind", "metadata", "provisioner"}, map[string]*schema{"apiVersion": sString, "kind": sString, "metadata": sMetadata,
		"provisioner": sString, "reclaimPolicy": {t: tString, enum: []string{"Delete", "Retain"}}, "volumeBindingMode": {t: tString, enum: []string{"Immediate", "WaitForFirstConsumer"}},
		"allowVolumeExpansion": sBool, "parameters": sStrMap, "mountOptions": sAny, "allowedTopologies": sAny})},
}

// ValidationError is a line-level manifest problem.
type ValidationError struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (e ValidationError) String() string {
	if e.Path != "" {
		return fmt.Sprintf("line %d: %s: %s", e.Line, e.Path, e.Message)
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Message)
}

func levenshtein(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func suggest(name string, fields map[string]*schema) string {
	best, bestD := "", 4
	for f := range fields {
		if d := levenshtein(name, f); d < bestD {
			best, bestD = f, d
		}
	}
	if best != "" {
		return fmt.Sprintf(" (did you mean %q?)", best)
	}
	return ""
}

var knownButUnsupported = map[string]string{
	"nodeSelector": "nodeSelector", "affinity": "affinity", "tolerations": "tolerations", "initContainers": "init containers",
	"securityContext": "security contexts (covered in the RBAC & security module)", "hostNetwork": "host networking",
	"hostPath":              "hostPath volumes in Pods (use a PersistentVolume with hostPath instead)",
	"externalTrafficPolicy": "externalTrafficPolicy", "sessionAffinity": "sessionAffinity", "clusterIP": "setting clusterIP explicitly",
}

func validateNode(n *yaml.Node, s *schema, path string, errs *[]ValidationError) {
	add := func(node *yaml.Node, msg string) {
		*errs = append(*errs, ValidationError{Line: node.Line, Column: node.Column, Path: path, Message: msg})
	}
	if n.Kind == yaml.AliasNode {
		add(n, "YAML aliases are not supported")
		return
	}
	if s.t == tAny {
		return
	}
	if n.Tag == "!!null" {
		if s.t == tEmptyObject || s.t == tObject && len(s.required) == 0 {
			return
		}
		add(n, "value is empty (null); did you forget to indent the fields below it?")
		return
	}
	switch s.t {
	case tString:
		if n.Kind != yaml.ScalarNode {
			add(n, "expected a string")
			return
		}
		if len(s.enum) > 0 {
			for _, e := range s.enum {
				if e == n.Value {
					return
				}
			}
			add(n, fmt.Sprintf("unsupported value %q: supported values: %s", n.Value, strings.Join(s.enum, ", ")))
		}
	case tInt:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
			msg := fmt.Sprintf("expected an integer, got %q", n.Value)
			if n.Tag == "!!str" {
				if _, err := strconv.Atoi(n.Value); err == nil {
					msg = fmt.Sprintf("expected an integer, got the string %q (remove the quotes)", n.Value)
				} else if strings.HasSuffix(path, "targetPort") || strings.HasSuffix(path, ".port") {
					msg = fmt.Sprintf("named ports (%q) are not supported by the simulator; use the port number", n.Value)
				}
			}
			add(n, msg)
		}
	case tBool:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
			add(n, fmt.Sprintf("expected true or false, got %q", n.Value))
		}
	case tStringList:
		if n.Kind != yaml.SequenceNode {
			add(n, "expected a list of strings, e.g. [\"sleep\", \"3600\"]")
			return
		}
		for _, it := range n.Content {
			if it.Kind != yaml.ScalarNode {
				*errs = append(*errs, ValidationError{Line: it.Line, Column: it.Column, Path: path, Message: "list items must be strings"})
			}
		}
	case tStringMap:
		if n.Kind != yaml.MappingNode {
			add(n, "expected a map of key: value pairs")
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			v := n.Content[i+1]
			if v.Kind != yaml.ScalarNode {
				*errs = append(*errs, ValidationError{Line: v.Line, Column: v.Column, Path: path + "." + n.Content[i].Value, Message: "value must be a string"})
			} else if v.Tag == "!!int" || v.Tag == "!!bool" || v.Tag == "!!float" {
				if strings.HasSuffix(path, "labels") || strings.HasSuffix(path, "matchLabels") || strings.HasSuffix(path, "selector") || strings.HasSuffix(path, "data") || strings.HasSuffix(path, "annotations") {
					*errs = append(*errs, ValidationError{Line: v.Line, Column: v.Column, Path: path + "." + n.Content[i].Value,
						Message: fmt.Sprintf("value %s must be a string; wrap it in quotes: \"%s\"", v.Value, v.Value)})
				}
			}
		}
	case tEmptyObject:
		if n.Kind != yaml.MappingNode {
			add(n, "expected {}")
		}
	case tList:
		if n.Kind != yaml.SequenceNode {
			add(n, "expected a list (items start with '- ')")
			return
		}
		for i, it := range n.Content {
			validateNode(it, s.item, fmt.Sprintf("%s[%d]", path, i), errs)
		}
	case tObject:
		if n.Kind != yaml.MappingNode {
			add(n, "expected an object with fields")
			return
		}
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			child := k.Value
			p := child
			if path != "" {
				p = path + "." + child
			}
			if seen[child] {
				*errs = append(*errs, ValidationError{Line: k.Line, Column: k.Column, Path: p, Message: "duplicate field"})
			}
			seen[child] = true
			fs, ok := s.fields[child]
			if !ok {
				msg := "unknown field" + suggest(child, s.fields)
				if what, known := knownButUnsupported[child]; known {
					msg = fmt.Sprintf("%s is valid Kubernetes but not supported by this simulator yet", what)
				}
				*errs = append(*errs, ValidationError{Line: k.Line, Column: k.Column, Path: p, Message: msg})
				continue
			}
			validateNode(v, fs, p, errs)
		}
		for _, r := range s.required {
			if !seen[r] {
				p := r
				if path != "" {
					p = path + "." + r
				}
				*errs = append(*errs, ValidationError{Line: n.Line, Column: n.Column, Path: p, Message: "required field is missing"})
			}
		}
	}
}

// ParsedObject is one validated document from a manifest file.
type ParsedObject struct {
	Kind      string
	Name      string
	Namespace string
	node      *yaml.Node
	line      int
}

func mapValue(n *yaml.Node, k string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == k {
			return n.Content[i+1]
		}
	}
	return nil
}

// ParseManifests validates a (multi-document) YAML file and returns either
// objects or a list of line-level errors. Invalid manifests are never
// silently accepted.
func ParseManifests(content string) ([]ParsedObject, []ValidationError) {
	dec := yaml.NewDecoder(bytes.NewReader([]byte(content)))
	objs := []ParsedObject{}
	errs := []ValidationError{}
	for docIdx := 0; ; docIdx++ {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			msg := err.Error()
			line := 0
			if _, rest, ok := strings.Cut(msg, "line "); ok {
				numStr, _, _ := strings.Cut(rest, ":")
				line, _ = strconv.Atoi(numStr)
			}
			msg = strings.TrimPrefix(msg, "yaml: ")
			if strings.Contains(msg, "found character that cannot start any token") {
				msg += " (YAML does not allow tab characters for indentation — use spaces)"
			}
			errs = append(errs, ValidationError{Line: line, Message: "YAML syntax error: " + msg})
			return nil, errs
		}
		if len(doc.Content) == 0 {
			continue
		}
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode {
			errs = append(errs, ValidationError{Line: root.Line, Message: "each YAML document must be a Kubernetes object (a map with apiVersion, kind, metadata)"})
			continue
		}
		kindNode, apiNode := mapValue(root, "kind"), mapValue(root, "apiVersion")
		if kindNode == nil {
			errs = append(errs, ValidationError{Line: root.Line, Path: "kind", Message: "required field is missing (e.g. kind: Pod)"})
			continue
		}
		ks, ok := kindSchemas[kindNode.Value]
		if !ok {
			supported := sortedKeys(kindSchemas)
			msg := fmt.Sprintf("kind %q is not supported by the simulator (supported: %s)", kindNode.Value, strings.Join(supported, ", "))
			for _, s := range supported {
				if strings.EqualFold(s, kindNode.Value) {
					msg = fmt.Sprintf("kind %q is case-sensitive; did you mean %q?", kindNode.Value, s)
				}
			}
			errs = append(errs, ValidationError{Line: kindNode.Line, Column: kindNode.Column, Path: "kind", Message: msg})
			continue
		}
		if apiNode == nil {
			errs = append(errs, ValidationError{Line: root.Line, Path: "apiVersion", Message: fmt.Sprintf("required field is missing (%s uses apiVersion: %s)", kindNode.Value, ks.apiVersion)})
			continue
		}
		if apiNode.Value != ks.apiVersion {
			errs = append(errs, ValidationError{Line: apiNode.Line, Column: apiNode.Column, Path: "apiVersion",
				Message: fmt.Sprintf("no matches for kind %q in version %q — %s is served by apiVersion: %s", kindNode.Value, apiNode.Value, kindNode.Value, ks.apiVersion)})
			continue
		}
		before := len(errs)
		validateNode(root, ks.root, "", &errs)
		if len(errs) > before {
			continue
		}
		md := mapValue(root, "metadata")
		name, ns := "", ""
		if n := mapValue(md, "name"); n != nil {
			name = n.Value
		}
		if n := mapValue(md, "namespace"); n != nil {
			ns = n.Value
		}
		objs = append(objs, ParsedObject{Kind: kindNode.Value, Name: name, Namespace: ns, node: root, line: root.Line})
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if len(objs) == 0 {
		return nil, []ValidationError{{Line: 1, Message: "no objects found in file"}}
	}
	return objs, nil
}

// ---------------------------------------------------------------- decoding

type deployYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		Replicas *int          `yaml:"replicas"`
		Selector LabelSelector `yaml:"selector"`
		Template PodTemplate   `yaml:"template"`
		Strategy struct {
			Type string `yaml:"type"`
		} `yaml:"strategy"`
	} `yaml:"spec"`
}

type serviceYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     struct {
		ClusterIP string            `yaml:"clusterIP"`
		Type      string            `yaml:"type"`
		Selector  map[string]string `yaml:"selector"`
		Ports     []ServicePort     `yaml:"ports"`
	} `yaml:"spec"`
}

type podYAML struct {
	Metadata ObjectMeta `yaml:"metadata"`
	Spec     PodSpec    `yaml:"spec"`
}

type dataYAML struct {
	Metadata   ObjectMeta        `yaml:"metadata"`
	Type       string            `yaml:"type"`
	Data       map[string]string `yaml:"data"`
	StringData map[string]string `yaml:"stringData"`
}

// semanticPodSpec checks a Pod spec; extraVolumes are volume names provided
// elsewhere (a StatefulSet's volumeClaimTemplates).
func semanticPodSpec(s *PodSpec, prefix string, extraVolumes ...string) error {
	vols := map[string]bool{}
	for _, v := range extraVolumes {
		vols[v] = true
	}
	for i, v := range s.Volumes {
		if vols[v.Name] {
			return errf("%s.volumes[%d].name: Duplicate value: %q", prefix, i, v.Name)
		}
		vols[v.Name] = true
		if v.PersistentVolumeClaim != nil && strings.TrimSpace(v.PersistentVolumeClaim.ClaimName) == "" {
			return errf("%s.volumes[%d].persistentVolumeClaim.claimName: Required value", prefix, i)
		}
	}
	names := map[string]bool{}
	for i, ct := range s.Containers {
		if err := validateName("container", ct.Name); err != nil {
			return errf("%s.containers[%d].name: invalid container name %q (lowercase letters, digits and '-')", prefix, i, ct.Name)
		}
		if names[ct.Name] {
			return errf("%s.containers[%d].name: Duplicate value: %q", prefix, i, ct.Name)
		}
		names[ct.Name] = true
		if strings.TrimSpace(ct.Image) == "" {
			return errf("%s.containers[%d].image: Required value", prefix, i)
		}
		for _, p := range ct.Ports {
			if p.ContainerPort < 1 || p.ContainerPort > 65535 {
				return errf("%s.containers[%d].ports: Invalid value: %d: must be between 1 and 65535", prefix, i, p.ContainerPort)
			}
		}
		for res, v := range ct.Resources.Requests {
			if (res != "cpu" && res != "memory") || !ValidQuantity(res, v) {
				return errf("%s.containers[%d].resources.requests.%s: Invalid value: %q", prefix, i, res, v)
			}
		}
		for res, v := range ct.Resources.Limits {
			if (res != "cpu" && res != "memory") || !ValidQuantity(res, v) {
				return errf("%s.containers[%d].resources.limits.%s: Invalid value: %q", prefix, i, res, v)
			}
		}
		if err := checkRequestsWithinLimits(&s.Containers[i]); err != nil {
			return err
		}
		for kind, pr := range map[string]*Probe{"livenessProbe": ct.LivenessProbe, "readinessProbe": ct.ReadinessProbe, "startupProbe": ct.StartupProbe} {
			if err := validateProbe(pr, fmt.Sprintf("%s.containers[%d].%s", prefix, i, kind)); err != nil {
				return err
			}
		}
		for _, m := range ct.VolumeMounts {
			if !vols[m.Name] {
				return errf("%s.containers[%d].volumeMounts.name: Not found: %q (declare it under spec.volumes)", prefix, i, m.Name)
			}
		}
		for _, e := range ct.Env {
			if !envName.MatchString(e.Name) {
				return errf("%s.containers[%d].env.name: Invalid value: %q", prefix, i, e.Name)
			}
			if e.Value != "" && e.ValueFrom != nil {
				return errf("%s.containers[%d].env[%s]: may not have both value and valueFrom", prefix, i, e.Name)
			}
		}
	}
	if len(s.Containers) == 0 {
		return errf("%s.containers: Required value: at least one container is required", prefix)
	}
	if s.RestartPolicy == "" {
		s.RestartPolicy = "Always"
	}
	return nil
}

func (c *Cluster) objectNamespace(o ParsedObject, flagNS string, explicit bool) (string, error) {
	if clusterScoped[resourceForKind[o.Kind]] {
		return "", nil
	}
	ns := o.Namespace
	if ns == "" {
		ns = flagNS
	} else if explicit && flagNS != ns {
		return "", errf("error: the namespace from the provided object %q does not match the namespace %q. You must pass '--namespace=%s' to perform this operation.", ns, flagNS, ns)
	}
	if !c.namespaceExists(ns) {
		return "", errf("Error from server (NotFound): error when creating: namespaces %q not found", ns)
	}
	return ns, nil
}

// ApplyObject creates or updates one object; mode is "apply" or "create".
func (c *Cluster) applyObject(o ParsedObject, ns, mode string) (string, error) {
	res := resourceForKind[o.Kind]
	if err := validateName(o.Kind, o.Name); err != nil {
		return "", err
	}
	ref := resourceRef(res, o.Name)
	exists := c.metaOf(res, ns, o.Name) != nil
	if exists && mode == "create" {
		return "", alreadyExists(res, o.Name)
	}
	if !exists {
		if err := c.checkCapacity(); err != nil {
			return "", errf("error: %v", err)
		}
	}
	if !exists {
		switch res {
		case "services", "configmaps", "secrets", "deployments", "statefulsets":
			if err := c.admitCount(ns, res, o.Name); err != nil {
				return "", err
			}
		}
	}
	switch o.Kind {
	case "ResourceQuota":
		return c.applyQuota(o, ns, ref, exists)
	case "LimitRange":
		return c.applyLimitRange(o, ns, ref, exists)
	case "PersistentVolumeClaim":
		return c.applyPVC(o, ns, ref, exists)
	case "PersistentVolume":
		return c.applyPV(o, ref, exists)
	case "StorageClass":
		return c.applyStorageClass(o, ref, exists)
	case "HorizontalPodAutoscaler":
		return c.applyHPA(o, ns, ref, exists)
	case "Ingress":
		return c.applyIngress(o, ns, ref, exists)
	case "IngressClass":
		return c.applyIngressClass(o, ref, exists)
	case "NetworkPolicy":
		return c.applyNetworkPolicy(o, ns, ref, exists)
	case "ServiceAccount", "Role", "ClusterRole", "RoleBinding", "ClusterRoleBinding":
		return c.applyRBAC(o, ns, ref, exists)
	case "StatefulSet":
		return c.applyStatefulSet(o, ns, ref, exists)
	case "Namespace":
		var ny struct {
			Metadata ObjectMeta `yaml:"metadata"`
		}
		if err := o.node.Decode(&ny); err != nil {
			return "", errf("error: %v", err)
		}
		if err := validateLabels(ny.Metadata.Labels); err != nil {
			return "", err
		}
		if exists {
			n := c.Namespaces[o.Name]
			if reflect.DeepEqual(n.Metadata.Labels, ny.Metadata.Labels) || len(ny.Metadata.Labels) == 0 && len(n.Metadata.Labels) == 0 {
				return ref + " unchanged", nil
			}
			n.Metadata.Labels = ny.Metadata.Labels
			return ref + " configured", nil
		}
		n := &Namespace{Metadata: c.newMeta("", o.Name)}
		n.Metadata.Labels = ny.Metadata.Labels
		c.Namespaces[o.Name] = n
		return ref + " created", nil
	case "Pod":
		var py podYAML
		if err := o.node.Decode(&py); err != nil {
			return "", errf("error: %v", err)
		}
		if err := semanticPodSpec(&py.Spec, "spec"); err != nil {
			return "", errf("The Pod %q is invalid: %v", o.Name, err)
		}
		if err := validateLabels(py.Metadata.Labels); err != nil {
			return "", err
		}
		if exists {
			p := c.Pod(ns, o.Name)
			cur := deepCopyPodSpec(p.Spec)
			want := deepCopyPodSpec(py.Spec)
			want.NodeName = cur.NodeName
			// Only container images may change on a running Pod.
			imgOnly := deepCopyPodSpec(cur)
			if len(imgOnly.Containers) == len(want.Containers) {
				for i := range imgOnly.Containers {
					imgOnly.Containers[i].Image = want.Containers[i].Image
				}
			}
			if !reflect.DeepEqual(jsonNorm(imgOnly), jsonNorm(want)) {
				return "", errf("The Pod %q is invalid: spec: Forbidden: pod updates may not change fields other than `spec.containers[*].image`, `spec.activeDeadlineSeconds` or `spec.tolerations`.\nTip: delete the Pod and apply it again, or use a Deployment so changes roll out automatically.", o.Name)
			}
			changed := !reflect.DeepEqual(jsonNorm(cur), jsonNorm(want)) || !reflect.DeepEqual(p.Metadata.Labels, py.Metadata.Labels) || !reflect.DeepEqual(p.Metadata.Annotations, py.Metadata.Annotations)
			if !changed {
				return ref + " unchanged", nil
			}
			for i := range p.Spec.Containers {
				if p.Spec.Containers[i].Image != want.Containers[i].Image {
					p.Spec.Containers[i].Image = want.Containers[i].Image
					p.Status.ContainerStatuses[i] = ContainerStatus{Name: p.Spec.Containers[i].Name, Image: want.Containers[i].Image, State: "waiting", Reason: "ContainerCreating"}
					if p.FS != nil {
						delete(p.FS.Layers, p.Spec.Containers[i].Name) // a new container starts from the image
					}
					p.Status.StartedTick = c.Tick
					c.event(ns, "Normal", "Killing", "Pod", o.Name, "Container "+p.Spec.Containers[i].Name+" definition changed, will be restarted")
				}
			}
			p.Metadata.Labels, p.Metadata.Annotations = py.Metadata.Labels, py.Metadata.Annotations
			return ref + " configured", nil
		}
		p := &Pod{Metadata: c.newMeta(ns, o.Name), Spec: py.Spec}
		p.Metadata.Labels, p.Metadata.Annotations = py.Metadata.Labels, py.Metadata.Annotations
		p.Spec.NodeName = ""
		if err := c.admitPod(p); err != nil {
			return "", errf("Error from server (Forbidden): %v", err)
		}
		c.initPodStatus(p)
		c.Pods[key(ns, o.Name)] = p
		return ref + " created", nil
	case "Deployment":
		var dy deployYAML
		if err := o.node.Decode(&dy); err != nil {
			return "", errf("error: %v", err)
		}
		if err := semanticPodSpec(&dy.Spec.Template.Spec, "spec.template.spec"); err != nil {
			return "", errf("The Deployment %q is invalid: %v", o.Name, err)
		}
		sel := dy.Spec.Selector.MatchLabels
		if len(sel) == 0 {
			return "", errf("The Deployment %q is invalid: spec.selector: Invalid value: empty selector is invalid for deployment", o.Name)
		}
		if !matchesSelector(sel, dy.Spec.Template.Metadata.Labels) {
			return "", errf("The Deployment %q is invalid: spec.template.metadata.labels: Invalid value: %s: `selector` does not match template `labels`\nTip: every key in spec.selector.matchLabels must also appear in spec.template.metadata.labels.", o.Name, labelString(dy.Spec.Template.Metadata.Labels))
		}
		if err := validateLabels(dy.Spec.Template.Metadata.Labels); err != nil {
			return "", err
		}
		replicas := 1
		if dy.Spec.Replicas != nil {
			replicas = *dy.Spec.Replicas
		} else if d := c.Deployment(ns, o.Name); exists && d != nil {
			// Without spec.replicas, apply leaves the current count alone
			// (it may be managed by kubectl scale or an autoscaler).
			replicas = d.Spec.Replicas
		}
		if replicas < 0 || replicas > 20 {
			return "", errf("The Deployment %q is invalid: spec.replicas: the simulator supports 0 to 20 replicas", o.Name)
		}
		if exists {
			d := c.Deployment(ns, o.Name)
			if !reflect.DeepEqual(d.Spec.Selector.MatchLabels, sel) {
				return "", errf("The Deployment %q is invalid: spec.selector: Invalid value: %s: field is immutable", o.Name, labelString(sel))
			}
			newTmpl := dy.Spec.Template
			tmplChanged := templateHash(newTmpl) != templateHash(d.Spec.Template) || !reflect.DeepEqual(newTmpl.Metadata.Annotations, d.Spec.Template.Metadata.Annotations)
			metaChanged := !reflect.DeepEqual(d.Metadata.Labels, dy.Metadata.Labels)
			if !tmplChanged && d.Spec.Replicas == replicas && !metaChanged && d.Spec.Strategy == dy.Spec.Strategy.Type {
				return ref + " unchanged", nil
			}
			d.Spec.Replicas = replicas
			d.Spec.Strategy = dy.Spec.Strategy.Type
			d.Metadata.Labels = dy.Metadata.Labels
			if tmplChanged {
				d.Spec.Template = newTmpl
				c.bumpTemplate(d, dy.Metadata.Annotations["kubernetes.io/change-cause"])
			}
			return ref + " configured", nil
		}
		d := &Deployment{Metadata: c.newMeta(ns, o.Name)}
		d.Metadata.Generation = 1
		d.Metadata.Labels, d.Metadata.Annotations = dy.Metadata.Labels, dy.Metadata.Annotations
		d.Spec.Replicas = replicas
		d.Spec.Selector.MatchLabels = sel
		d.Spec.Template = dy.Spec.Template
		d.Spec.Strategy = dy.Spec.Strategy.Type
		c.Deployments[key(ns, o.Name)] = d
		return ref + " created", nil
	case "Service":
		var sy serviceYAML
		if err := o.node.Decode(&sy); err != nil {
			return "", errf("error: %v", err)
		}
		typ := orDefault(sy.Spec.Type, "ClusterIP")
		headless := sy.Spec.ClusterIP == "None"
		if headless && typ != "ClusterIP" {
			return "", errf("The Service %q is invalid: spec.clusterIP: Invalid value: \"None\": may only be set to \"None\" for ClusterIP Services", o.Name)
		}
		for i, p := range sy.Spec.Ports {
			if p.Port < 1 || p.Port > 65535 {
				return "", errf("The Service %q is invalid: spec.ports[%d].port: Invalid value: %d: must be between 1 and 65535", o.Name, i, p.Port)
			}
			if p.NodePort != 0 && (typ == "ClusterIP" || p.NodePort < 30000 || p.NodePort > 32767) {
				return "", errf("The Service %q is invalid: spec.ports[%d].nodePort: Invalid value: %d: nodePort must be in the range 30000-32767 and requires type NodePort or LoadBalancer", o.Name, i, p.NodePort)
			}
			if len(sy.Spec.Ports) > 1 && p.Name == "" {
				return "", errf("The Service %q is invalid: spec.ports[%d].name: Required value: names are required when a Service has more than one port", o.Name, i)
			}
			if sy.Spec.Ports[i].Protocol == "" {
				sy.Spec.Ports[i].Protocol = "TCP"
			}
			if sy.Spec.Ports[i].TargetPort == 0 {
				sy.Spec.Ports[i].TargetPort = p.Port
			}
		}
		if exists {
			s := c.Service(ns, o.Name)
			if (s.Spec.ClusterIP == "None") != headless {
				return "", errf("The Service %q is invalid: spec.clusterIPs[0]: Invalid value: []string{%q}: may not change once set\nTip: delete the Service and create it again to switch between headless and normal.", o.Name, orDefault(sy.Spec.ClusterIP, "<auto>"))
			}
			if s.Spec.Type == typ && reflect.DeepEqual(s.Spec.Selector, sy.Spec.Selector) && portsEqual(s.Spec.Ports, sy.Spec.Ports) && reflect.DeepEqual(s.Metadata.Labels, sy.Metadata.Labels) {
				return ref + " unchanged", nil
			}
			s.Spec.Type, s.Spec.Selector, s.Metadata.Labels = typ, sy.Spec.Selector, sy.Metadata.Labels
			s.Spec.Ports = sy.Spec.Ports
			c.assignServiceIPs(s)
			return ref + " configured", nil
		}
		s := &Service{Metadata: c.newMeta(ns, o.Name)}
		s.Metadata.Labels = sy.Metadata.Labels
		s.Spec.Type, s.Spec.Selector, s.Spec.Ports = typ, sy.Spec.Selector, sy.Spec.Ports
		if headless {
			s.Spec.ClusterIP = "None"
		}
		c.assignServiceIPs(s)
		c.Services[key(ns, o.Name)] = s
		return ref + " created", nil
	case "ConfigMap", "Secret":
		var dy dataYAML
		if err := o.node.Decode(&dy); err != nil {
			return "", errf("error: %v", err)
		}
		data := map[string]string{}
		for k, v := range dy.Data {
			if !envName.MatchString(k) {
				return "", errf("The %s %q is invalid: data[%s]: Invalid value: a valid key must consist of alphanumeric characters, '-', '_' or '.'", o.Kind, o.Name, k)
			}
			if o.Kind == "Secret" {
				b, err := base64.StdEncoding.DecodeString(v)
				if err != nil {
					return "", errf("Error from server (BadRequest): error decoding Secret data[%s]: illegal base64 data.\nTip: values under 'data' must be base64-encoded; use 'stringData' for plain text.", k)
				}
				v = string(b)
			}
			data[k] = v
		}
		if o.Kind == "ConfigMap" && len(dy.StringData) > 0 {
			return "", errf("ConfigMaps do not have stringData; use data")
		}
		for k, v := range dy.StringData {
			data[k] = v
		}
		if o.Kind == "ConfigMap" {
			if exists {
				cm := c.ConfigMap(ns, o.Name)
				if reflect.DeepEqual(cm.Data, data) && reflect.DeepEqual(cm.Metadata.Labels, dy.Metadata.Labels) {
					return ref + " unchanged", nil
				}
				cm.Data, cm.Metadata.Labels = data, dy.Metadata.Labels
				return ref + " configured", nil
			}
			cm := &ConfigMap{Metadata: c.newMeta(ns, o.Name), Data: data}
			cm.Metadata.Labels = dy.Metadata.Labels
			c.ConfigMaps[key(ns, o.Name)] = cm
			return ref + " created", nil
		}
		typ := orDefault(dy.Type, "Opaque")
		if exists {
			s := c.Secret(ns, o.Name)
			if reflect.DeepEqual(s.Data, data) && s.Type == typ {
				return ref + " unchanged", nil
			}
			if s.Type != typ {
				return "", errf("The Secret %q is invalid: type: Invalid value: %q: field is immutable", o.Name, typ)
			}
			s.Data = data
			return ref + " configured", nil
		}
		s := &Secret{Metadata: c.newMeta(ns, o.Name), Type: typ, Data: data}
		s.Metadata.Labels = dy.Metadata.Labels
		c.Secrets[key(ns, o.Name)] = s
		return ref + " created", nil
	}
	return "", errf("unsupported kind %s", o.Kind)
}

func portsEqual(a, b []ServicePort) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		x.NodePort, y.NodePort = 0, 0
		if x != y {
			return false
		}
	}
	return true
}

func jsonNorm(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func formatValidation(file string, errs []ValidationError) string {
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Line < errs[j].Line })
	lines := []string{fmt.Sprintf("error: error validating %q:", file)}
	for _, e := range errs {
		lines = append(lines, "  "+e.String())
	}
	lines = append(lines, "No objects were changed. Fix the errors above and apply again.")
	return strings.Join(lines, "\n")
}

func (c *Cluster) readFiles(a *Args) (map[string]string, []string, error) {
	names := a.Flags["filename"]
	files := map[string]string{}
	order := []string{}
	for _, f := range names {
		if strings.HasPrefix(f, "http://") || strings.HasPrefix(f, "https://") {
			return nil, nil, errf("error: remote manifests are not supported in the simulator; paste the YAML into the editor tab instead")
		}
		f = strings.TrimPrefix(f, "./")
		content, ok := c.Files[f]
		if !ok {
			hint := ""
			if len(c.Files) > 0 {
				hint = "\nFiles in this lab: " + strings.Join(sortedKeys(c.Files), ", ")
			} else {
				hint = "\nCreate the file first in the YAML editor tab (then save it)."
			}
			return nil, nil, errf("error: the path %q does not exist%s", f, hint)
		}
		files[f] = content
		order = append(order, f)
	}
	return files, order, nil
}

func (c *Cluster) applyFiles(a *Args, mode string) (string, error) {
	files, order, err := c.readFiles(a)
	if err != nil {
		return "", err
	}
	explicit := a.Has("namespace")
	flagNS, _ := c.nsFromArgs(a)
	dry, err := dryRun(a)
	if err != nil {
		return "", err
	}
	// Validate every file before changing anything.
	type item struct {
		o  ParsedObject
		ns string
	}
	items := []item{}
	for _, f := range order {
		objs, verrs := ParseManifests(files[f])
		if len(verrs) > 0 {
			return "", errf("%s", formatValidation(f, verrs))
		}
		for _, o := range objs {
			ns, err := c.objectNamespace(o, flagNS, explicit)
			if err != nil {
				// A namespace created earlier in the same file is fine.
				created := false
				for _, it := range items {
					if it.o.Kind == "Namespace" && (it.o.Name == o.Namespace || it.o.Name == flagNS) {
						created = true
						ns = orDefault(o.Namespace, flagNS)
					}
				}
				if !created {
					return "", err
				}
			}
			items = append(items, item{o, ns})
		}
	}
	if dry {
		lines := []string{}
		for _, it := range items {
			lines = append(lines, resourceRef(resourceForKind[it.o.Kind], it.o.Name)+" validated (dry run)")
		}
		return strings.Join(lines, "\n"), nil
	}
	lines := []string{}
	for _, it := range items {
		msg, err := c.applyObject(it.o, it.ns, mode)
		if err != nil {
			return strings.Join(lines, "\n"), err
		}
		lines = append(lines, msg)
		c.Reconcile()
	}
	return strings.Join(lines, "\n"), nil
}

func (c *Cluster) cmdApply(a *Args) (string, error) {
	if !a.Has("filename") {
		return "", errf("error: must specify -f FILE\nExample: kubectl apply -f pod.yaml (create files in the YAML editor tab)")
	}
	return c.applyFiles(a, "apply")
}

func (c *Cluster) deleteFiles(a *Args) (string, error) {
	files, order, err := c.readFiles(a)
	if err != nil {
		return "", err
	}
	flagNS, _ := c.nsFromArgs(a)
	lines := []string{}
	for _, f := range order {
		objs, verrs := ParseManifests(files[f])
		if len(verrs) > 0 {
			return "", errf("%s", formatValidation(f, verrs))
		}
		for i := len(objs) - 1; i >= 0; i-- {
			o := objs[i]
			res := resourceForKind[o.Kind]
			ns := orDefault(o.Namespace, flagNS)
			msg, err := c.deleteOne(res, ns, o.Name)
			if err != nil {
				lines = append(lines, err.Error())
				continue
			}
			lines = append(lines, msg)
		}
	}
	return strings.Join(lines, "\n"), nil
}

// ValidateManifest is used by the YAML editor for live linting.
func ValidateManifest(content string) []ValidationError {
	objs, errs := ParseManifests(content)
	if len(errs) > 0 {
		return errs
	}
	out := []ValidationError{}
	for _, o := range objs {
		if err := validateName(o.Kind, o.Name); err != nil {
			out = append(out, ValidationError{Line: o.line, Path: "metadata.name", Message: err.Error()})
		}
	}
	return out
}
