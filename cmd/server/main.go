package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/httpapi"
	"github.com/AutoShapeBot/VibeAtrium/internal/identity"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
	"github.com/AutoShapeBot/VibeAtrium/internal/settings"
	"github.com/AutoShapeBot/VibeAtrium/migrations"
	"github.com/AutoShapeBot/VibeAtrium/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := platform.LoadConfig()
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
	storage, err := platform.NewLocalStorage(cfg.StorageDir)
	if err != nil {
		return err
	}
	settingsSvc := settings.New(pool)
	if err := settingsSvc.EnsureDefaults(ctx); err != nil {
		return err
	}
	identitySvc := identity.New(pool)
	created, err := identitySvc.BootstrapAdmin(ctx, cfg.BootstrapUser, cfg.BootstrapPassword)
	if err != nil {
		return err
	}
	if created {
		slog.Warn("bootstrap admin created — change the password after first login", "username", cfg.BootstrapUser)
	}

	auditSvc := audit.New(pool)
	catSvc := catalog.New(pool, storage, settingsSvc, auditSvc)
	go expiryLoop(ctx, catSvc)

	webFS, err := web.FS()
	if err != nil {
		slog.Warn("web assets unavailable", "err", err)
	}
	srv, err := httpapi.New(ctx, cfg, pool, storage, webFS)
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("vibeatrium listening", "addr", cfg.Addr, "public_base_url", cfg.PublicBaseURL)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shutdownCtx)
}

func expiryLoop(ctx context.Context, cat *catalog.Service) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	run := func() {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if names, err := cat.ExpireListed(cctx); err != nil {
			slog.Warn("expire listed apps failed", "err", err)
		} else if len(names) > 0 {
			slog.Info("listed apps expired", "count", len(names), "names", strings.Join(names, ", "))
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
