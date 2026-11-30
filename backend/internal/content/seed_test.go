package content

import (
	"strings"
	"testing"

	"kubelab/internal/challenge"
	sim "kubelab/internal/simulator"
)

// step is either a command or a file to apply from the YAML editor.
type step struct {
	cmd      string
	file     string
	contents string
	settle   bool // let the cluster converge (the learner waiting a moment)
}

func c(cmd string) step { return step{cmd: cmd} }

func settle() step { return step{settle: true} }

// podNamed returns a placeholder-resolving command: "<pod:prefix>" is
// replaced with the first Pod whose name starts with prefix.
func run(t *testing.T, cl *sim.Cluster, steps []step) {
	t.Helper()
	for _, s := range steps {
		if s.settle {
			cl.Settle()
			continue
		}
		if s.file != "" {
			if err := cl.SaveFile(s.file, s.contents); err != nil {
				t.Fatal(err)
			}
			s.cmd = "kubectl apply -f " + s.file
		}
		cmd := s.cmd
		if i := strings.Index(cmd, "<pod:"); i >= 0 {
			j := strings.Index(cmd[i:], ">") + i
			prefix := cmd[i+5 : j]
			name := ""
			for _, p := range cl.PodsIn("default") {
				if strings.HasPrefix(p.Metadata.Name, prefix) {
					name = p.Metadata.Name
					break
				}
			}
			cmd = cmd[:i] + name + cmd[j+1:]
		}
		if r := cl.Execute(cmd); r.Error {
			t.Fatalf("%s: %s", cmd, r.Output)
		}
	}
	cl.Settle()
}

const cachePod = `apiVersion: v1
kind: Pod
metadata:
  name: cache
  labels:
    app: cache
    tier: backend
spec:
  containers:
    - name: redis
      image: redis:7.2
      ports:
        - containerPort: 6379
`

const readerPod = `apiVersion: v1
kind: Pod
metadata:
  name: reader
spec:
  containers:
    - name: app
      image: nginx
      volumeMounts:
        - name: creds
          mountPath: /etc/creds
          readOnly: true
  volumes:
    - name: creds
      secret:
        secretName: db-creds
`

const fixedService = `apiVersion: v1
kind: Service
metadata:
  name: web-service
spec:
  selector:
    app: web
  ports:
    - port: 80
      targetPort: 80
`

// exerciseSolutions: lesson id -> exercise id -> steps (run in lesson order).
var exerciseSolutions = map[string]map[string][]step{
	"creating-pods": {
		"run-hello":   {c("kubectl run hello --image=httpd --port=80")},
		"apply-cache": {{file: "pod.yaml", contents: cachePod}},
	},
	"pod-errors": {
		"typo-pod": {c("kubectl run typo --image=ngnix")},
		"fix-typo": {c("kubectl delete pod typo"), c("kubectl run fixed --image=nginx")},
	},
	"deployments-intro": {
		"create-deployment": {c("kubectl create deployment web --image=nginx --replicas=2")},
	},
	"scaling-and-rollouts": {
		"scale-web":    {c("kubectl scale deployment web --replicas=4")},
		"update-image": {c("kubectl set image deployment/web nginx=nginx:1.27")},
	},
	"deployment-troubleshooting": {
		"bad-tag": {c("kubectl create deployment api --image=nginx:9.99 --replicas=2")},
		"fix-tag": {c("kubectl set image deployment/api nginx=nginx:1.27")},
	},
	"services-intro": {
		"expose-web": {c("kubectl expose deployment web --port=80 --target-port=80")},
	},
	"service-types-and-dns": {
		"nodeport": {c("kubectl expose deployment web --name=web-public --type=NodePort --port=80")},
	},
	"network-troubleshooting": {
		"fix-selector": {{file: "web-service.yaml", contents: fixedService}},
	},
	"configmaps": {
		"create-cm": {c("kubectl create configmap app-settings --from-literal=COLOR=blue --from-literal=LOG_LEVEL=debug")},
		"use-cm":    {c("kubectl create deployment colors --image=nginx"), c("kubectl set env deployment/colors --from=configmap/app-settings")},
	},
	"secrets": {
		"create-secret": {c("kubectl create secret generic db-creds --from-literal=password=s3cr3t-value")},
		"mount-secret":  {{file: "reader.yaml", contents: readerPod}},
	},
	"config-troubleshooting": {
		"fix-missing-cm": {c("kubectl create configmap api-config --from-literal=APP_MODE=production")},
	},
	"ephemeral-storage": {
		"write-ephemeral": {c("kubectl apply -f scratch-pod.yaml")},
	},
	"persistent-volume-claims": {
		"create-claim": {c("kubectl apply -f data-pvc.yaml")},
		"use-claim":    {c("kubectl apply -f writer-pod.yaml")},
		"survive-replacement": {
			c(`kubectl exec writer -- sh -c "echo hello > /data/hello.txt"`),
			c("kubectl delete pod writer"),
			c("kubectl apply -f writer-pod.yaml"),
		},
	},
	"storage-classes": {
		"static-binding": {c("kubectl apply -f manual-pv.yaml"), c("kubectl apply -f manual-claim.yaml")},
		"reclaim":        {c("kubectl delete pvc manual-claim")},
	},
	"statefulsets": {
		"create-sts": {c("kubectl apply -f web.yaml"), c("kubectl rollout status statefulset/web")},
		"stable-identity": {
			c(`kubectl exec web-1 -- sh -c "echo i-am-web-1 > /usr/share/nginx/html/index.html"`),
			c("kubectl delete pod web-1"),
		},
		"stable-dns": {c("kubectl run client --image=busybox -- sleep 3600")},
	},
	"namespaces": {
		"create-namespace": {c("kubectl create namespace staging")},
		"deploy-into-namespace": {
			c("kubectl create deployment web --image=nginx -n staging"),
			c("kubectl expose deployment web --port=80 -n staging"),
		},
		"cross-namespace": {c("kubectl run client -n team-a --image=busybox -- sleep 3600")},
	},
	"requests-and-limits": {
		"set-resources":  {c("kubectl set resources deployment/shop --requests=cpu=100m,memory=64Mi --limits=cpu=250m,memory=128Mi")},
		"guaranteed-pod": {c("kubectl run steady --image=nginx --limits=cpu=200m,memory=128Mi")},
		"too-big": {
			c("kubectl create deployment big --image=nginx"),
			c("kubectl set resources deployment/big --requests=cpu=3"),
			settle(),
			c("kubectl set resources deployment/big --requests=cpu=500m"),
		},
	},
	"limitranges-and-quotas": {
		"apply-quota":  {c("kubectl apply -f quota.yaml"), c("kubectl create deployment web --image=nginx -n team-a")},
		"apply-limits": {c("kubectl apply -f limits.yaml")},
		"hit-quota":    {c("kubectl scale deployment web -n team-a --replicas=6")},
	},
	"resource-troubleshooting": {
		"fix-oom": {c("kubectl set resources deployment/report-worker --limits=memory=512Mi")},
	},
}

const teamBDefaults = `apiVersion: v1
kind: LimitRange
metadata:
  name: team-b-defaults
  namespace: team-b
spec:
  limits:
    - type: Container
      default:
        cpu: 200m
        memory: 256Mi
      defaultRequest:
        cpu: 100m
        memory: 128Mi
`

const notesManifest = `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: notes-data
spec:
  accessModes: ["ReadWriteOnce"]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: v1
kind: Pod
metadata:
  name: notes
spec:
  containers:
    - name: app
      image: nginx
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: notes-data
`

const fixedCache = `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: cache-data
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cache
spec:
  replicas: 1
  selector:
    matchLabels:
      app: cache
  template:
    metadata:
      labels:
        app: cache
    spec:
      containers:
        - name: redis
          image: redis:7
          ports:
            - containerPort: 6379
          volumeMounts:
            - name: data
              mountPath: /data
      volumes:
        - name: data
          persistentVolumeClaim:
            claimName: cache-data
`

const redisStatefulSet = `apiVersion: v1
kind: Service
metadata:
  name: redis
spec:
  clusterIP: None
  selector:
    app: redis
  ports:
    - port: 6379
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: redis
spec:
  serviceName: redis
  replicas: 3
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
        - name: redis
          image: redis:7
          volumeMounts:
            - name: data
              mountPath: /data
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 2Gi
`

var challengeSolutions = map[string][]step{
	"create-web-pod": {c("kubectl run web --image=nginx --port=80")},
	"fix-and-label":  {c("kubectl delete pod cache"), c("kubectl run cache --image=redis --labels=app=cache,tier=backend")},
	"scale-and-update-web": {
		c("kubectl create deployment web --image=nginx:1.26"),
		c("kubectl scale deployment web --replicas=3"),
		c("kubectl set image deployment/web nginx=nginx:1.27"),
	},
	"fix-shop-rollout": {c("kubectl set image deployment/shop ngnix=nginx:1.27")},
	"web-service": {
		c("kubectl create deployment frontend --image=nginx --replicas=2"),
		c("kubectl expose deployment frontend --name=web-service --port=80"),
	},
	"fix-api-service": {c("kubectl delete service api"), c("kubectl expose deployment api --port=80 --target-port=8080")},
	"configure-shop-api": {
		c("kubectl create configmap app-config --from-literal=APP_MODE=production"),
		c("kubectl create secret generic api-secrets --from-literal=API_KEY=abc123"),
		c("kubectl create deployment shop-api --image=kubelab/hello-api:1.0"),
		c("kubectl set env deployment/shop-api --from=configmap/app-config"),
		c("kubectl set env deployment/shop-api --from=secret/api-secrets"),
	},
	"fix-database": {
		c("kubectl create secret generic db-secret --from-literal=POSTGRES_PASSWORD=change-me"),
		c("kubectl set env deployment/db --from=secret/db-secret"),
	},
	"persist-notes": {
		{file: "notes.yaml", contents: notesManifest},
		settle(),
		c(`kubectl exec notes -- sh -c "echo kubernetes > /data/notes.txt"`),
	},
	"fix-pending-cache": {
		c("kubectl delete pvc cache-data"),
		{file: "cache.yaml", contents: fixedCache},
	},
	"redis-statefulset": {{file: "redis.yaml", contents: redisStatefulSet}},
	"staging-environment": {
		c("kubectl create namespace staging"),
		c("kubectl create deployment shop --image=nginx:1.27 --replicas=2 -n staging"),
		c("kubectl set resources deployment/shop -n staging --requests=cpu=100m,memory=128Mi --limits=cpu=500m,memory=256Mi"),
	},
	"fix-batch-oom": {c("kubectl set resources deployment/report-worker -n batch --limits=memory=512Mi")},
	"team-quota": {
		c("kubectl create quota team-b-quota -n team-b --hard=pods=6,requests.cpu=1,requests.memory=1Gi,limits.cpu=2,limits.memory=2Gi"),
		{file: "team-b-defaults.yaml", contents: teamBDefaults},
		c("kubectl scale deployment api -n team-b --replicas=4"),
	},
}

func allPassed(rs []challenge.CheckResult) (bool, string) {
	for _, r := range rs {
		if !r.Passed {
			return false, r.Description + ": " + r.Feedback
		}
	}
	return true, ""
}

func correctAnswers(qs []challenge.Question) map[string]challenge.Answer {
	out := map[string]challenge.Answer{}
	for _, q := range qs {
		switch q.Kind {
		case "single", "multi":
			out[q.ID] = challenge.Answer{Selected: q.Answer}
		case "order":
			order := []string{}
			for _, i := range q.Answer {
				order = append(order, q.Options[i])
			}
			out[q.ID] = challenge.Answer{Order: order}
		case "match":
			out[q.ID] = challenge.Answer{Matches: q.Matches}
		}
	}
	return out
}

func TestSeedIsValid(t *testing.T) {
	s, err := LoadSeed()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Modules) < 6 {
		t.Fatalf("expected at least 6 modules, got %d", len(s.Modules))
	}
}

// Every guided exercise with checks must be achievable with the commands
// the lesson teaches, and must not already pass before the learner acts.
func TestEveryExerciseIsSolvable(t *testing.T) {
	s, err := LoadSeed()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range s.Modules {
		for _, l := range m.Lessons {
			if !l.Body.HasLab() {
				continue
			}
			t.Run(l.ID, func(t *testing.T) {
				cl, err := sim.NewFromTemplate(l.Body.LabTemplate)
				if err != nil {
					t.Fatal(err)
				}
				for _, sec := range l.Body.Sections {
					if sec.Type != "terminal_exercise" || len(sec.Checks) == 0 {
						continue
					}
					steps, ok := exerciseSolutions[l.ID][sec.ID]
					if !ok {
						t.Fatalf("no reference solution for exercise %s", sec.ID)
					}
					def := &challenge.Definition{Kind: "lab", Requirements: sec.Checks}
					if ok, _ := allPassed(challenge.Evaluate(def, cl)); ok {
						t.Errorf("exercise %s passes before the learner does anything", sec.ID)
					}
					run(t, cl, steps)
					if ok, why := allPassed(challenge.Evaluate(def, cl)); !ok {
						t.Errorf("exercise %s not solved by its reference steps: %s", sec.ID, why)
					}
				}
			})
		}
	}
}

func TestEveryChallengeIsSolvable(t *testing.T) {
	s, err := LoadSeed()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range s.Modules {
		for _, ch := range m.Challenges {
			t.Run(ch.ID, func(t *testing.T) {
				d := ch.Definition
				if len(d.Hints) < 3 {
					t.Errorf("challenge should have at least three progressive hints")
				}
				if d.Kind == "quiz" {
					res, frac := challenge.GradeQuestions(d.Questions, correctAnswers(d.Questions))
					score := challenge.ComputeScore(&d, res, frac, 0, 0, 0)
					if !score.Passed || score.Total != 100 {
						t.Errorf("correct answers should score 100, got %+v", score)
					}
					res, frac = challenge.GradeQuestions(d.Questions, nil)
					if challenge.ComputeScore(&d, res, frac, 0, 0, 0).Passed {
						t.Error("empty answers must not pass")
					}
					return
				}
				cl, err := sim.NewFromTemplate(d.LabTemplate)
				if err != nil {
					t.Fatal(err)
				}
				if ok, _ := allPassed(challenge.Evaluate(&d, cl)); ok {
					t.Fatal("challenge passes in its initial state")
				}
				steps, ok := challengeSolutions[ch.ID]
				if !ok {
					t.Fatal("no reference solution")
				}
				run(t, cl, steps)
				res := challenge.Evaluate(&d, cl)
				if ok, why := allPassed(res); !ok {
					t.Fatalf("reference solution fails: %s", why)
				}
				score := challenge.ComputeScore(&d, res, 0, cl.CommandCount, 0, 0)
				if !score.Passed || score.Total != 100 {
					t.Errorf("reference solution should score 100, got %+v (commands=%d)", score, cl.CommandCount)
				}
			})
		}
	}
}
