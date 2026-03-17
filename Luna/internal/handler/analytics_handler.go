package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/service"
)

// AnalyticsHandler serves the three reporting endpoints.
type AnalyticsHandler struct {
	svc service.AnalyticsService
}

func NewAnalyticsHandler(svc service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

// GetTeamStats godoc
//
//	GET /api/v1/analytics/team-stats
//	Auth required.
//	Returns every team with its member count and the number of tasks completed
//	(status = 'done') in the last 7 days, ordered by done_tasks_last_7_days DESC.
func (h *AnalyticsHandler) GetTeamStats(c *gin.Context) {
	stats, err := h.svc.GetTeamStats(c.Request.Context())
	if err != nil {
		slog.Error("analytics team stats", "err", err)
		Error(c, http.StatusInternalServerError, "failed to fetch team stats")
		return
	}
	Success(c, http.StatusOK, stats)
}

// GetTopTaskCreators godoc
//
//	GET /api/v1/analytics/top-creators
//	Auth required.
//	Returns the top-3 task creators per team over the last 30 days,
//	ranked using the MySQL 8.0 RANK() window function.
func (h *AnalyticsHandler) GetTopTaskCreators(c *gin.Context) {
	creators, err := h.svc.GetTopTaskCreators(c.Request.Context())
	if err != nil {
		slog.Error("analytics top creators", "err", err)
		Error(c, http.StatusInternalServerError, "failed to fetch top creators")
		return
	}
	Success(c, http.StatusOK, creators)
}

// GetOrphanedAssignees godoc
//
//	GET /api/v1/analytics/orphaned-assignees
//	Auth required.
//	Returns tasks whose assignee is no longer a member of the task's team
//	(data-integrity report, detected via NOT EXISTS correlated subquery).
func (h *AnalyticsHandler) GetOrphanedAssignees(c *gin.Context) {
	orphans, err := h.svc.GetOrphanedAssignees(c.Request.Context())
	if err != nil {
		slog.Error("analytics orphaned assignees", "err", err)
		Error(c, http.StatusInternalServerError, "failed to fetch orphaned assignees")
		return
	}
	Success(c, http.StatusOK, orphans)
}
