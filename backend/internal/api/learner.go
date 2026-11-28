package api

import (
	"context"
	"net/http"
	"sort"
	"strconv"

	"kubelab/internal/auth"
	"kubelab/internal/challenge"
	"kubelab/internal/platform"
	"kubelab/internal/progress"
	"kubelab/internal/store"
)

// learnerState is everything needed to answer "what can this learner see and
// do?" — computed fresh per request from the content tree and their progress.
type learnerState struct {
	user       *auth.User
	tree       *store.Tree
	course     *store.Course
	modules    []store.Module // visible modules of the course, ordered
	lessons    map[string]*store.Lesson
	challenges map[string]*store.Challenge
	modLessons map[string][]*store.Lesson
	modChals   map[string][]*store.Challenge
	lessonProg map[string]store.LessonProgress
	chalSum    map[string]store.ChallengeSummary
	started    map[string]bool
	states     []progress.ModuleState
	stateByMod map[string]*progress.ModuleState
}

func visible(published bool, u *auth.User) bool { return published || u.IsAdmin() }

// loadState builds the learner state for one course ("" = first visible).
func (s *Server) loadState(ctx context.Context, u *auth.User, courseID string) (*learnerState, error) {
	tree, err := s.st.LoadTree(ctx)
	if err != nil {
		return nil, err
	}
	ls := &learnerState{user: u, tree: tree, lessons: map[string]*store.Lesson{}, challenges: map[string]*store.Challenge{},
		modLessons: map[string][]*store.Lesson{}, modChals: map[string][]*store.Challenge{}, stateByMod: map[string]*progress.ModuleState{}}
	for i := range tree.Courses {
		c := &tree.Courses[i]
		if visible(c.Published, u) && (courseID == "" || c.ID == courseID) {
			ls.course = c
			break
		}
	}
	if ls.course == nil {
		return nil, platform.Errorf(404, "not_found", "Course not found.")
	}
	modVisible := map[string]bool{}
	for _, m := range tree.Modules {
		if m.CourseID == ls.course.ID && visible(m.Published, u) {
			ls.modules = append(ls.modules, m)
			modVisible[m.ID] = true
		}
	}
	sort.SliceStable(ls.modules, func(i, j int) bool { return ls.modules[i].Position < ls.modules[j].Position })
	for i := range tree.Lessons {
		l := &tree.Lessons[i]
		if modVisible[l.ModuleID] && visible(l.Published, u) {
			ls.lessons[l.ID] = l
			ls.modLessons[l.ModuleID] = append(ls.modLessons[l.ModuleID], l)
		}
	}
	for i := range tree.Challenges {
		c := &tree.Challenges[i]
		if modVisible[c.ModuleID] && visible(c.Published, u) {
			ls.challenges[c.ID] = c
			ls.modChals[c.ModuleID] = append(ls.modChals[c.ModuleID], c)
		}
	}
	if ls.lessonProg, err = s.st.LessonProgressAll(ctx, u.ID); err != nil {
		return nil, err
	}
	if ls.chalSum, err = s.st.ChallengeSummaries(ctx, u.ID); err != nil {
		return nil, err
	}
	if ls.started, err = s.st.StartedChallenges(ctx, u.ID); err != nil {
		return nil, err
	}
	ls.compute()
	return ls, nil
}

func (ls *learnerState) compute() {
	f := progress.Facts{LessonsCompleted: map[string]bool{}, LessonsStarted: map[string]bool{}, ChallengesPassed: map[string]bool{}, ChallengesAttempted: map[string]bool{}}
	for id, p := range ls.lessonProg {
		f.LessonsStarted[id] = true
		if p.CompletedAt != nil {
			f.LessonsCompleted[id] = true
		}
	}
	for id, c := range ls.chalSum {
		f.ChallengesAttempted[id] = true
		if c.Passed {
			f.ChallengesPassed[id] = true
		}
	}
	for id := range ls.started {
		f.ChallengesAttempted[id] = true
	}
	in := []progress.ModuleInput{}
	for _, m := range ls.modules {
		mi := progress.ModuleInput{ID: m.ID, Title: m.Title, Position: m.Position, ComingSoon: m.ComingSoon}
		for _, l := range ls.modLessons[m.ID] {
			mi.Lessons = append(mi.Lessons, l.ID)
		}
		for _, c := range ls.modChals[m.ID] {
			mi.Challenges = append(mi.Challenges, c.ID)
		}
		in = append(in, mi)
	}
	ls.states = progress.Compute(in, f)
	for i := range ls.states {
		ls.stateByMod[ls.states[i].ID] = &ls.states[i]
	}
}

// access returns the state of a lesson/challenge; admins can open anything.
func (ls *learnerState) access(id string) (string, *progress.ModuleState, error) {
	st, m := progress.ItemAccess(ls.states, id)
	if m == nil {
		return "", nil, platform.ErrNotFound
	}
	if st == progress.Locked && !ls.user.IsAdmin() {
		hint := m.UnlockHint
		if hint == "" {
			hint = "Complete the previous lesson first."
		}
		return st, m, &platform.APIError{Status: 403, Code: "locked", Message: "This item is locked. " + hint, Details: map[string]any{"module_id": m.ID}}
	}
	return st, m, nil
}

// ---- DTOs ---------------------------------------------------------------------------

type lessonItem struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	EstMinutes int    `json:"est_minutes"`
	State      string `json:"state"`
	HasLab     bool   `json:"has_lab"`
	Published  bool   `json:"published"`
}

type challengeItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	Summary   string `json:"summary"`
	State     string `json:"state"`
	Attempts  int    `json:"attempts"`
	BestScore int    `json:"best_score"`
	Published bool   `json:"published"`
}

type moduleItem struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Position   int             `json:"position"`
	Goal       string          `json:"goal"`
	Summary    string          `json:"summary"`
	ComingSoon bool            `json:"coming_soon"`
	Planned    []string        `json:"planned"`
	Published  bool            `json:"published"`
	State      string          `json:"state"`
	UnlockHint string          `json:"unlock_hint,omitempty"`
	Lessons    []lessonItem    `json:"lessons"`
	Challenges []challengeItem `json:"challenges"`
	Done       int             `json:"done"`
	Total      int             `json:"total"`
}

type nextItem struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	ModuleID string `json:"module_id"`
}

func (ls *learnerState) moduleDTO(m store.Module) moduleItem {
	st := ls.stateByMod[m.ID]
	mi := moduleItem{ID: m.ID, Title: m.Title, Position: m.Position, Goal: m.Goal, Summary: m.Summary, ComingSoon: m.ComingSoon,
		Planned: m.Planned, Published: m.Published, State: st.State, UnlockHint: st.UnlockHint,
		Lessons: []lessonItem{}, Challenges: []challengeItem{}}
	for i, l := range ls.modLessons[m.ID] {
		mi.Lessons = append(mi.Lessons, lessonItem{ID: l.ID, Title: l.Title, EstMinutes: l.EstMinutes, State: st.Lessons[i].State, HasLab: l.Body.HasLab(), Published: l.Published})
	}
	for i, c := range ls.modChals[m.ID] {
		sum := ls.chalSum[c.ID]
		mi.Challenges = append(mi.Challenges, challengeItem{ID: c.ID, Title: c.Title, Kind: c.Def.Kind, Summary: c.Def.Summary, State: st.Challenges[i].State,
			Attempts: sum.Attempts, BestScore: sum.BestScore, Published: c.Published})
	}
	mi.Done = st.LessonsDone + st.ChallengesDone
	mi.Total = st.LessonsTotal + st.ChallengesTotal
	return mi
}

func (ls *learnerState) next() *nextItem {
	kind, id, mod := progress.Next(ls.states)
	if kind == "" {
		return nil
	}
	n := &nextItem{Kind: kind, ID: id, ModuleID: mod}
	if kind == "lesson" {
		n.Title = ls.lessons[id].Title
	} else {
		n.Title = ls.challenges[id].Title
	}
	return n
}

func (ls *learnerState) roadmap() map[string]any {
	mods := []moduleItem{}
	for _, m := range ls.modules {
		mods = append(mods, ls.moduleDTO(m))
	}
	return map[string]any{"course": ls.course, "modules": mods, "next": ls.next()}
}

// ---- handlers -----------------------------------------------------------------------

func (s *Server) listCourses(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	tree, err := s.st.LoadTree(r.Context())
	if err != nil {
		return err
	}
	out := []store.Course{}
	for _, c := range tree.Courses {
		if visible(c.Published, u) {
			out = append(out, c)
		}
	}
	platform.WriteJSON(w, 200, map[string]any{"courses": out})
	return nil
}

func (s *Server) getCourse(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, err := s.loadState(r.Context(), u, r.PathValue("courseID"))
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, ls.roadmap())
	return nil
}

func (s *Server) myRoadmap(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, err := s.loadState(r.Context(), u, r.URL.Query().Get("course"))
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, ls.roadmap())
	return nil
}

func (s *Server) getModule(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	id := r.PathValue("moduleID")
	tree, err := s.st.LoadTree(r.Context())
	if err != nil {
		return err
	}
	courseID := ""
	for _, m := range tree.Modules {
		if m.ID == id {
			courseID = m.CourseID
		}
	}
	if courseID == "" {
		return platform.ErrNotFound
	}
	ls, err := s.loadState(r.Context(), u, courseID)
	if err != nil {
		return err
	}
	for _, m := range ls.modules {
		if m.ID == id {
			platform.WriteJSON(w, 200, map[string]any{"module": ls.moduleDTO(m)})
			return nil
		}
	}
	return platform.ErrNotFound
}

func (s *Server) myProgress(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, err := s.loadState(r.Context(), u, r.URL.Query().Get("course"))
	if err != nil {
		return err
	}
	lessonsTotal, lessonsDone, chTotal, chPassed, chAttempted, modsDone, timeSec := 0, 0, 0, 0, 0, 0, 0
	var current *moduleItem
	completedModules := []map[string]any{}
	for _, m := range ls.modules {
		st := ls.stateByMod[m.ID]
		if st.State == progress.ComingSoon {
			continue
		}
		lessonsTotal += st.LessonsTotal
		lessonsDone += st.LessonsDone
		chTotal += st.ChallengesTotal
		chPassed += st.ChallengesDone
		if st.State == progress.Completed {
			modsDone++
			completedModules = append(completedModules, map[string]any{"id": m.ID, "title": m.Title})
		} else if current == nil && (st.State == progress.InProgress || st.State == progress.Available) {
			mi := ls.moduleDTO(m)
			current = &mi
		}
	}
	for id, c := range ls.chalSum {
		if _, ok := ls.challenges[id]; ok && c.Attempts > 0 {
			chAttempted++
		}
	}
	for id, p := range ls.lessonProg {
		if _, ok := ls.lessons[id]; ok {
			timeSec += p.TimeSpentSec
		}
	}
	attempts, err := s.st.Attempts(r.Context(), u.ID, "", 8)
	if err != nil {
		return err
	}
	recent := []map[string]any{}
	for _, a := range attempts {
		title := a.ChallengeID
		if c, ok := ls.challenges[a.ChallengeID]; ok {
			title = c.Title
		}
		recent = append(recent, map[string]any{"id": a.ID, "challenge_id": a.ChallengeID, "challenge_title": title, "score": a.Score, "passed": a.Passed,
			"hints_used": a.HintsUsed, "created_at": a.CreatedAt, "passed_count": a.Breakdown.PassedCount, "total_count": a.Breakdown.TotalCount})
	}
	total := lessonsTotal + chTotal
	pct := 0
	if total > 0 {
		pct = (lessonsDone + chPassed) * 100 / total
	}
	var successRate *float64
	if chAttempted > 0 {
		v := float64(chPassed) / float64(chAttempted)
		successRate = &v
	}
	platform.WriteJSON(w, 200, map[string]any{
		"course":             ls.course,
		"percent":            pct,
		"lessons_done":       lessonsDone,
		"lessons_total":      lessonsTotal,
		"challenges_passed":  chPassed,
		"challenges_total":   chTotal,
		"challenges_tried":   chAttempted,
		"success_rate":       successRate,
		"modules_done":       modsDone,
		"completed_modules":  completedModules,
		"current_module":     current,
		"next":               ls.next(),
		"recent_attempts":    recent,
		"time_spent_minutes": timeSec / 60,
	})
	return nil
}

func (s *Server) myAttempts(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	list, err := s.st.Attempts(r.Context(), u.ID, "", 100)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"attempts": list})
	return nil
}

// publicDef strips answers from a challenge definition.
type publicRequirement struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

func publicRequirements(d *challenge.Definition) []publicRequirement {
	out := []publicRequirement{}
	for i, r := range d.Requirements {
		out = append(out, publicRequirement{ID: "req-" + strconv.Itoa(i), Description: r.Describe()})
	}
	return out
}
