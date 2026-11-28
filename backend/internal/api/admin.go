package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"kubelab/internal/auth"
	"kubelab/internal/challenge"
	"kubelab/internal/content"
	"kubelab/internal/platform"
	sim "kubelab/internal/simulator"
	"kubelab/internal/store"
)

func invalid(err error) error {
	return platform.Errorf(422, "invalid_content", "%s", err.Error())
}

func (s *Server) audit(r *http.Request, u *auth.User, action, target string, detail map[string]any) error {
	return s.st.Audit(r.Context(), u.ID, action, target, detail)
}

func (s *Server) adminContent(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	t, err := s.st.LoadTree(r.Context())
	if err != nil {
		return err
	}
	type mod struct {
		store.Module
		Lessons    []store.Lesson    `json:"lessons"`
		Challenges []store.Challenge `json:"challenges"`
	}
	type course struct {
		store.Course
		Modules []*mod `json:"modules"`
	}
	courses := []*course{}
	byCourse := map[string]*course{}
	for _, c := range t.Courses {
		cc := &course{Course: c, Modules: []*mod{}}
		courses = append(courses, cc)
		byCourse[c.ID] = cc
	}
	byMod := map[string]*mod{}
	for _, m := range t.Modules {
		mm := &mod{Module: m, Lessons: []store.Lesson{}, Challenges: []store.Challenge{}}
		byMod[m.ID] = mm
		if c := byCourse[m.CourseID]; c != nil {
			c.Modules = append(c.Modules, mm)
		}
	}
	for _, l := range t.Lessons {
		if m := byMod[l.ModuleID]; m != nil {
			m.Lessons = append(m.Lessons, l)
		}
	}
	for _, c := range t.Challenges {
		if m := byMod[c.ModuleID]; m != nil {
			m.Challenges = append(m.Challenges, c)
		}
	}
	platform.WriteJSON(w, 200, map[string]any{"courses": courses})
	return nil
}

func (s *Server) adminMeta(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	templates := []map[string]string{}
	for _, t := range sim.Templates() {
		templates = append(templates, map[string]string{"id": t.ID, "description": t.Description})
	}
	platform.WriteJSON(w, 200, map[string]any{
		"requirement_types": challenge.RequirementTypes(),
		"lab_templates":     templates,
		"section_types":     content.SectionTypes(),
		"widgets":           content.Widgets,
		"known_images":      sim.KnownImages(),
		"question_kinds":    []string{"single", "multi", "order", "match"},
	})
	return nil
}

// adminValidate checks a lesson body or challenge definition without saving.
func (s *Server) adminValidate(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Kind string          `json:"kind"`
		Body json.RawMessage `json:"body"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	var verr error
	switch body.Kind {
	case "lesson":
		var lb content.LessonBody
		if verr = strictUnmarshal(body.Body, &lb); verr == nil {
			verr = lb.Validate()
		}
	case "challenge":
		var d challenge.Definition
		if verr = strictUnmarshal(body.Body, &d); verr == nil {
			verr = d.Validate()
		}
	default:
		return platform.Errorf(400, "bad_kind", `kind must be "lesson" or "challenge".`)
	}
	res := map[string]any{"ok": verr == nil}
	if verr != nil {
		res["errors"] = strings.Split(verr.Error(), "; ")
	}
	platform.WriteJSON(w, 200, res)
	return nil
}

func strictUnmarshal(b []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func requireID(id string) error {
	if !content.ValidID(id) {
		return platform.Errorf(422, "invalid_id", "ID must be a lowercase slug (letters, digits and '-', max 64 characters), e.g. \"pods-basics\".")
	}
	return nil
}

func requireTitle(t string) error {
	if strings.TrimSpace(t) == "" || len(t) > 200 {
		return platform.Errorf(422, "invalid_title", "Title is required (max 200 characters).")
	}
	return nil
}

func (s *Server) adminCreateCourse(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var c store.Course
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	if err := requireID(c.ID); err != nil {
		return err
	}
	if err := requireTitle(c.Title); err != nil {
		return err
	}
	c.Published = false
	if err := s.st.CreateCourse(r.Context(), c); err != nil {
		return storeErr(err, "Course")
	}
	if err := s.audit(r, u, "course.create", c.ID, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 201, map[string]any{"course": c})
	return nil
}

func (s *Server) adminUpdateCourse(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var c store.Course
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	c.ID = r.PathValue("id")
	if err := requireTitle(c.Title); err != nil {
		return err
	}
	if err := s.st.UpdateCourse(r.Context(), c); err != nil {
		return storeErr(err, "Course")
	}
	if err := s.audit(r, u, "course.update", c.ID, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"course": c})
	return nil
}

func (s *Server) adminCreateModule(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var m store.Module
	if err := platform.DecodeJSON(r, &m, maxBody); err != nil {
		return err
	}
	if err := requireID(m.ID); err != nil {
		return err
	}
	if err := requireTitle(m.Title); err != nil {
		return err
	}
	if m.Planned == nil {
		m.Planned = []string{}
	}
	if err := s.st.CreateModule(r.Context(), m); err != nil {
		return storeErr(err, "Module")
	}
	if err := s.audit(r, u, "module.create", m.ID, map[string]any{"course": m.CourseID}); err != nil {
		return err
	}
	platform.WriteJSON(w, 201, map[string]any{"module": m})
	return nil
}

func (s *Server) adminUpdateModule(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var m store.Module
	if err := platform.DecodeJSON(r, &m, maxBody); err != nil {
		return err
	}
	m.ID = r.PathValue("id")
	if err := requireTitle(m.Title); err != nil {
		return err
	}
	if m.Planned == nil {
		m.Planned = []string{}
	}
	if err := s.st.UpdateModule(r.Context(), m); err != nil {
		return storeErr(err, "Module")
	}
	if err := s.audit(r, u, "module.update", m.ID, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"module": m})
	return nil
}

func validateLesson(l *store.Lesson) error {
	if err := requireTitle(l.Title); err != nil {
		return err
	}
	if l.EstMinutes <= 0 {
		l.EstMinutes = 10
	}
	if err := l.Body.Validate(); err != nil {
		return invalid(err)
	}
	return nil
}

func (s *Server) adminCreateLesson(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var l store.Lesson
	if err := platform.DecodeJSON(r, &l, maxBody); err != nil {
		return err
	}
	if err := requireID(l.ID); err != nil {
		return err
	}
	if err := validateLesson(&l); err != nil {
		return err
	}
	if err := s.st.CreateLesson(r.Context(), l); err != nil {
		return storeErr(err, "Lesson")
	}
	if err := s.audit(r, u, "lesson.create", l.ID, map[string]any{"module": l.ModuleID}); err != nil {
		return err
	}
	platform.WriteJSON(w, 201, map[string]any{"lesson": l})
	return nil
}

func (s *Server) adminUpdateLesson(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var l store.Lesson
	if err := platform.DecodeJSON(r, &l, maxBody); err != nil {
		return err
	}
	l.ID = r.PathValue("id")
	if err := validateLesson(&l); err != nil {
		return err
	}
	if err := s.st.UpdateLesson(r.Context(), l); err != nil {
		return storeErr(err, "Lesson")
	}
	if err := s.audit(r, u, "lesson.update", l.ID, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lesson": l})
	return nil
}

func validateChallenge(c *store.Challenge) error {
	if err := requireTitle(c.Title); err != nil {
		return err
	}
	if err := c.Def.Validate(); err != nil {
		return invalid(err)
	}
	return nil
}

func (s *Server) adminCreateChallenge(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var c store.Challenge
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	if err := requireID(c.ID); err != nil {
		return err
	}
	if err := validateChallenge(&c); err != nil {
		return err
	}
	if err := s.st.CreateChallenge(r.Context(), c); err != nil {
		return storeErr(err, "Challenge")
	}
	if err := s.audit(r, u, "challenge.create", c.ID, map[string]any{"module": c.ModuleID}); err != nil {
		return err
	}
	platform.WriteJSON(w, 201, map[string]any{"challenge": c})
	return nil
}

func (s *Server) adminUpdateChallenge(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var c store.Challenge
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	c.ID = r.PathValue("id")
	if err := validateChallenge(&c); err != nil {
		return err
	}
	if err := s.st.UpdateChallenge(r.Context(), c); err != nil {
		return storeErr(err, "Challenge")
	}
	if err := s.audit(r, u, "challenge.update", c.ID, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"challenge": c})
	return nil
}

var contentKinds = map[string]string{"course": "Course", "module": "Module", "lesson": "Lesson", "challenge": "Challenge"}

func (s *Server) adminPublish(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	label, ok := contentKinds[kind]
	if !ok {
		return platform.ErrNotFound
	}
	var body struct {
		Published bool `json:"published"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	if body.Published {
		// Re-validate stored content before it becomes visible to learners.
		t, err := s.st.LoadTree(r.Context())
		if err != nil {
			return err
		}
		for _, l := range t.Lessons {
			if kind == "lesson" && l.ID == id {
				if err := l.Body.Validate(); err != nil {
					return invalid(err)
				}
			}
		}
		for _, c := range t.Challenges {
			if kind == "challenge" && c.ID == id {
				if err := c.Def.Validate(); err != nil {
					return invalid(err)
				}
			}
		}
	}
	if err := s.st.SetPublished(r.Context(), kind, id, body.Published); err != nil {
		return storeErr(err, label)
	}
	action := kind + ".unpublish"
	if body.Published {
		action = kind + ".publish"
	}
	if err := s.audit(r, u, action, id, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"ok": true, "published": body.Published})
	return nil
}

func (s *Server) adminDelete(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	label, ok := contentKinds[kind]
	if !ok {
		return platform.ErrNotFound
	}
	if err := s.st.DeleteContent(r.Context(), kind, id); err != nil {
		return storeErr(err, label)
	}
	if err := s.audit(r, u, kind+".delete", id, nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"ok": true})
	return nil
}

func (s *Server) adminReorder(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Kind string   `json:"kind"`
		IDs  []string `json:"ids"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	if body.Kind != "module" && body.Kind != "lesson" && body.Kind != "challenge" {
		return platform.Errorf(400, "bad_kind", "kind must be module, lesson or challenge.")
	}
	if err := s.st.Reorder(r.Context(), body.Kind, body.IDs); err != nil {
		return platform.Errorf(422, "bad_order", "%s", err.Error())
	}
	if err := s.audit(r, u, body.Kind+".reorder", strings.Join(body.IDs, ","), nil); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"ok": true})
	return nil
}

func (s *Server) adminAnalytics(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	a, err := s.st.Analytics(r.Context())
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, a)
	return nil
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ev, err := s.st.RecentAudit(r.Context(), 100)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"events": ev})
	return nil
}
