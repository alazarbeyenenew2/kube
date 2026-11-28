package challenge

import (
	"testing"

	sim "kubelab/internal/simulator"
)

func intp(i int) *int { return &i }

func podChallenge() *Definition {
	return &Definition{Kind: "lab", Description: "Create a Pod", LabTemplate: "empty", PassingScore: 70,
		Hints: []string{"a", "b", "c"}, MaxCommands: 6,
		Requirements: []Requirement{
			{Type: "pod_exists", Name: "web"},
			{Type: "pod_image", Name: "web", Image: "nginx"},
			{Type: "pod_container_port", Name: "web", Port: 80},
			{Type: "pod_running", Name: "web"},
		}}
}

func TestDefinitionValidation(t *testing.T) {
	d := podChallenge()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := &Definition{Kind: "lab", Description: "x", Hints: []string{"h"}, Requirements: []Requirement{{Type: "pod_image", Name: "web"}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("missing image should be rejected")
	}
	bad2 := &Definition{Kind: "lab", Description: "x", Hints: []string{"h"}, Requirements: []Requirement{{Type: "made_up"}}}
	if err := bad2.Validate(); err == nil {
		t.Fatal("unknown type should be rejected")
	}
}

func TestPodChallengeValidatesState(t *testing.T) {
	def := podChallenge()
	c := sim.NewCluster()
	res := Evaluate(def, c)
	s := ComputeScore(def, res, 0, 0, 0, 0)
	if s.Passed {
		t.Fatal("empty cluster must not pass")
	}
	c.Execute("kubectl run web --image=ngnix --port=80")
	c.Settle()
	res = Evaluate(def, c)
	if res[1].Passed || res[3].Passed {
		t.Fatalf("wrong image must fail: %+v", res)
	}
	c.Execute("kubectl delete pod web")
	c.Execute("kubectl run web --image=nginx --port=80")
	c.Settle()
	res = Evaluate(def, c)
	s = ComputeScore(def, res, 0, 3, 0, 1)
	if !s.Passed {
		t.Fatalf("should pass: %+v", res)
	}
	if s.Total != 90 {
		t.Errorf("score = %d, want 90 (no first-try bonus)", s.Total)
	}
	s = ComputeScore(def, res, 0, 3, 3, 0)
	if !s.Passed || s.NoHints != 0 {
		t.Errorf("hints should reduce score but not block passing: %+v", s)
	}
}

func TestOutputIsNotUsedForValidation(t *testing.T) {
	// Echoing the right words into the terminal must not pass a challenge.
	def := podChallenge()
	c := sim.NewCluster()
	c.Execute("kubectl explain pod")
	c.Execute("web nginx Running")
	if ComputeScore(def, Evaluate(def, c), 0, 2, 0, 0).Passed {
		t.Fatal("must not pass without state")
	}
}

func TestServiceChallenge(t *testing.T) {
	def := &Definition{Kind: "lab", Description: "svc", Hints: []string{"h"}, LabTemplate: "selector-mismatch",
		Requirements: []Requirement{{Type: "service_endpoints", Name: "web-service", Expected: intp(2)}, {Type: "service_selects_deployment", Name: "web-service", Deployment: "web"}}}
	c, _ := sim.NewFromTemplate("selector-mismatch")
	if ComputeScore(def, Evaluate(def, c), 0, 0, 0, 0).Passed {
		t.Fatal("broken selector must fail")
	}
	c.Files["web-service.yaml"] = "apiVersion: v1\nkind: Service\nmetadata:\n  name: web-service\nspec:\n  selector:\n    app: web\n  ports:\n    - port: 80\n      targetPort: 80\n"
	if r := c.Execute("kubectl apply -f web-service.yaml"); r.Error {
		t.Fatal(r.Output)
	}
	c.Settle()
	if res := Evaluate(def, c); !ComputeScore(def, res, 0, 1, 0, 0).Passed {
		t.Fatalf("fixed selector should pass: %+v", res)
	}
}

func TestQuizGrading(t *testing.T) {
	qs := []Question{
		{ID: "a", Kind: "single", Prompt: "p", Options: []string{"x", "y"}, Answer: []int{1}},
		{ID: "b", Kind: "multi", Prompt: "p", Options: []string{"x", "y", "z"}, Answer: []int{0, 2}},
		{ID: "c", Kind: "order", Prompt: "p", Options: []string{"one", "two", "three"}, Answer: []int{0, 1, 2}},
		{ID: "d", Kind: "match", Prompt: "p", Slots: []string{"1", "2"}, Options: []string{"etcd", "scheduler"}, Matches: map[string]string{"1": "etcd", "2": "scheduler"}},
	}
	if err := ValidateQuestions(qs); err != nil {
		t.Fatal(err)
	}
	pub := PublicQuestions(qs)
	if pub[2].Options[0] == "one" && pub[2].Options[1] == "two" && pub[2].Options[2] == "three" {
		t.Error("order options must not be presented in answer order")
	}
	res, frac := GradeQuestions(qs, map[string]Answer{
		"a": {Selected: []int{1}}, "b": {Selected: []int{2, 0}},
		"c": {Order: []string{"one", "two", "three"}}, "d": {Matches: map[string]string{"1": "etcd", "2": "etcd"}},
	})
	if frac != 0.875 || !res[0].Passed || !res[1].Passed || !res[2].Passed || res[3].Passed {
		t.Fatalf("frac=%v res=%+v", frac, res)
	}
}
