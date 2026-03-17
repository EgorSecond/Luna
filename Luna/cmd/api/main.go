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

	"github.com/egortujmukov/luna/internal/cache"
	"github.com/egortujmukov/luna/internal/config"
	"github.com/egortujmukov/luna/internal/database"
	"github.com/egortujmukov/luna/internal/handler"
	"github.com/egortujmukov/luna/internal/middleware"
	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/router"
	"github.com/egortujmukov/luna/internal/service"
)

func main() {
	// ── Structured logger ─────────────────────────────────────────────────────
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	// ── Config ────────────────────────────────────────────────────────────────
	cfg, err := config.Load("config.yaml")
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	slog.Info("config loaded")

	// ── MySQL ─────────────────────────────────────────────────────────────────
	// db is closed explicitly after graceful shutdown — do NOT defer here.
	db, err := database.NewMySQL(cfg.Database)
	if err != nil {
		slog.Error("connect mysql", "err", err)
		os.Exit(1)
	}
	slog.Info("mysql connected", "host", cfg.Database.Host, "db", cfg.Database.Name)

	// ── Redis ─────────────────────────────────────────────────────────────────
	// rdb is closed explicitly after graceful shutdown — do NOT defer here.
	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		slog.Error("connect redis", "err", err)
		os.Exit(1)
	}
	slog.Info("redis connected", "addr", cfg.Redis.Addr())

	// ── Repositories ──────────────────────────────────────────────────────────
	userRepo      := repository.NewUserRepository(db)
	teamRepo      := repository.NewTeamRepository(db)
	taskRepo      := repository.NewTaskRepository(db)
	analyticsRepo := repository.NewAnalyticsRepository(db)

	// ── Cache ─────────────────────────────────────────────────────────────────
	taskCache := cache.NewTaskCache(rdb)

	// ── Services ──────────────────────────────────────────────────────────────
	authSvc      := service.NewAuthService(userRepo, cfg.JWT)
	emailSvc     := service.NewCircuitBreakerEmailService(service.NewMockEmailService())
	teamSvc      := service.NewTeamService(teamRepo, userRepo, emailSvc)
	taskSvc      := service.NewTaskService(taskRepo, teamRepo, taskCache)
	analyticsSvc := service.NewAnalyticsService(analyticsRepo)

	// ── Handlers ──────────────────────────────────────────────────────────────
	authHandler      := handler.NewAuthHandler(authSvc)
	teamHandler      := handler.NewTeamHandler(teamSvc)
	taskHandler      := handler.NewTaskHandler(taskSvc)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsSvc)

	// ── Router ────────────────────────────────────────────────────────────────
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimit.Requests)

	r := router.SetupRouter(&router.Dependencies{
		Auth:        authHandler,
		Team:        teamHandler,
		Task:        taskHandler,
		Analytics:   analyticsHandler,
		AuthSvc:     authSvc,
		TeamRepo:    teamRepo,
		RateLimiter: rateLimiter,
	})

	// ── HTTP server ───────────────────────────────────────────────────────────
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.Timeout,
		WriteTimeout: cfg.Server.Timeout,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		slog.Info("HTTP server starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server fatal error", "err", err)
			os.Exit(1)
		}
	}()

	// ── Graceful shutdown ─────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	sig := <-quit
	slog.Info("shutdown signal received", "signal", fmt.Sprint(sig))

	slog.Info("draining in-flight HTTP requests", "timeout", "15s")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutCancel()

	if err := srv.Shutdown(shutCtx); err != nil {
		slog.Error("HTTP server forced to close", "err", err)
	} else {
		slog.Info("HTTP server stopped gracefully")
	}

	slog.Info("closing MySQL connection pool")
	if err := db.Close(); err != nil {
		slog.Error("close mysql", "err", err)
	} else {
		slog.Info("MySQL connection pool closed")
	}

	slog.Info("closing Redis connection")
	if err := rdb.Close(); err != nil {
		slog.Error("close redis", "err", err)
	} else {
		slog.Info("Redis connection closed")
	}

	slog.Info("shutdown complete")
}
