// Package api wires HTTP routes to the store, simulator and challenge engine.
package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kubelab/internal/auth"
	"kubelab/internal/platform"
	"kubelab/internal/store"
)

const maxBody = 256 << 10

type Server struct {
	cfg       platform.Config
	st        *store.Store
	authLimit *platform.RateLimiter
	cmdLimit  *platform.RateLimiter
	subLimit  *platform.RateLimiter
}

func New(cfg platform.Config, st *store.Store) *Server {
	return &Server{
		cfg:       cfg,
		st:        st,
		authLimit: platform.NewRateLimiter(10, 10),
		cmdLimit:  platform.NewRateLimiter(120, 40),
		subLimit:  platform.NewRateLimiter(30, 10),
	}
}

type H = platform.HandlerFunc

// Handler builds the full HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, h H) { mux.Handle(pattern, h) }

	api("GET /api/v1/health", s.health)

	api("POST /api/v1/auth/register", s.register)
	api("POST /api/v1/auth/login", s.login)
	api("POST /api/v1/auth/logout", s.logout)
	api("GET /api/v1/me", s.requireUser(s.me))
	api("PATCH /api/v1/me", s.requireUser(s.updateMe))
	api("GET /api/v1/me/progress", s.requireUser(s.myProgress))
	api("GET /api/v1/me/roadmap", s.requireUser(s.myRoadmap))
	api("GET /api/v1/me/attempts", s.requireUser(s.myAttempts))

	api("GET /api/v1/courses", s.requireUser(s.listCourses))
	api("GET /api/v1/courses/{courseID}", s.requireUser(s.getCourse))
	api("GET /api/v1/modules/{moduleID}", s.requireUser(s.getModule))
	api("GET /api/v1/lessons/{lessonID}", s.requireUser(s.getLesson))
	api("POST /api/v1/lessons/{lessonID}/heartbeat", s.requireUser(s.lessonHeartbeat))
	api("POST /api/v1/lessons/{lessonID}/check", s.requireUser(s.lessonKnowledgeCheck))
	api("POST /api/v1/lessons/{lessonID}/exercises/check", s.requireUser(s.lessonExercisesCheck))
	api("POST /api/v1/lessons/{lessonID}/complete", s.requireUser(s.completeLesson))

	api("GET /api/v1/challenges/{challengeID}", s.requireUser(s.getChallenge))
	api("POST /api/v1/challenges/{challengeID}/start", s.requireUser(s.startChallenge))
	api("POST /api/v1/challenges/{challengeID}/hint", s.requireUser(s.revealHint))
	api("POST /api/v1/challenges/{challengeID}/submit", s.requireUser(s.submitChallenge))
	api("GET /api/v1/challenges/{challengeID}/attempts", s.requireUser(s.challengeAttempts))

	api("POST /api/v1/labs", s.requireUser(s.createLab))
	api("GET /api/v1/labs/{labID}", s.requireUser(s.getLab))
	api("POST /api/v1/labs/{labID}/commands", s.requireUser(s.labCommand))
	api("POST /api/v1/labs/{labID}/apply", s.requireUser(s.labApply))
	api("PUT /api/v1/labs/{labID}/files", s.requireUser(s.labSaveFile))
	api("DELETE /api/v1/labs/{labID}/files/{name}", s.requireUser(s.labDeleteFile))
	api("POST /api/v1/labs/{labID}/validate", s.requireUser(s.labValidate))
	api("POST /api/v1/labs/{labID}/reset", s.requireUser(s.labReset))
	api("GET /api/v1/labs/{labID}/resources", s.requireUser(s.labResources))
	api("GET /api/v1/labs/{labID}/events", s.requireUser(s.labEvents))
	api("GET /api/v1/labs/{labID}/history", s.requireUser(s.labHistory))

	api("GET /api/v1/admin/content", s.requireAdmin(s.adminContent))
	api("GET /api/v1/admin/meta", s.requireAdmin(s.adminMeta))
	api("POST /api/v1/admin/validate", s.requireAdmin(s.adminValidate))
	api("POST /api/v1/admin/courses", s.requireAdmin(s.adminCreateCourse))
	api("PATCH /api/v1/admin/courses/{id}", s.requireAdmin(s.adminUpdateCourse))
	api("POST /api/v1/admin/modules", s.requireAdmin(s.adminCreateModule))
	api("PATCH /api/v1/admin/modules/{id}", s.requireAdmin(s.adminUpdateModule))
	api("POST /api/v1/admin/lessons", s.requireAdmin(s.adminCreateLesson))
	api("PATCH /api/v1/admin/lessons/{id}", s.requireAdmin(s.adminUpdateLesson))
	api("POST /api/v1/admin/challenges", s.requireAdmin(s.adminCreateChallenge))
	api("PATCH /api/v1/admin/challenges/{id}", s.requireAdmin(s.adminUpdateChallenge))
	api("POST /api/v1/admin/content/{kind}/{id}/publish", s.requireAdmin(s.adminPublish))
	api("DELETE /api/v1/admin/content/{kind}/{id}", s.requireAdmin(s.adminDelete))
	api("POST /api/v1/admin/reorder", s.requireAdmin(s.adminReorder))
	api("GET /api/v1/admin/analytics", s.requireAdmin(s.adminAnalytics))
	api("GET /api/v1/admin/audit", s.requireAdmin(s.adminAudit))

	mux.Handle("/api/", H(func(w http.ResponseWriter, r *http.Request) error { return platform.ErrNotFound }))
	if s.cfg.StaticDir != "" {
		mux.Handle("/", spaHandler(s.cfg.StaticDir))
	}

	var h http.Handler = mux
	h = s.identify(h)
	h = csrfGuard(h)
	h = platform.CORS(s.cfg.AllowedOrigins)(h)
	h = platform.SecurityHeaders(h)
	h = platform.Logging(h)
	return h
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.DB.Ping(ctx); err != nil {
		platform.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "database": "unreachable"})
		return nil
	}
	platform.WriteJSON(w, 200, map[string]any{"status": "ok", "database": "ok"})
	return nil
}

// csrfGuard: state-changing API requests must be JSON. Browsers cannot send
// application/json cross-site without a CORS preflight, and the session
// cookie is SameSite=Lax, which together block CSRF.
func csrfGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
					platform.WriteError(w, r, platform.Errorf(415, "bad_content_type", "Content-Type must be application/json."))
					return
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" && strings.HasPrefix(r.URL.Path, "/api/") {
			u, err := s.st.UserBySession(r.Context(), auth.HashToken(c.Value))
			if err == nil {
				r = r.WithContext(auth.WithUser(r.Context(), u))
			} else if !errors.Is(err, store.ErrNotFound) {
				platform.WriteError(w, r, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireUser(h func(w http.ResponseWriter, r *http.Request, u *auth.User) error) H {
	return func(w http.ResponseWriter, r *http.Request) error {
		u := auth.FromContext(r.Context())
		if u == nil {
			return platform.ErrUnauthorized
		}
		return h(w, r, u)
	}
}

func (s *Server) requireAdmin(h func(w http.ResponseWriter, r *http.Request, u *auth.User) error) H {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request, u *auth.User) error {
		if !u.IsAdmin() {
			return platform.ErrForbidden
		}
		return h(w, r, u)
	})
}

// spaHandler serves the built frontend and falls back to index.html for
// client-side routes.
func spaHandler(dir string) http.Handler {
	fsrv := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fsrv.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}

func storeErr(err error, what string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return platform.Errorf(404, "not_found", "%s not found.", what)
	case errors.Is(err, store.ErrDuplicate):
		return platform.Errorf(409, "conflict", "%s already exists.", what)
	}
	return err
}
