package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"kubelab/internal/auth"
	"kubelab/internal/platform"
	"kubelab/internal/store"
)

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name,omitempty"`
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	token, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := s.st.CreateSession(r.Context(), u.ID, hash, s.cfg.SessionTTL); err != nil {
		return err
	}
	auth.SetCookie(w, token, s.cfg.SessionTTL, s.cfg.CookieSecure)
	return nil
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	if !s.authLimit.Allow("auth:" + platform.ClientIP(r)) {
		return platform.ErrRateLimited
	}
	var c credentials
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	email, name, err := auth.ValidateRegistration(c.Email, c.DisplayName, c.Password)
	if err != nil {
		return platform.Errorf(400, "invalid", "%s", err.Error())
	}
	hash, err := auth.HashPassword(c.Password)
	if err != nil {
		return err
	}
	u, err := s.st.CreateUser(r.Context(), email, name, hash, "learner")
	if errors.Is(err, store.ErrDuplicate) {
		return platform.Errorf(409, "email_taken", "An account with this email already exists. Try signing in instead.")
	}
	if err != nil {
		return err
	}
	if err := s.startSession(w, r, u); err != nil {
		return err
	}
	platform.WriteJSON(w, 201, map[string]any{"user": u})
	return nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	if !s.authLimit.Allow("auth:" + platform.ClientIP(r)) {
		return platform.ErrRateLimited
	}
	var c credentials
	if err := platform.DecodeJSON(r, &c, maxBody); err != nil {
		return err
	}
	u, hash, err := s.st.UserByEmail(r.Context(), strings.TrimSpace(c.Email))
	if errors.Is(err, store.ErrNotFound) {
		auth.CheckDummy(c.Password)
		return platform.Errorf(401, "invalid_credentials", "Email or password is incorrect.")
	}
	if err != nil {
		return err
	}
	if !auth.CheckPassword(hash, c.Password) {
		return platform.Errorf(401, "invalid_credentials", "Email or password is incorrect.")
	}
	if err := s.startSession(w, r, u); err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"user": u})
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" {
		if err := s.st.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			return err
		}
	}
	auth.ClearCookie(w, s.cfg.CookieSecure)
	platform.WriteJSON(w, 200, map[string]any{"ok": true})
	return nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	platform.WriteJSON(w, 200, map[string]any{"user": u})
	return nil
}

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request, u *auth.User) error {
	var body struct {
		DisplayName string `json:"display_name"`
	}
	if err := platform.DecodeJSON(r, &body, maxBody); err != nil {
		return err
	}
	name := strings.TrimSpace(body.DisplayName)
	if n := utf8.RuneCountInString(name); n < 1 || n > 60 {
		return platform.Errorf(400, "invalid", "Display name must be between 1 and 60 characters.")
	}
	nu, err := s.st.UpdateDisplayName(r.Context(), u.ID, name)
	if err != nil {
		return err
	}
	platform.WriteJSON(w, 200, map[string]any{"user": nu})
	return nil
}
