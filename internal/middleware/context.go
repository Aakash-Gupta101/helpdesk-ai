package middleware

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// Keys for values stored on the Gin context during a request.
const (
	actorKey  = "actor"
	loggerKey = "logger"
)

// ErrorResponse is the one error shape every endpoint returns (course, lesson 16.3).
type ErrorResponse struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// AbortWithError stops the request and writes the error shape.
func AbortWithError(c *gin.Context, status int, code, message string, details map[string]string) {
	c.AbortWithStatusJSON(status, ErrorResponse{Code: code, Message: message, Details: details})
}

// ActorFrom returns the logged-in user set by RequireAuth.
func ActorFrom(c *gin.Context) model.Actor {
	actor, _ := c.Get(actorKey)
	a, _ := actor.(model.Actor)
	return a
}

// WithLogger puts the base logger on every request.
// RequestID later replaces it with one that also carries the request ID.
func WithLogger(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(loggerKey, log)
		c.Next()
	}
}

// LoggerFrom returns the request's logger, or a no-op logger if none is set.
func LoggerFrom(c *gin.Context) *zap.Logger {
	if v, ok := c.Get(loggerKey); ok {
		if log, ok := v.(*zap.Logger); ok {
			return log
		}
	}
	return zap.NewNop()
}
