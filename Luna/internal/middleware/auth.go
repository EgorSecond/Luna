package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/service"
)

// UserIDKey is the Gin context key under which the authenticated user's ID is stored.
const UserIDKey = "userID"

// Auth returns a Gin middleware that validates a Bearer JWT token.
// On success it sets:
//
//	c.Keys["userID"] = claims.UserID  (uint64)
//	c.Keys["email"]  = claims.Email   (string)
//
// On failure it aborts with 401 and a JSON error envelope.
func Auth(authSvc service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			abortWithError(c, http.StatusUnauthorized, "missing or malformed Authorization header")
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := authSvc.ValidateToken(tokenStr)
		if err != nil {
			abortWithError(c, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		c.Set(UserIDKey, claims.UserID)
		c.Set("email", claims.Email)
		c.Next()
	}
}

// GetUserID extracts the authenticated user's ID from the Gin context.
// Returns (0, false) if the Auth middleware has not run or the value is missing.
func GetUserID(c *gin.Context) (uint64, bool) {
	raw, exists := c.Get(UserIDKey)
	if !exists {
		return 0, false
	}
	id, ok := raw.(uint64)
	return id, ok
}

// abortWithError writes a JSON error envelope and aborts the middleware chain.
// Uses the same {"data":null,"error":"..."} envelope as handler.Error so that
// all API responses are consistent — without creating an import cycle.
func abortWithError(c *gin.Context, code int, msg string) {
	c.JSON(code, gin.H{"data": nil, "error": msg})
	c.Abort()
}
