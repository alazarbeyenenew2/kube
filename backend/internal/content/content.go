// Package content defines the structured lesson format and validates it.
// Lesson content is data, never code: the frontend renders Markdown without
// raw HTML and Mermaid in strict mode.
package content

import (
	"fmt"
	"regexp"
	"strings"

	"kubelab/internal/challenge"
	sim "kubelab/internal/simulator"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)

// ValidID reports whether s is a valid content ID (lowercase slug).
func ValidID(s string) bool { return idPattern.MatchString(s) }

// Section is one block of a lesson.
type Section struct {
	Type         string                  `json:"type" yaml:"type"` // markdown | diagram | code | callout | terminal_exercise | widget
	Title        string                  `json:"title,omitempty" yaml:"title,omitempty"`
	Content      string                  `json:"content,omitempty" yaml:"content,omitempty"`
	Language     string                  `json:"language,omitempty" yaml:"language,omitempty"`         // code
	DiagramType  string                  `json:"diagram_type,omitempty" yaml:"diagram_type,omitempty"` // diagram: mermaid
	Variant      string                  `json:"variant,omitempty" yaml:"variant,omitempty"`           // callout: info | tip | warning | limitation | usecase | mistake
	Widget       string                  `json:"widget,omitempty" yaml:"widget,omitempty"`             // widget id
	ID           string                  `json:"id,omitempty" yaml:"id,omitempty"`                     // terminal_exercise id
	Instructions string                  `json:"instructions,omitempty" yaml:"instructions,omitempty"` // terminal_exercise (markdown)
	Commands     []string                `json:"commands,omitempty" yaml:"commands,omitempty"`         // suggested commands shown to the learner
	Checks       []challenge.Requirement `json:"checks,omitempty" yaml:"checks,omitempty"`             // state the exercise must reach
	Optional     bool                    `json:"optional,omitempty" yaml:"optional,omitempty"`
}

// LessonBody is stored as JSONB in lessons.body.
type LessonBody struct {
	Summary        string               `json:"summary" yaml:"summary"`
	Objectives     []string             `json:"objectives" yaml:"objectives"`
	LabTemplate    string               `json:"lab_template,omitempty" yaml:"lab_template,omitempty"`
	Sections       []Section            `json:"sections" yaml:"sections"`
	KnowledgeCheck []challenge.Question `json:"knowledge_check,omitempty" yaml:"knowledge_check,omitempty"`
}

var (
	sectionTypes    = []string{"markdown", "diagram", "code", "callout", "terminal_exercise", "widget"}
	calloutVariants = []string{"info", "tip", "warning", "limitation", "usecase", "mistake"}
	// Widgets the frontend implements. Keep in sync with frontend/src/components/diagrams.
	Widgets = []string{"cluster-architecture", "apply-flow", "service-traffic", "deployment-rollout", "container-vs-vm", "image-layers", "pod-lifecycle", "config-injection"}
)

// SectionTypes lists supported section types (for the admin UI).
func SectionTypes() []string { return sectionTypes }

func in(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// RequiredExercises lists exercise IDs that must be completed.
func (b *LessonBody) RequiredExercises() []string {
	out := []string{}
	for _, s := range b.Sections {
		if s.Type == "terminal_exercise" && len(s.Checks) > 0 && !s.Optional {
			out = append(out, s.ID)
		}
	}
	return out
}

// HasLab reports whether the lesson needs a lab terminal.
func (b *LessonBody) HasLab() bool {
	for _, s := range b.Sections {
		if s.Type == "terminal_exercise" {
			return true
		}
	}
	return false
}

// Validate checks a lesson body before saving.
func (b *LessonBody) Validate() error {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if strings.TrimSpace(b.Summary) == "" {
		add("summary is required")
	}
	if len(b.Objectives) == 0 {
		add("at least one learning objective is required")
	}
	if len(b.Sections) == 0 {
		add("at least one section is required")
	}
	exIDs := map[string]bool{}
	for i, s := range b.Sections {
		p := fmt.Sprintf("sections[%d] (%s)", i, s.Type)
		if !in(sectionTypes, s.Type) {
			add("%s: unknown section type %q (supported: %s)", p, s.Type, strings.Join(sectionTypes, ", "))
			continue
		}
		switch s.Type {
		case "markdown", "code":
			if strings.TrimSpace(s.Content) == "" {
				add("%s: content is required", p)
			}
			// Helm values and other plain YAML aren't manifests; only objects are checked.
			if s.Type == "code" && s.Language == "yaml" && (strings.Contains(s.Content, "apiVersion:") || strings.Contains(s.Content, "kind:")) {
				if errs2 := sim.ValidateManifest(s.Content); len(errs2) > 0 && !strings.Contains(s.Content, "...") {
					add("%s: example YAML is not valid for the simulator: %s", p, errs2[0].String())
				}
			}
		case "diagram":
			if s.DiagramType != "mermaid" {
				add("%s: diagram_type must be \"mermaid\"", p)
			}
			if err := validateMermaid(s.Content); err != nil {
				add("%s: %v", p, err)
			}
		case "callout":
			if !in(calloutVariants, s.Variant) {
				add("%s: variant must be one of %s", p, strings.Join(calloutVariants, ", "))
			}
			if strings.TrimSpace(s.Content) == "" {
				add("%s: content is required", p)
			}
		case "widget":
			if !in(Widgets, s.Widget) {
				add("%s: unknown widget %q (supported: %s)", p, s.Widget, strings.Join(Widgets, ", "))
			}
		case "terminal_exercise":
			if !ValidID(s.ID) {
				add("%s: id must be a lowercase slug", p)
			} else if exIDs[s.ID] {
				add("%s: duplicate exercise id %q", p, s.ID)
			}
			exIDs[s.ID] = true
			if strings.TrimSpace(s.Instructions) == "" {
				add("%s: instructions are required", p)
			}
			if len(s.Checks) > 0 {
				d := challenge.Definition{Kind: "lab", Summary: "x", Description: "x", LabTemplate: "empty", Hints: []string{"x"}, PassingScore: 100, Requirements: s.Checks}
				if err := d.Validate(); err != nil {
					add("%s: checks: %v", p, err)
				}
			}
		}
	}
	if b.HasLab() {
		if b.LabTemplate == "" {
			b.LabTemplate = "empty"
		}
		if !sim.TemplateExists(b.LabTemplate) {
			add("unknown lab_template %q", b.LabTemplate)
		}
	}
	if len(b.KnowledgeCheck) > 0 {
		if err := challenge.ValidateQuestions(b.KnowledgeCheck); err != nil {
			add("knowledge_check: %v", err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

var mermaidStart = regexp.MustCompile(`^(flowchart|graph|sequenceDiagram|stateDiagram-v2|stateDiagram|classDiagram|erDiagram)\b`)

// validateMermaid does a conservative check: a known diagram type and no
// HTML/script/click directives (the renderer also runs in strict mode).
func validateMermaid(src string) error {
	s := strings.TrimSpace(src)
	if !mermaidStart.MatchString(s) {
		return fmt.Errorf("mermaid diagram must start with flowchart, graph, sequenceDiagram, stateDiagram, classDiagram or erDiagram")
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"<script", "javascript:", "click ", "%%{init", "<iframe", "onerror", "onload", "href"} {
		if strings.Contains(low, bad) {
			return fmt.Errorf("mermaid diagram contains a disallowed directive (%q)", strings.TrimSpace(bad))
		}
	}
	if len(s) > 8000 {
		return fmt.Errorf("mermaid diagram is too large (max 8000 characters)")
	}
	return nil
}

// ModuleMeta holds the descriptive fields of a module.
type ModuleMeta struct {
	Goal       string   `json:"goal" yaml:"goal"`
	Summary    string   `json:"summary" yaml:"summary"`
	ComingSoon bool     `json:"coming_soon" yaml:"coming_soon"`
	Planned    []string `json:"planned" yaml:"planned"`
}
