package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const requestIDHeader = "X-Request-ID"

// RequestID gives every request an ID, sends it back in the X-Request-ID
// header, and puts a logger carrying it on the context. Every log line for
// the request then has the same request_id, so one request can be followed
// through the logs. A client may send its own ID; it is kept if it looks safe.
func RequestID(base *zap.Logger) gin.HandlerFunc {
	safeID := regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	return func(c *gin.Context) {
		id := c.GetHeader(requestIDHeader)
		if !safeID.MatchString(id) {
			id = newRequestID()
		}
		c.Header(requestIDHeader, id)
		c.Set(loggerKey, base.With(zap.String("request_id", id)))
		c.Next()
	}
}

func newRequestID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// AccessLog writes one structured line per request after it finishes.
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.FullPath() // the route pattern, e.g. /api/v1/tickets/:id
		if path == "" {
			path = c.Request.URL.Path
		}
		fields := []zap.Field{
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		}
		if actor := ActorFrom(c); actor.UserID != 0 {
			fields = append(fields, zap.Uint("user_id", actor.UserID))
		}
		LoggerFrom(c).Info("request", fields...)
	}
}

// Recovery turns a panic in a handler into a logged 500 with the normal
// error shape, instead of crashing the server.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		LoggerFrom(c).Error("panic", zap.Any("panic", recovered), zap.Stack("stack"))
		AbortWithError(c, http.StatusInternalServerError, "internal_error", "internal server error", nil)
	})
}
