// Package challenge defines typed challenge content, validates it before
// publishing, evaluates structured requirements against virtual cluster
// state, and computes scores.
package challenge

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"kubelab/internal/simulator"
)

// Requirement is one structured acceptance check evaluated against cluster state.
type Requirement struct {
	Type        string            `json:"type" yaml:"type"`
	Description string            `json:"description,omitempty" yaml:"description,omitempty"`
	Name        string            `json:"name,omitempty" yaml:"name,omitempty"`
	Namespace   string            `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Image       string            `json:"image,omitempty" yaml:"image,omitempty"`
	Expected    *int              `json:"expected,omitempty" yaml:"expected,omitempty"`
	Port        int               `json:"port,omitempty" yaml:"port,omitempty"`
	TargetPort  int               `json:"target_port,omitempty" yaml:"target_port,omitempty"`
	ServiceType string            `json:"service_type,omitempty" yaml:"service_type,omitempty"`
	Key         string            `json:"key,omitempty" yaml:"key,omitempty"`
	Value       string            `json:"value,omitempty" yaml:"value,omitempty"`
	Labels      map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
	Deployment  string            `json:"deployment,omitempty" yaml:"deployment,omitempty"`
	ConfigMap   string            `json:"configmap,omitempty" yaml:"configmap,omitempty"`
	Secret      string            `json:"secret,omitempty" yaml:"secret,omitempty"`
	Resource    string            `json:"resource,omitempty" yaml:"resource,omitempty"` // cpu | memory
	Min         int               `json:"min,omitempty" yaml:"min,omitempty"`
	Claim       string            `json:"claim,omitempty" yaml:"claim,omitempty"`               // PersistentVolumeClaim name
	MountPath   string            `json:"mount_path,omitempty" yaml:"mount_path,omitempty"`     // where a claim is mounted
	Path        string            `json:"path,omitempty" yaml:"path,omitempty"`                 // file path inside a volume, or an HTTP path
	Host        string            `json:"host,omitempty" yaml:"host,omitempty"`                 // HTTP host name (Ingress rules)
	Service     string            `json:"service,omitempty" yaml:"service,omitempty"`           // Service a request must reach
	URL         string            `json:"url,omitempty" yaml:"url,omitempty"`                   // URL fetched by http_get / connectivity
	From        string            `json:"from,omitempty" yaml:"from,omitempty"`                 // client Pod (name or deployment/NAME); empty = outside the cluster
	User        string            `json:"user,omitempty" yaml:"user,omitempty"`                 // identity for can_i
	Verb        string            `json:"verb,omitempty" yaml:"verb,omitempty"`                 // API verb for can_i
	APIResource string            `json:"api_resource,omitempty" yaml:"api_resource,omitempty"` // API resource for can_i (pods, deployments, pods/log)
}

// Question is a knowledge-check item. Answers never leave the server.
type Question struct {
	ID          string            `json:"id" yaml:"id"`
	Kind        string            `json:"kind" yaml:"kind"` // single | multi | order | match
	Prompt      string            `json:"prompt" yaml:"prompt"`
	Options     []string          `json:"options,omitempty" yaml:"options,omitempty"`
	Answer      []int             `json:"answer,omitempty" yaml:"answer,omitempty"`   // single/multi: option indexes; order: option indexes in correct order
	Slots       []string          `json:"slots,omitempty" yaml:"slots,omitempty"`     // match: labels to fill
	Matches     map[string]string `json:"matches,omitempty" yaml:"matches,omitempty"` // match: slot -> option
	Explanation string            `json:"explanation,omitempty" yaml:"explanation,omitempty"`
}

// Definition is the full, server-side challenge definition.
type Definition struct {
	Kind         string        `json:"kind" yaml:"kind"` // lab | quiz
	Summary      string        `json:"summary" yaml:"summary"`
	Description  string        `json:"description" yaml:"description"` // markdown
	LabTemplate  string        `json:"lab_template,omitempty" yaml:"lab_template,omitempty"`
	Requirements []Requirement `json:"requirements,omitempty" yaml:"requirements,omitempty"`
	Questions    []Question    `json:"questions,omitempty" yaml:"questions,omitempty"`
	Hints        []string      `json:"hints" yaml:"hints"`
	PassingScore int           `json:"passing_score" yaml:"passing_score"`
	MaxCommands  int           `json:"max_commands,omitempty" yaml:"max_commands,omitempty"`
	Diagram      string        `json:"diagram,omitempty" yaml:"diagram,omitempty"` // widget id for architecture challenges
	Solution     string        `json:"solution_notes,omitempty" yaml:"solution_notes,omitempty"`
}

var requirementTypes = map[string][]string{
	"pod_exists":                 {"name"},
	"pod_image":                  {"name", "image"},
	"pod_running":                {"name"},
	"pod_ready":                  {"name"},
	"pod_container_port":         {"name", "port"},
	"pod_label":                  {"name", "labels"},
	"deployment_exists":          {"name"},
	"deployment_image":           {"name", "image"},
	"deployment_replicas":        {"name", "expected"},
	"available_replicas":         {"name", "expected"},
	"deployment_revision_min":    {"name", "min"},
	"deployment_healthy":         {"name"},
	"deployment_env_configmap":   {"name", "configmap"},
	"deployment_env_secret":      {"name", "secret"},
	"deployment_env_value":       {"name", "key", "value"},
	"deployment_resources":       {"name", "resource"},
	"deployment_container_port":  {"name", "port"},
	"service_exists":             {"name"},
	"service_type":               {"name", "service_type"},
	"service_port":               {"name", "port"},
	"service_target_port":        {"name", "target_port"},
	"service_endpoints":          {"name", "expected"},
	"service_selects_deployment": {"name", "deployment"},
	"configmap_exists":           {"name"},
	"configmap_key":              {"name", "key"},
	"secret_exists":              {"name"},
	"secret_key":                 {"name", "key"},
	"namespace_exists":           {"name"},
	"no_unhealthy_pods":          {},
	"pvc_exists":                 {"name"},
	"pvc_bound":                  {"name"},
	"pvc_storage":                {"name", "value"},
	"pvc_access_mode":            {"name", "value"},
	"pvc_storage_class":          {"name", "value"},
	"pod_mounts_pvc":             {"name", "claim"},
	"deployment_mounts_pvc":      {"name", "claim"},
	"volume_file":                {"claim", "path"},
	"pv_exists":                  {"name"},
	"pv_reclaim_policy":          {"name", "value"},
	"pv_phase":                   {"name", "value"},
	"storageclass_exists":        {"name"},
	"statefulset_exists":         {"name"},
	"statefulset_ready":          {"name", "expected"},
	"statefulset_storage":        {"name"},
	"service_headless":           {"name"},
	"quota_exists":               {"name"},
	"quota_hard":                 {"name", "key", "value"},
	"limitrange_exists":          {"name"},
	"limitrange_default":         {"name", "resource", "key", "value"},
	"pod_qos":                    {"name", "value"},
	"deployment_probe":           {"name", "key"},
	"hpa_exists":                 {"name"},
	"hpa_config":                 {"name", "deployment"},
	"hpa_scaled":                 {"name", "min"},
	"ingress_exists":             {"name"},
	"ingress_routes":             {"host", "path", "service"},
	"ingress_tls":                {"name", "host", "secret"},
	"http_get":                   {"url"},
	"connectivity":               {"url", "value"},
	"secret_type":                {"name", "value"},
	"serviceaccount_exists":      {"name"},
	"role_exists":                {"name"},
	"rolebinding_exists":         {"name"},
	"can_i":                      {"user", "verb", "api_resource", "value"},
	"deployment_service_account": {"name", "value"},
	"deployment_restricted":      {"name"},
	"namespace_label":            {"name", "key", "value"},
	"networkpolicy_exists":       {"name"},
	"helm_release":               {"name"},
	"helm_release_value":         {"name", "key", "value"},
	"helm_release_revision_min":  {"name", "min"},
	"node_schedulable":           {"name"},
	"pod_restarts_min":           {"name", "min"},
	"helm_repo":                  {"name"},
	"helm_release_absent":        {"name"},
}

// RequirementTypes lists supported validator types (for the admin UI).
func RequirementTypes() []string {
	out := make([]string, 0, len(requirementTypes))
	for k := range requirementTypes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Validate checks a definition before it can be saved or published.
func (d *Definition) Validate() error {
	var errs []string
	switch d.Kind {
	case "lab":
		if d.LabTemplate == "" {
			d.LabTemplate = "empty"
		}
		if !simulator.TemplateExists(d.LabTemplate) {
			errs = append(errs, fmt.Sprintf("unknown lab_template %q", d.LabTemplate))
		}
		if len(d.Requirements) == 0 {
			errs = append(errs, "a lab challenge needs at least one requirement")
		}
		for i, r := range d.Requirements {
			fields, ok := requirementTypes[r.Type]
			if !ok {
				errs = append(errs, fmt.Sprintf("requirements[%d]: unknown type %q (supported: %s)", i, r.Type, strings.Join(RequirementTypes(), ", ")))
				continue
			}
			for _, f := range fields {
				missing := false
				switch f {
				case "name":
					missing = r.Name == ""
				case "image":
					missing = r.Image == ""
				case "expected":
					missing = r.Expected == nil
				case "port":
					missing = r.Port == 0
				case "target_port":
					missing = r.TargetPort == 0
				case "service_type":
					missing = r.ServiceType == ""
				case "key":
					missing = r.Key == ""
				case "value":
					missing = r.Value == ""
				case "labels":
					missing = len(r.Labels) == 0
				case "deployment":
					missing = r.Deployment == ""
				case "configmap":
					missing = r.ConfigMap == ""
				case "secret":
					missing = r.Secret == ""
				case "resource":
					missing = r.Resource != "cpu" && r.Resource != "memory"
				case "min":
					missing = r.Min == 0
				case "claim":
					missing = r.Claim == ""
				case "path":
					missing = r.Path == ""
				case "host":
					missing = r.Host == ""
				case "service":
					missing = r.Service == ""
				case "url":
					missing = r.URL == ""
				case "user":
					missing = r.User == ""
				case "verb":
					missing = r.Verb == ""
				case "api_resource":
					missing = r.APIResource == ""
				}
				if r.Type == "can_i" && f == "value" && r.Value != "yes" && r.Value != "no" {
					missing = true
				}
				if r.Type == "connectivity" && f == "value" && r.Value != "allowed" && r.Value != "blocked" {
					missing = true
				}
				if r.Type == "deployment_probe" && f == "key" && r.Key != "liveness" && r.Key != "readiness" && r.Key != "startup" {
					missing = true
				}
				if missing {
					errs = append(errs, fmt.Sprintf("requirements[%d] (%s): field %q is required", i, r.Type, f))
				}
			}
		}
	case "quiz":
		if len(d.Questions) == 0 {
			errs = append(errs, "a quiz challenge needs at least one question")
		}
	default:
		errs = append(errs, `kind must be "lab" or "quiz"`)
	}
	if err := ValidateQuestions(d.Questions); err != nil {
		errs = append(errs, err.Error())
	}
	if len(d.Hints) == 0 {
		errs = append(errs, "add at least one hint (three progressive hints are recommended)")
	}
	if d.PassingScore == 0 {
		d.PassingScore = 70
	}
	if d.PassingScore < 1 || d.PassingScore > 100 {
		errs = append(errs, "passing_score must be between 1 and 100")
	}
	if strings.TrimSpace(d.Description) == "" {
		errs = append(errs, "description is required")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// ValidateQuestions checks quiz items (also used by lesson knowledge checks).
func ValidateQuestions(qs []Question) error {
	var errs []string
	ids := map[string]bool{}
	for i, q := range qs {
		if q.ID == "" || ids[q.ID] {
			errs = append(errs, fmt.Sprintf("questions[%d]: id must be unique and non-empty", i))
		}
		ids[q.ID] = true
		if strings.TrimSpace(q.Prompt) == "" {
			errs = append(errs, fmt.Sprintf("questions[%d]: prompt is required", i))
		}
		switch q.Kind {
		case "single", "multi", "order":
			if len(q.Options) < 2 {
				errs = append(errs, fmt.Sprintf("questions[%d]: at least two options are required", i))
			}
			if len(q.Answer) == 0 || q.Kind == "single" && len(q.Answer) != 1 {
				errs = append(errs, fmt.Sprintf("questions[%d]: answer is missing or has the wrong number of entries", i))
			}
			if q.Kind == "order" && len(q.Answer) != len(q.Options) {
				errs = append(errs, fmt.Sprintf("questions[%d]: order answers must list every option", i))
			}
			for _, a := range q.Answer {
				if a < 0 || a >= len(q.Options) {
					errs = append(errs, fmt.Sprintf("questions[%d]: answer index %d out of range", i, a))
				}
			}
		case "match":
			if len(q.Slots) == 0 || len(q.Options) == 0 {
				errs = append(errs, fmt.Sprintf("questions[%d]: match questions need slots and options", i))
			}
			for _, s := range q.Slots {
				v, ok := q.Matches[s]
				if !ok || !contains(q.Options, v) {
					errs = append(errs, fmt.Sprintf("questions[%d]: slot %q needs a valid match", i, s))
				}
			}
		default:
			errs = append(errs, fmt.Sprintf("questions[%d]: kind must be single, multi, order or match", i))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// PublicQuestion is what learners receive (no answers).
type PublicQuestion struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Prompt  string   `json:"prompt"`
	Options []string `json:"options,omitempty"`
	Slots   []string `json:"slots,omitempty"`
}

func PublicQuestions(qs []Question) []PublicQuestion {
	out := []PublicQuestion{}
	for _, q := range qs {
		pq := PublicQuestion{ID: q.ID, Kind: q.Kind, Prompt: q.Prompt, Options: q.Options, Slots: q.Slots}
		if q.Kind == "order" {
			// Present options in a stable, shuffled-looking order that is never the answer order.
			pq.Options = append([]string{}, q.Options...)
			sort.Strings(pq.Options)
			if isCorrectOrder(q, pq.Options) && len(pq.Options) > 1 {
				pq.Options[0], pq.Options[len(pq.Options)-1] = pq.Options[len(pq.Options)-1], pq.Options[0]
			}
		}
		out = append(out, pq)
	}
	return out
}

func isCorrectOrder(q Question, order []string) bool {
	if len(order) != len(q.Answer) {
		return false
	}
	for i, idx := range q.Answer {
		if order[i] != q.Options[idx] {
			return false
		}
	}
	return true
}

// Answer is a learner's response. Single/multi use indexes into Options,
// order uses option text in sequence, match maps slot -> option text.
type Answer struct {
	Selected []int             `json:"selected,omitempty"`
	Order    []string          `json:"order,omitempty"`
	Matches  map[string]string `json:"matches,omitempty"`
}

// CheckResult reports one requirement or question outcome.
type CheckResult struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Passed      bool   `json:"passed"`
	Feedback    string `json:"feedback"`
}

// GradeQuestions grades answers; it returns per-question results and the fraction correct.
func GradeQuestions(qs []Question, answers map[string]Answer) ([]CheckResult, float64) {
	results := []CheckResult{}
	if len(qs) == 0 {
		return results, 1
	}
	total := 0.0
	for _, q := range qs {
		a := answers[q.ID]
		score := 0.0
		switch q.Kind {
		case "single", "multi":
			want := map[int]bool{}
			for _, x := range q.Answer {
				want[x] = true
			}
			got := map[int]bool{}
			for _, x := range a.Selected {
				got[x] = true
			}
			if len(got) == len(want) {
				score = 1
				for k := range want {
					if !got[k] {
						score = 0
					}
				}
			}
		case "order":
			if isCorrectOrder(q, a.Order) {
				score = 1
			}
		case "match":
			ok := 0
			for _, s := range q.Slots {
				if a.Matches[s] == q.Matches[s] {
					ok++
				}
			}
			score = float64(ok) / float64(len(q.Slots))
		}
		total += score
		fb := "Correct."
		if score < 1 {
			fb = "Not quite."
			if q.Kind == "match" && score > 0 {
				fb = fmt.Sprintf("%d of %d labels are correct.", int(math.Round(score*float64(len(q.Slots)))), len(q.Slots))
			}
		}
		if q.Explanation != "" && score == 1 {
			fb += " " + q.Explanation
		}
		results = append(results, CheckResult{ID: q.ID, Description: q.Prompt, Passed: score == 1, Feedback: fb})
	}
	return results, total / float64(len(qs))
}

// Score breakdown, as described in the course plan.
type Score struct {
	Total       int  `json:"total"`
	State       int  `json:"state"`
	Efficiency  int  `json:"efficiency"`
	NoHints     int  `json:"no_hints"`
	FirstTry    int  `json:"first_try"`
	Passed      bool `json:"passed"`
	PassedCount int  `json:"passed_count"`
	TotalCount  int  `json:"total_count"`
}

// ComputeScore: correct final state 70, efficiency 10, hints 10, first attempt 10.
// A challenge is passed when every requirement passes (lab) or the quiz score
// meets passing_score — hints never block passing.
func ComputeScore(def *Definition, results []CheckResult, fraction float64, commands, hintsUsed, priorAttempts int) Score {
	s := Score{TotalCount: len(results)}
	for _, r := range results {
		if r.Passed {
			s.PassedCount++
		}
	}
	if def.Kind == "lab" && len(results) > 0 {
		fraction = float64(s.PassedCount) / float64(len(results))
	}
	s.State = int(math.Round(70 * fraction))
	if def.Kind == "quiz" || def.MaxCommands == 0 || commands <= def.MaxCommands {
		s.Efficiency = 10
	} else if commands <= def.MaxCommands*2 {
		s.Efficiency = 5
	}
	hintCount := len(def.Hints)
	if hintCount == 0 {
		hintCount = 1
	}
	s.NoHints = int(math.Round(10 * (1 - math.Min(1, float64(hintsUsed)/float64(hintCount)))))
	if priorAttempts == 0 {
		s.FirstTry = 10
	}
	s.Total = s.State + s.Efficiency + s.NoHints + s.FirstTry
	if def.Kind == "lab" {
		s.Passed = s.PassedCount == len(results) && len(results) > 0
	} else {
		s.Passed = fraction*100 >= float64(def.PassingScore)
	}
	if !s.Passed {
		// The bonus points only count toward a passing result.
		s.Total = s.State
	}
	return s
}
