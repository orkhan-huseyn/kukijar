package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the distroless image has no zone files; posting days follow the viewer's zone

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web"
	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/discover"
	"github.com/orkhan-huseyn/kukijar/internal/feature/drafts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/feed"
	"github.com/orkhan-huseyn/kukijar/internal/feature/follows"
	"github.com/orkhan-huseyn/kukijar/internal/feature/media"
	"github.com/orkhan-huseyn/kukijar/internal/feature/notifications"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/reactions"
	"github.com/orkhan-huseyn/kukijar/internal/feature/saves"
	"github.com/orkhan-huseyn/kukijar/internal/feature/sharecard"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db"
	applog "github.com/orkhan-huseyn/kukijar/internal/platform/log"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
	"github.com/orkhan-huseyn/kukijar/internal/platform/storage"
	"github.com/orkhan-huseyn/kukijar/internal/platform/telemetry"
)

func main() {
	applog.Setup()
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	applog.ReportErrors(cfg.PostHogKey, cfg.PostHogHost, cfg.Version)
	stopMetrics, err := telemetry.Setup(ctx, cfg.PostHogKey, cfg.PostHogHost, cfg.Version)
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := stopMetrics(flushCtx); err != nil {
			slog.Warn("metrics: flush failed", "err", err)
		}
	}()

	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		if pool, err = db.Open(ctx, cfg.DatabaseURL); err != nil {
			return err
		}
		defer pool.Close()
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
	}

	deps := web.Deps{Cfg: cfg, Pool: pool, Verifier: auth.NewVerifier(cfg.SessionSecret)}
	if pool != nil {
		deps.Users = users.NewService(pool)
		deps.Tracks = tracks.NewService(pool, deps.Users)
		store, err := storage.New(cfg.BucketEndpoint, cfg.BucketRegion, cfg.BucketKey, cfg.BucketSecret, cfg.BucketName)
		if err != nil {
			return fmt.Errorf("image storage: %w", err)
		}
		deps.Store = store
		templates.MediaPrefix = storage.PublicPrefix
		deps.Posts = posts.NewService(pool, deps.Users, markdown.New(storage.PublicPrefix))
		deps.Media = media.NewService(pool, store, deps.Users)
		deps.Follows = follows.NewService(pool)
		deps.Feed = feed.NewService(pool)
		deps.Reactions = reactions.NewService(pool, deps.Users)
		deps.Saves = saves.NewService(pool, deps.Users)
		deps.Discover = discover.NewService(pool)
		deps.Sharecard = sharecard.NewService(pool, store)
		deps.Notifications = notifications.NewService(pool)
		deps.Drafts = drafts.NewService(pool, deps.Users, deps.Posts)
		// Old kukis get the editor's content, in the order they were written; kukis whose 10-second wait ended while the app slept get posted.
		go func() {
			if n, err := deps.Posts.Backfill(ctx); err != nil {
				slog.Error("backfill chunk content", "err", err, "done", n)
			} else if n > 0 {
				slog.Info("chunk content backfilled", "chunks", n)
			}
			if n, fixed, err := deps.Posts.RepairOrder(ctx); err != nil {
				slog.Error("repair chunk order", "err", err, "done", n)
			} else if n > 0 {
				slog.Info("chunks saved as blocks", "chunks", n, "order_repaired", fixed)
			}
			if n, err := deps.Posts.RepairBreaks(ctx); err != nil {
				slog.Error("repair end breaks", "err", err, "done", n)
			} else if n > 0 {
				slog.Info("stray backslashes removed", "chunks", n)
			}
			if _, err := deps.Drafts.PublishDue(ctx); err != nil {
				slog.Error("publish due drafts", "err", err)
			}
		}()
	}
	if cfg.AppleBundleID != "" {
		deps.Apple = auth.NewApple(cfg.AppleBundleID)
	}
	if cfg.SignInEnabled() && deps.Users != nil {
		deps.Auth = auth.NewClient(cfg.GitHubClientID, cfg.GitHubSecret, cfg.GoogleClientID, cfg.GoogleSecret)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           otelhttp.NewHandler(web.NewRouter(deps), "http.server"),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	slog.Info("listening", "port", cfg.Port, "app_url", cfg.AppURL)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	slog.Info("shut down")
	return nil
}
