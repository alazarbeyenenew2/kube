// Package platform holds cross-cutting infrastructure: configuration,
// database access, migrations and HTTP helpers.
package platform

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is read from environment variables only. Secrets (database
// password, admin password) never come from flags or files in the repo.
type Config struct {
	Addr           string
	DatabaseURL    string
	CookieSecure   bool
	AllowedOrigins []string
	SessionTTL     time.Duration
	LabTTL         time.Duration
	AdminEmail     string
	AdminPassword  string
	StaticDir      string
	LogLevel       string
	SeedContent    bool
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// LoadConfig reads KUBELAB_* environment variables.
func LoadConfig() (Config, error) {
	c := Config{
		Addr:          env("KUBELAB_ADDR", ":8080"),
		DatabaseURL:   env("KUBELAB_DATABASE_URL", ""),
		AdminEmail:    env("KUBELAB_ADMIN_EMAIL", ""),
		AdminPassword: env("KUBELAB_ADMIN_PASSWORD", ""),
		StaticDir:     env("KUBELAB_STATIC_DIR", ""),
		LogLevel:      env("KUBELAB_LOG_LEVEL", "info"),
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("KUBELAB_DATABASE_URL is required (e.g. postgres://kubelab:kubelab@localhost:5433/kubelab?sslmode=disable)")
	}
	var err error
	if c.CookieSecure, err = strconv.ParseBool(env("KUBELAB_COOKIE_SECURE", "false")); err != nil {
		return c, fmt.Errorf("KUBELAB_COOKIE_SECURE: %w", err)
	}
	if c.SeedContent, err = strconv.ParseBool(env("KUBELAB_SEED_CONTENT", "true")); err != nil {
		return c, fmt.Errorf("KUBELAB_SEED_CONTENT: %w", err)
	}
	if c.SessionTTL, err = time.ParseDuration(env("KUBELAB_SESSION_TTL", "336h")); err != nil {
		return c, fmt.Errorf("KUBELAB_SESSION_TTL: %w", err)
	}
	if c.LabTTL, err = time.ParseDuration(env("KUBELAB_LAB_TTL", "72h")); err != nil {
		return c, fmt.Errorf("KUBELAB_LAB_TTL: %w", err)
	}
	for _, o := range strings.Split(env("KUBELAB_ALLOWED_ORIGINS", "http://localhost:5173"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	if c.AdminEmail != "" && len(c.AdminPassword) < 10 {
		return c, fmt.Errorf("KUBELAB_ADMIN_PASSWORD must be at least 10 characters when KUBELAB_ADMIN_EMAIL is set")
	}
	return c, nil
}
