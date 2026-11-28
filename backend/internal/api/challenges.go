package api

import (
	"errors"
	"net/http"

	"kubelab/internal/auth"
	"kubelab/internal/challenge"
	"kubelab/internal/platform"
	"kubelab/internal/progress"
	sim "kubelab/internal/simulator"
	"kubelab/internal/store"
)

// Solution notes unlock after a pass or after this many failed attempts, so
// learners are never shown the answer before they have tried.
const solutionAfterAttempts = 3

func (s *Server) challengeForUser(r *http.Request, u *auth.User) (*learnerState, *store.Challenge, string, error) {
	id := r.PathValue("challengeID")
	ls, err := s.loadState(r.Context(), u, courseOfLesson(r, s, id))
	if err != nil {
		return nil, nil, "", err
	}
	c, ok := ls.challenges[id]
	if !ok {
		return nil, nil, "", platform.Errorf(404, "not_found", "Challenge not found.")
	}
	st, _, err := ls.access(id)
	if err != nil {
		return nil, nil, "", err
	}
	return ls, c, st, nil
}

func (s *Server) challengeDTO(r *http.Request, ls *learnerState, c *store.Challenge, state string) (map[string]any, error) {
	u := ls.user
	revealed, err := s.st.HintsRevealed(r.Context(), u.ID, c.ID)
	if err != nil {
		return nil, err
	}
	revealed = min(revealed, len(c.Def.Hints))
	attempts, err := s.st.Attempts(r.Context(), u.ID, c.ID, 20)
	if err != nil {
		return nil, err
	}
	sum := ls.chalSum[c.ID]
	solution := ""
	if sum.Passed || sum.Attempts >= solutionAfterAttempts {
		solution = c.Def.Solution
	}
	prev, next := ls.neighbours(c.ID)
	var mod store.Module
	for _, m := range ls.modules {
		if m.ID == c.ModuleID {
			mod = m
		}
	}
	return map[string]any{
		"challenge": map[string]any{
			"id": c.ID, "title": c.Title, "module_id": c.ModuleID, "published": c.Published,
			"kind": c.Def.Kind, "summary": c.Def.Summary, "description": c.Def.Description,
			"lab_template": c.Def.LabTemplate, "requirements": publicRequirements(&c.Def),
			"questions": challenge.PublicQuestions(c.Def.Questions), "diagram": c.Def.Diagram,
			"passing_score": c.Def.PassingScore, "max_commands": c.Def.MaxCommands,
			"hints_total": len(c.Def.Hints),
		},
		"hints":                   c.Def.Hints[:revealed],
		"state":                   state,
		"attempts":                attempts,
		"summary":                 sum,
		"solution_notes":          solution,
		"solution_after_attempts": solutionAfterAttempts,
		"module":                  ls.moduleDTO(mod),
		"prev":                    prev,
		"next":                    next,
		"preview":                 u.IsAdmin() && (!c.Published || state == progress.Locked),
	}, nil
}

func (s *Server) getChallenge(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	ls, c, st, err := s.challengeForUser(r, u)
	if err != nil {
		return err
	}
	dto, err := s.challengeDTO(r, ls, c, st)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, dto)
	return nil
}

func (s *Server) startChallenge(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, c, _, err := s.challengeForUser(r, u)
	if err != nil {
		return err
	}
	if err := s.st.StartChallenge(r.Context(), u.ID, c.ID); err != nil {
		return err
	}
	out := map[string]any{"started": true}
	if c.Def.Kind == "lab" {
		lab, err := s.getOrCreateLab(r, u, "challenge:"+c.ID)
		if err != nil {
			return err
		}
		cl, err := sim.Load(lab.State)
		if err != nil {
			return err
		}
		hist, err := s.st.History(r.Context(), lab.ID, 50)
		if err != nil {
			return err
		}
		out["lab"] = toLabDTO(lab, cl)
		out["history"] = hist
	}
	platform.WriteJSON(w, 200, out)
	return nil
}

func (s *Server) revealHint(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, c, _, err := s.challengeForUser(r, u)
	if err != nil {
		return err
	}
	n, err := s.st.RevealHint(r.Context(), u.ID, c.ID, len(c.Def.Hints))
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"hints": c.Def.Hints[:n], "hints_total": len(c.Def.Hints)})
	return nil
}

func (s *Server) submitChallenge(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	if !s.subLimit.Allow("submit:" + u.ID) {
		return platform.ErrRateLimited
	}
	var body struct {
		Answers map[string]challenge.Answer `json:"answers,omitempty"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	ls, c, _, err := s.challengeForUser(r, u)
	if err != nil {
		return err
	}
	var results []challenge.CheckResult
	fraction := 0.0
	commands := 0
	if c.Def.Kind == "lab" {
		lab, err := s.st.LabByContext(r.Context(), u.ID, "challenge:"+c.ID)
		if errors.Is(err, store.ErrNotFound) {
			return platform.Errorf(409, "no_lab", "Start the challenge lab before submitting.")
		}
		if err != nil {
			return err
		}
		// Let simulated time pass so just-created Pods have had a chance to
		// start, exactly as they would on a real cluster before a grader looks.
		if _, err := s.st.WithLab(r.Context(), u.ID, lab.ID, s.cfg.LabTTL, func(l *store.Lab) ([]byte, error) {
			cl, err := sim.Load(l.State)
			if err != nil {
				return nil, err
			}
			cl.Settle()
			results = challenge.Evaluate(&c.Def, cl)
			commands = cl.CommandCount
			return cl.Snapshot()
		}); err != nil {
			return err
		}
	} else {
		results, fraction = challenge.GradeQuestions(c.Def.Questions, body.Answers)
	}
	hints, err := s.st.HintsRevealed(r.Context(), u.ID, c.ID)
	if err != nil {
		return err
	}
	prior, err := s.st.CountAttempts(r.Context(), u.ID, c.ID)
	if err != nil {
		return err
	}
	score := challenge.ComputeScore(&c.Def, results, fraction, commands, hints, prior)
	a := &store.Attempt{ChallengeID: c.ID, Score: score.Total, Passed: score.Passed, HintsUsed: hints, CommandsCount: commands, Breakdown: score, Results: results}
	if err := s.st.StartChallenge(r.Context(), u.ID, c.ID); err != nil {
		return err
	}
	if err := s.st.InsertAttempt(r.Context(), u.ID, a); err != nil {
		return err
	}

	before := map[string]string{}
	for _, m := range ls.states {
		before[m.ID] = m.State
	}
	ls2, err := s.loadState(r.Context(), u, ls.course.ID)
	if err != nil {
		return err
	}
	unlocked := []string{}
	for _, m := range ls2.states {
		if before[m.ID] == progress.Locked && m.State != progress.Locked {
			for _, mm := range ls2.modules {
				if mm.ID == m.ID {
					unlocked = append(unlocked, mm.Title)
				}
			}
		}
	}
	st, _, _ := ls2.access(c.ID)
	dto, err := s.challengeDTO(r, ls2, ls2.challenges[c.ID], st)
	if err != nil {
		return err
	}
	dto["attempt"] = a
	dto["unlocked_modules"] = unlocked
	dto["continue"] = ls2.next()
	platform.WriteJSON(w, 200, dto)
	return nil
}

func (s *Server) challengeAttempts(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, c, _, err := s.challengeForUser(r, u)
	if err != nil {
		return err
	}
	list, err := s.st.Attempts(r.Context(), u.ID, c.ID, 100)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"attempts": list})
	return nil
}
