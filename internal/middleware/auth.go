package middleware

import (
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// TokenParser checks an access token. service.TokenManager implements it.
type TokenParser interface {
	ParseAccess(token string) (model.Actor, error)
}

// RequireAuth reads "Authorization: Bearer <token>" and stores the actor on the context.
func RequireAuth(tokens TokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || raw == "" {
			AbortWithError(c, http.StatusUnauthorized, "unauthorized", "missing bearer token", nil)
			return
		}
		actor, err := tokens.ParseAccess(raw)
		if err != nil {
			AbortWithError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired token", nil)
			return
		}
		c.Set(actorKey, actor)
		c.Next()
	}
}

// RequireRole lets the request through only if the actor has one of the roles.
// It must run after RequireAuth.
func RequireRole(roles ...model.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !slices.Contains(roles, ActorFrom(c).Role) {
			AbortWithError(c, http.StatusForbidden, "forbidden", "you do not have access to this action", nil)
			return
		}
		c.Next()
	}
}
