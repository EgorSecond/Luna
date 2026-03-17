package middleware

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
)

// TeamMemberKey is the Gin context key under which the resolved *models.TeamMember is stored.
const TeamMemberKey = "teamMember"

// RequireTeamRole returns a Gin middleware that:
//  1. Parses :id from the URL as teamID.
//  2. Reads userID from the Gin context (set by Auth middleware).
//  3. Loads the team_members row from DB.
//  4. If roles are provided, verifies the member's role is one of them.
//  5. Stores the *models.TeamMember in the context under TeamMemberKey.
//
// Call with no roles to allow any team member:
//
//	RequireTeamRole(repo)               // any member
//	RequireTeamRole(repo, "owner", "admin")   // owner or admin only
func RequireTeamRole(teamRepo repository.TeamRepository, roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		teamID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			abortWithError(c, http.StatusBadRequest, "invalid team id")
			return
		}

		userID, ok := GetUserID(c)
		if !ok {
			abortWithError(c, http.StatusUnauthorized, "unauthorized")
			return
		}

		member, err := teamRepo.GetMember(c.Request.Context(), teamID, userID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				abortWithError(c, http.StatusForbidden, "you are not a member of this team")
				return
			}
			abortWithError(c, http.StatusInternalServerError, "internal error")
			return
		}

		if len(roles) > 0 && !hasRole(member.Role, roles) {
			abortWithError(c, http.StatusForbidden, "insufficient permissions")
			return
		}

		c.Set(TeamMemberKey, member)
		c.Next()
	}
}

// GetTeamMember retrieves the *models.TeamMember stored by RequireTeamRole.
// Returns (nil, false) if the middleware has not run.
func GetTeamMember(c *gin.Context) (*models.TeamMember, bool) {
	raw, exists := c.Get(TeamMemberKey)
	if !exists {
		return nil, false
	}
	m, ok := raw.(*models.TeamMember)
	return m, ok
}

func hasRole(memberRole string, allowed []string) bool {
	for _, r := range allowed {
		if memberRole == r {
			return true
		}
	}
	return false
}
