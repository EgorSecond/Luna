// Package router assembles the full HTTP routing tree and wires all middleware
// chains. main.go creates the Dependencies struct and calls SetupRouter once.
package router

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/egortujmukov/luna/internal/handler"
	"github.com/egortujmukov/luna/internal/middleware"
	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/service"
)

// Dependencies holds every wired object that the router needs to register
// handlers and attach middleware. All fields are required.
type Dependencies struct {
	// Handlers
	Auth      *handler.AuthHandler
	Team      *handler.TeamHandler
	Task      *handler.TaskHandler
	Analytics *handler.AnalyticsHandler

	// Middleware dependencies
	AuthSvc     service.AuthService
	TeamRepo    repository.TeamRepository
	RateLimiter *middleware.RateLimiter
}

// SetupRouter returns a fully configured *gin.Engine.
//
// Route groups and middleware order
//
//	GET  /healthz                              — no middleware
//	GET  /metrics                              — no middleware (Prometheus scrape)
//	POST /api/v1/register                      — PrometheusMiddleware → RateLimiter
//	POST /api/v1/login                         — PrometheusMiddleware → RateLimiter
//	*    /api/v1/teams/…                       — PrometheusMiddleware → RateLimiter → Auth [→ RequireTeamRole]
//	*    /api/v1/tasks/…                       — PrometheusMiddleware → RateLimiter → Auth
//	*    /api/v1/analytics/…                   — PrometheusMiddleware → RateLimiter → Auth
func SetupRouter(deps *Dependencies) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(accessLogger())

	// ── Infrastructure ─────────────────────────────────────────────────────────
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// ── API v1 ─────────────────────────────────────────────────────────────────
	// PrometheusMiddleware comes BEFORE RateLimiter so that rate-limited (429)
	// requests are still counted and measured.
	v1 := r.Group("/api/v1")
	v1.Use(middleware.PrometheusMiddleware())
	v1.Use(deps.RateLimiter.Middleware())
	{
		// ── Public ───────────────────────────────────────────────────────────────
		v1.POST("/register", deps.Auth.Register)
		v1.POST("/login",    deps.Auth.Login)

		// ── Protected (JWT required) ──────────────────────────────────────────────
		protected := v1.Group("/")
		protected.Use(middleware.Auth(deps.AuthSvc))
		{
			// ── Teams ─────────────────────────────────────────────────────────────
			teams := protected.Group("/teams")
			teams.POST("", deps.Team.CreateTeam)
			teams.GET("",  deps.Team.GetUserTeams)

			// Any team member
			memberRoutes := teams.Group("/:id")
			memberRoutes.Use(middleware.RequireTeamRole(deps.TeamRepo))
			memberRoutes.GET("/members", deps.Team.GetMembers)

			// Owner or admin only
			adminRoutes := teams.Group("/:id")
			adminRoutes.Use(middleware.RequireTeamRole(deps.TeamRepo, "owner", "admin"))
			adminRoutes.POST("/invite", deps.Team.InviteUser)

			// ── Tasks ─────────────────────────────────────────────────────────────
			// Access control is enforced inside the service layer via IsMember checks.
			tasks := protected.Group("/tasks")
			tasks.POST("", deps.Task.CreateTask)
			tasks.GET("",  deps.Task.ListTasks)

			task := tasks.Group("/:id")
			task.GET("",            deps.Task.GetTask)
			task.PUT("",            deps.Task.UpdateTask)
			task.GET("/history",    deps.Task.GetTaskHistory)
			task.POST("/comments",  deps.Task.AddComment)
			task.GET("/comments",   deps.Task.GetComments)

			// ── Analytics ─────────────────────────────────────────────────────────
			analytics := protected.Group("/analytics")
			analytics.GET("/team-stats",          deps.Analytics.GetTeamStats)
			analytics.GET("/top-creators",        deps.Analytics.GetTopTaskCreators)
			analytics.GET("/orphaned-assignees",  deps.Analytics.GetOrphanedAssignees)
		}
	}

	return r
}

// accessLogger is a minimal structured access-log middleware.
// It fires after the full handler chain so it can log the final status code.
func accessLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http",
			"method",     c.Request.Method,
			"path",       c.Request.URL.Path,
			"status",     c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
			"ip",         c.ClientIP(),
		)
	}
}
