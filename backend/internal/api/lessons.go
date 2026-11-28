package api

import (
	"net/http"

	"kubelab/internal/auth"
	"kubelab/internal/challenge"
	"kubelab/internal/content"
	"kubelab/internal/platform"
	"kubelab/internal/progress"
	sim "kubelab/internal/simulator"
	"kubelab/internal/store"
)

// publicSection mirrors content.Section without exercise check internals
// (requirement descriptions are shown; the raw spec is not).
type publicSection struct {
	content.Section
	CheckItems []string `json:"check_items,omitempty"`
}

type navItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"`
}

// neighbours returns the previous and next items in course order.
func (ls *learnerState) neighbours(id string) (prev, next *navItem) {
	var flat []navItem
	for _, m := range ls.modules {
		st := ls.stateByMod[m.ID]
		for i, l := range ls.modLessons[m.ID] {
			flat = append(flat, navItem{"lesson", l.ID, l.Title, st.Lessons[i].State})
		}
		for i, c := range ls.modChals[m.ID] {
			flat = append(flat, navItem{"challenge", c.ID, c.Title, st.Challenges[i].State})
		}
	}
	for i := range flat {
		if flat[i].ID == id {
			if i > 0 {
				prev = &flat[i-1]
			}
			if i+1 < len(flat) {
				next = &flat[i+1]
			}
		}
	}
	return
}

func (s *Server) lessonForUser(r *http.Request, u *auth.User) (*learnerState, *store.Lesson, string, *progress.ModuleState, error) {
	id := r.PathValue("lessonID")
	ls, err := s.loadState(r.Context(), u, courseOfLesson(r, s, id))
	if err != nil {
		return nil, nil, "", nil, err
	}
	l, ok := ls.lessons[id]
	if !ok {
		return nil, nil, "", nil, platform.Errorf(404, "not_found", "Lesson not found.")
	}
	st, m, err := ls.access(id)
	if err != nil {
		return nil, nil, "", nil, err
	}
	return ls, l, st, m, nil
}

// courseOfLesson finds the course a lesson belongs to ("" if unknown — the
// later lookup reports not found).
func courseOfLesson(r *http.Request, s *Server, id string) string {
	tree, err := s.st.LoadTree(r.Context())
	if err != nil {
		return ""
	}
	mod := ""
	for _, l := range tree.Lessons {
		if l.ID == id {
			mod = l.ModuleID
		}
	}
	for _, c := range tree.Challenges {
		if c.ID == id {
			mod = c.ModuleID
		}
	}
	for _, m := range tree.Modules {
		if m.ID == mod {
			return m.CourseID
		}
	}
	return ""
}

func (s *Server) lessonDTO(ls *learnerState, l *store.Lesson, state string) map[string]any {
	secs := []publicSection{}
	for _, sec := range l.Body.Sections {
		ps := publicSection{Section: sec}
		ps.Section.Checks = nil
		for _, c := range sec.Checks {
			ps.CheckItems = append(ps.CheckItems, c.Describe())
		}
		secs = append(secs, ps)
	}
	prog, ok := ls.lessonProg[l.ID]
	if !ok {
		prog = store.LessonProgress{LessonID: l.ID, ExercisesDone: []string{}}
	}
	prev, next := ls.neighbours(l.ID)
	var mod store.Module
	for _, mm := range ls.modules {
		if mm.ID == l.ModuleID {
			mod = mm
		}
	}
	return map[string]any{
		"lesson": map[string]any{
			"id": l.ID, "title": l.Title, "module_id": l.ModuleID, "est_minutes": l.EstMinutes, "published": l.Published,
			"summary": l.Body.Summary, "objectives": l.Body.Objectives, "sections": secs,
			"knowledge_check":    challenge.PublicQuestions(l.Body.KnowledgeCheck),
			"lab_template":       l.Body.LabTemplate,
			"has_lab":            l.Body.HasLab(),
			"required_exercises": l.Body.RequiredExercises(),
		},
		"state":    state,
		"progress": prog,
		"module":   ls.moduleDTO(mod),
		"prev":     prev,
		"next":     next,
		"preview":  ls.user.IsAdmin() && (!l.Published || state == progress.Locked),
	}
}

func (s *Server) getLesson(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, l, st, _, err := s.lessonForUser(r, u)
	if err != nil {
		return err
	}
	if st != progress.Locked {
		p, err := s.st.TouchLesson(r.Context(), u.ID, l.ID, 0)
		if err != nil {
			return err
		}
		if _, had := ls.lessonProg[l.ID]; !had {
			ls.lessonProg[l.ID] = p
			ls.compute()
			st, _, _ = ls.access(l.ID)
		}
	}
	platform.WriteJSON(w, 200, s.lessonDTO(ls, l, st))
	return nil
}

func (s *Server) lessonHeartbeat(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Seconds int `json:"seconds"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	_, l, _, _, err := s.lessonForUser(r, u)
	if err != nil {
		return err
	}
	// Approximate time: clients report at most once per ~30s while visible.
	secs := min(max(body.Seconds, 0), 60)
	p, err := s.st.TouchLesson(r.Context(), u.ID, l.ID, secs)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"progress": p})
	return nil
}

func (s *Server) lessonKnowledgeCheck(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Answers map[string]challenge.Answer `json:"answers"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	_, l, _, _, err := s.lessonForUser(r, u)
	if err != nil {
		return err
	}
	if len(l.Body.KnowledgeCheck) == 0 {
		return platform.Errorf(400, "no_check", "This lesson has no knowledge check.")
	}
	results, frac := challenge.GradeQuestions(l.Body.KnowledgeCheck, body.Answers)
	passed := frac >= 1
	if passed {
		if err := s.st.SetCheckPassed(r.Context(), u.ID, l.ID); err != nil {
			return err
		}
	}
	platform.WriteJSON(w, 200, map[string]any{"results": results, "passed": passed, "score": int(frac * 100)})
	return nil
}

// exerciseResult is the live status of one guided exercise.
type exerciseResult struct {
	ID     string                  `json:"id"`
	Done   bool                    `json:"done"`
	Checks []challenge.CheckResult `json:"checks"`
}

// evaluateExercises checks every guided exercise against the lab state and
// records newly completed ones. Completed exercises stay completed.
func (s *Server) evaluateExercises(r *http.Request, u *auth.User, l *store.Lesson, c *sim.Cluster) ([]exerciseResult, []string, error) {
	prog, err := s.st.LessonProgressAll(r.Context(), u.ID)
	if err != nil {
		return nil, nil, err
	}
	done := map[string]bool{}
	for _, id := range prog[l.ID].ExercisesDone {
		done[id] = true
	}
	out := []exerciseResult{}
	var newly []string
	for _, sec := range l.Body.Sections {
		if sec.Type != "terminal_exercise" || len(sec.Checks) == 0 {
			continue
		}
		def := &challenge.Definition{Kind: "lab", Requirements: sec.Checks}
		res := challenge.Evaluate(def, c)
		all := true
		for _, cr := range res {
			all = all && cr.Passed
		}
		if all && !done[sec.ID] {
			newly = append(newly, sec.ID)
			done[sec.ID] = true
		}
		out = append(out, exerciseResult{ID: sec.ID, Done: done[sec.ID], Checks: res})
	}
	if len(newly) > 0 {
		if _, err := s.st.AddExercisesDone(r.Context(), u.ID, l.ID, newly); err != nil {
			return nil, nil, err
		}
	}
	list := []string{}
	for id := range done {
		list = append(list, id)
	}
	return out, list, nil
}

func (s *Server) lessonExercisesCheck(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, l, _, _, err := s.lessonForUser(r, u)
	if err != nil {
		return err
	}
	lab, err := s.st.LabByContext(r.Context(), u.ID, "lesson:"+l.ID)
	if err != nil {
		return storeErr(err, "Lab")
	}
	c, err := sim.Load(lab.State)
	if err != nil {
		return err
	}
	res, done, err := s.evaluateExercises(r, u, l, c)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"exercises": res, "exercises_done": done})
	return nil
}

func (s *Server) completeLesson(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, l, st, _, err := s.lessonForUser(r, u)
	if err != nil {
		return err
	}
	if st != progress.Completed {
		prog := ls.lessonProg[l.ID]
		done := map[string]bool{}
		for _, id := range prog.ExercisesDone {
			done[id] = true
		}
		missing := []string{}
		for _, id := range l.Body.RequiredExercises() {
			if !done[id] {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			return &platform.APIError{Status: 409, Code: "incomplete", Message: "Finish the guided terminal exercises first.", Details: map[string]any{"missing_exercises": missing}}
		}
		if len(l.Body.KnowledgeCheck) > 0 && !prog.CheckPassed {
			return &platform.APIError{Status: 409, Code: "incomplete", Message: "Answer the knowledge check correctly first.", Details: map[string]any{"missing_check": true}}
		}
		if err := s.st.CompleteLesson(r.Context(), u.ID, l.ID); err != nil {
			return err
		}
	}
	ls2, err := s.loadState(r.Context(), u, ls.course.ID)
	if err != nil {
		return err
	}
	_, next := ls2.neighbours(l.ID)
	st2, m2, _ := ls2.access(l.ID)
	var mod store.Module
	for _, mm := range ls2.modules {
		if mm.ID == m2.ID {
			mod = mm
		}
	}
	platform.WriteJSON(w, 200, map[string]any{"state": st2, "next": next, "module": ls2.moduleDTO(mod), "continue": ls2.next()})
	return nil
}
