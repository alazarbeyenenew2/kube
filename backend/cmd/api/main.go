// Command api runs the kubelab HTTP API.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kubelab/internal/api"
	"kubelab/internal/auth"
	"kubelab/internal/content"
	"kubelab/internal/platform"
	"kubelab/internal/store"
	"kubelab/migrations"
)

func main() {
	checkSeed := flag.Bool("check-seed", false, "validate the embedded seed content and exit")
	flag.Parse()

	level := slog.LevelInfo
	if os.Getenv("KUBELAB_LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	seed, err := content.LoadSeed()
	if err != nil {
		slog.Error("invalid seed content", "err", err)
		os.Exit(1)
	}
	if *checkSeed {
		slog.Info("seed content is valid", "modules", len(seed.Modules))
		return
	}

	cfg, err := platform.LoadConfig()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	if err := run(cfg, seed); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(cfg platform.Config, seed *content.Seed) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := platform.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := platform.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}
	st := store.New(pool)
	if cfg.SeedContent {
		seeded, err := st.SeedIfEmpty(ctx, seed)
		if err != nil {
			return err
		}
		if seeded {
			slog.Info("seeded course content", "modules", len(seed.Modules))
		} else {
			filled, err := st.SeedNewModules(ctx, seed)
			if err != nil {
				return err
			}
			if len(filled) > 0 {
				slog.Info("added new course content to placeholder modules", "modules", filled)
			}
		}
	}
	if cfg.AdminEmail != "" {
		hash, err := auth.HashPassword(cfg.AdminPassword)
		if err != nil {
			return err
		}
		if err := st.EnsureAdmin(ctx, cfg.AdminEmail, hash); err != nil {
			return err
		}
		slog.Info("admin account ready")
	}

	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if s, l, err := st.Cleanup(ctx); err != nil {
					slog.Warn("cleanup failed", "err", err)
				} else if s+l > 0 {
					slog.Info("cleaned up expired data", "sessions", s, "labs", l)
				}
			}
		}
	}()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(cfg, st).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
	return nil
}
