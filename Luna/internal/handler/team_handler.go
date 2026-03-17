package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/middleware"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/service"
)

// TeamHandler handles all /api/v1/teams endpoints.
type TeamHandler struct {
	teamSvc service.TeamService
}

func NewTeamHandler(teamSvc service.TeamService) *TeamHandler {
	return &TeamHandler{teamSvc: teamSvc}
}

// CreateTeam godoc
//
//	POST /api/v1/teams
//	Auth required.
//	201 → TeamResponse | 400 | 500
func (h *TeamHandler) CreateTeam(c *gin.Context) {
	creatorID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.CreateTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	team, err := h.teamSvc.CreateTeam(c.Request.Context(), creatorID, req)
	if err != nil {
		slog.Error("create team", "err", err)
		Error(c, http.StatusInternalServerError, "failed to create team")
		return
	}

	Success(c, http.StatusCreated, team)
}

// GetUserTeams godoc
//
//	GET /api/v1/teams
//	Auth required.
//	200 → []TeamResponse | 500
func (h *TeamHandler) GetUserTeams(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	teams, err := h.teamSvc.GetUserTeams(c.Request.Context(), userID)
	if err != nil {
		slog.Error("get user teams", "err", err)
		Error(c, http.StatusInternalServerError, "failed to get teams")
		return
	}

	Success(c, http.StatusOK, teams)
}

// InviteUser godoc
//
//	POST /api/v1/teams/:id/invite
//	Auth required + owner/admin role (enforced by RequireTeamRole middleware).
//	200 → message | 400 | 403 | 404 | 409 | 500
func (h *TeamHandler) InviteUser(c *gin.Context) {
	teamID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid team id")
		return
	}

	inviterID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req models.InviteUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	err = h.teamSvc.InviteUser(c.Request.Context(), inviterID, teamID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTeamNotFound):
			Error(c, http.StatusNotFound, "team not found")
		case errors.Is(err, service.ErrNotTeamMember):
			Error(c, http.StatusForbidden, "you are not a member of this team")
		case errors.Is(err, service.ErrInsufficientPermissions):
			Error(c, http.StatusForbidden, "only owners and admins can invite users")
		case errors.Is(err, service.ErrUserNotFound):
			Error(c, http.StatusNotFound, "no user with that email address")
		case errors.Is(err, service.ErrAlreadyTeamMember):
			Error(c, http.StatusConflict, "user is already a team member")
		default:
			slog.Error("invite user", "team", teamID, "err", err)
			Error(c, http.StatusInternalServerError, "failed to invite user")
		}
		return
	}

	Success(c, http.StatusOK, gin.H{"message": "user invited successfully"})
}

// GetMembers godoc
//
//	GET /api/v1/teams/:id/members
//	Auth required + team membership (enforced by RequireTeamRole middleware).
//	200 → []TeamMemberResponse | 400 | 403 | 404 | 500
func (h *TeamHandler) GetMembers(c *gin.Context) {
	teamID, err := parseUint64Param(c, "id")
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid team id")
		return
	}

	requesterID, ok := middleware.GetUserID(c)
	if !ok {
		Error(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	members, err := h.teamSvc.GetTeamMembers(c.Request.Context(), requesterID, teamID)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrNotTeamMember):
			Error(c, http.StatusForbidden, "you are not a member of this team")
		default:
			slog.Error("get members", "team", teamID, "err", err)
			Error(c, http.StatusInternalServerError, "failed to get team members")
		}
		return
	}

	Success(c, http.StatusOK, members)
}

// parseUint64Param parses a named Gin URL parameter as uint64.
func parseUint64Param(c *gin.Context, key string) (uint64, error) {
	s := c.Param(key)
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("param %q: %w", key, err)
	}
	return n, nil
}
