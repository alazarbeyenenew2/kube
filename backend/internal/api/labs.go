package api

import (
	"errors"
	"net/http"
	"strings"

	"kubelab/internal/auth"
	"kubelab/internal/platform"
	sim "kubelab/internal/simulator"
	"kubelab/internal/store"
)

// A lab context identifies what a lab belongs to: "sandbox",
// "lesson:<id>" or "challenge:<id>". Each learner has at most one live lab
// per context, so refreshing the browser resumes the same cluster.

func (s *Server) resolveLabContext(r *http.Request, u *auth.User, labCtx string) (template string, err error) {
	if labCtx == "sandbox" {
		return "empty", nil
	}
	kind, id, ok := strings.Cut(labCtx, ":")
	if !ok || (kind != "lesson" && kind != "challenge") {
		return "", platform.Errorf(400, "bad_context", `context must be "sandbox", "lesson:<id>" or "challenge:<id>".`)
	}
	ls, err := s.loadState(r.Context(), u, courseOfLesson(r, s, id))
	if err != nil {
		return "", err
	}
	if _, _, err := ls.access(id); err != nil {
		return "", err
	}
	if kind == "lesson" {
		l, ok := ls.lessons[id]
		if !ok || !l.Body.HasLab() {
			return "", platform.Errorf(404, "not_found", "This lesson has no lab.")
		}
		return l.Body.LabTemplate, nil
	}
	c, ok := ls.challenges[id]
	if !ok || c.Def.Kind != "lab" {
		return "", platform.Errorf(404, "not_found", "This challenge has no lab.")
	}
	return c.Def.LabTemplate, nil
}

func (s *Server) newLab(r *http.Request, u *auth.User, labCtx, template string, isReset bool) (*store.Lab, error) {
	c, err := sim.NewFromTemplate(template)
	if err != nil {
		return nil, err
	}
	state, err := c.Snapshot()
	if err != nil {
		return nil, err
	}
	return s.st.UpsertLab(r.Context(), u.ID, labCtx, template, state, s.cfg.LabTTL, isReset)
}

// getOrCreateLab resumes the live lab for a context or creates one.
func (s *Server) getOrCreateLab(r *http.Request, u *auth.User, labCtx string) (*store.Lab, error) {
	template, err := s.resolveLabContext(r, u, labCtx)
	if err != nil {
		return nil, err
	}
	lab, err := s.st.LabByContext(r.Context(), u.ID, labCtx)
	if err == nil {
		return lab, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return s.newLab(r, u, labCtx, template, false)
}

type labDTO struct {
	*store.Lab
	View          sim.View          `json:"view"`
	Files         map[string]string `json:"files"`
	CommandsCount int               `json:"commands_count"`
	Simulated     bool              `json:"simulated"`
}

func toLabDTO(l *store.Lab, c *sim.Cluster) labDTO {
	files := map[string]string{}
	for k, v := range c.Files {
		files[k] = v
	}
	return labDTO{Lab: l, View: c.View(), Files: files, CommandsCount: c.CommandCount, Simulated: true}
}

func (s *Server) createLab(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Context string `json:"context"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	lab, err := s.getOrCreateLab(r, u, body.Context)
	if err != nil {
		return err
	}
	c, err := sim.Load(lab.State)
	if err != nil {
		return err
	}
	hist, err := s.st.History(r.Context(), lab.ID, 50)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lab": toLabDTO(lab, c), "history": hist})
	return nil
}

func (s *Server) loadLab(r *http.Request, u *auth.User) (*store.Lab, *sim.Cluster, error) {
	if !validUUID(r.PathValue("labID")) {
		return nil, nil, platform.Errorf(404, "lab_not_found", "Lab not found.")
	}
	lab, err := s.st.LabByID(r.Context(), u.ID, r.PathValue("labID"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, platform.Errorf(404, "lab_not_found", "This lab has expired or does not exist. Reopen the lesson to start a fresh lab.")
		}
		return nil, nil, err
	}
	c, err := sim.Load(lab.State)
	return lab, c, err
}

func (s *Server) getLab(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	lab, c, err := s.loadLab(r, u)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lab": toLabDTO(lab, c)})
	return nil
}

// mutateLab runs fn on the locked cluster and persists the result.
func (s *Server) mutateLab(r *http.Request, u *auth.User, fn func(c *sim.Cluster) error) (*store.Lab, *sim.Cluster, error) {
	if !validUUID(r.PathValue("labID")) {
		return nil, nil, platform.Errorf(404, "lab_not_found", "Lab not found.")
	}
	var cluster *sim.Cluster
	lab, err := s.st.WithLab(r.Context(), u.ID, r.PathValue("labID"), s.cfg.LabTTL, func(l *store.Lab) ([]byte, error) {
		c, err := sim.Load(l.State)
		if err != nil {
			return nil, err
		}
		if err := fn(c); err != nil {
			return nil, err
		}
		state, err := c.Snapshot()
		if err != nil {
			return nil, err
		}
		if len(state) > store.MaxLabStateBytes {
			return nil, platform.Errorf(413, "lab_too_large", "This lab has grown too large. Delete some resources or reset the lab.")
		}
		cluster = c
		return state, nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, platform.Errorf(404, "lab_not_found", "This lab has expired or does not exist. Reopen the lesson to start a fresh lab.")
	}
	return lab, cluster, err
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, ch := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if ch != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", ch) {
			return false
		}
	}
	return true
}

// afterCommand builds the common response: result, explorer view and — for
// lesson labs — live guided-exercise status.
func (s *Server) afterCommand(w http.ResponseWriter, r *http.Request, u *auth.User, lab *store.Lab, c *sim.Cluster, res sim.Result, extra map[string]any) error {
	out := map[string]any{"result": res, "lab": toLabDTO(lab, c)}
	if id, ok := strings.CutPrefix(lab.Context, "lesson:"); ok {
		tree, err := s.st.LoadTree(r.Context())
		if err != nil {
			return err
		}
		for i := range tree.Lessons {
			if tree.Lessons[i].ID == id {
				ex, done, err := s.evaluateExercises(r, u, &tree.Lessons[i], c)
				if err != nil {
					return err
				}
				out["exercises"] = ex
				out["exercises_done"] = done
			}
		}
	}
	for k, v := range extra {
		out[k] = v
	}
	platform.WriteJSON(w, 200, out)
	return nil
}

func (s *Server) labCommand(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	if !s.cmdLimit.Allow("cmd:" + u.ID) {
		return platform.ErrRateLimited
	}
	var body struct {
		Command string `json:"command"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	cmd := strings.TrimSpace(body.Command)
	if len(cmd) > sim.MaxCommandLength {
		return platform.Errorf(400, "too_long", "Command is too long (max %d characters).", sim.MaxCommandLength)
	}
	var res sim.Result
	lab, c, err := s.mutateLab(r, u, func(c *sim.Cluster) error {
		res = c.Execute(cmd)
		return nil
	})
	if err != nil {
		return err
	}
	if cmd != "" && !res.Clear {
		if err := s.st.AddHistory(r.Context(), lab.ID, cmd, res.Error); err != nil {
			return err
		}
	}
	return s.afterCommand(w, r, u, lab, c, res, nil)
}

type fileBody struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
	DryRun   bool   `json:"dry_run,omitempty"`
}

func (s *Server) labApply(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	if !s.cmdLimit.Allow("cmd:" + u.ID) {
		return platform.ErrRateLimited
	}
	var body fileBody
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	var res sim.Result
	var verrs []sim.ValidationError
	cmd := "kubectl apply -f " + body.Filename
	if body.DryRun {
		cmd += " --dry-run=client"
	}
	lab, c, err := s.mutateLab(r, u, func(c *sim.Cluster) error {
		if err := c.SaveFile(body.Filename, body.Content); err != nil {
			return platform.Errorf(400, "bad_file", "%s", err.Error())
		}
		verrs = sim.ValidateManifest(body.Content)
		res = c.Execute(cmd)
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.st.AddHistory(r.Context(), lab.ID, cmd, res.Error); err != nil {
		return err
	}
	return s.afterCommand(w, r, u, lab, c, res, map[string]any{"validation": validationDTO(verrs)})
}

func validationDTO(v []sim.ValidationError) []map[string]any {
	out := []map[string]any{}
	for _, e := range v {
		out = append(out, map[string]any{"line": e.Line, "path": e.Path, "message": e.Message, "text": e.String()})
	}
	return out
}

func (s *Server) labSaveFile(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body fileBody
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	lab, c, err := s.mutateLab(r, u, func(c *sim.Cluster) error {
		if err := c.SaveFile(body.Filename, body.Content); err != nil {
			return platform.Errorf(400, "bad_file", "%s", err.Error())
		}
		return nil
	})
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lab": toLabDTO(lab, c), "validation": validationDTO(sim.ValidateManifest(body.Content))})
	return nil
}

func (s *Server) labDeleteFile(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	name := r.PathValue("name")
	lab, c, err := s.mutateLab(r, u, func(c *sim.Cluster) error {
		c.DeleteFile(name)
		return nil
	})
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lab": toLabDTO(lab, c)})
	return nil
}

func (s *Server) labValidate(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		Content string `json:"content"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	if _, _, err := s.loadLab(r, u); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"validation": validationDTO(sim.ValidateManifest(body.Content))})
	return nil
}

func (s *Server) labReset(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	lab, _, err := s.loadLab(r, u)
	if err != nil {
		return err
	}
	template, err := s.resolveLabContext(r, u, lab.Context)
	if err != nil {
		return err
	}
	nl, err := s.newLab(r, u, lab.Context, template, true)
	if err != nil {
		return err
	}
	if err := s.st.ClearHistory(r.Context(), nl.ID); err != nil {
		return err
	}
	c, err := sim.Load(nl.State)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"lab": toLabDTO(nl, c)})
	return nil
}

func (s *Server) labResources(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, c, err := s.loadLab(r, u)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, c.View())
	return nil
}

func (s *Server) labEvents(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	_, c, err := s.loadLab(r, u)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"events": c.View().Events})
	return nil
}

func (s *Server) labHistory(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	lab, _, err := s.loadLab(r, u)
	if err != nil {
		return err
	}
	h, err := s.st.History(r.Context(), lab.ID, 200)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"history": h})
	return nil
}
