package middleware

import (
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// SecurityHeaders sets the headers from lesson 19.4 on every response.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")                                     // browsers must not guess content types
		h.Set("X-Frame-Options", "DENY")                                               // no embedding in other sites' frames
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'") // a JSON API loads nothing
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains") // HTTPS only, once served over HTTPS
		c.Next()
	}
}

// BodyLimit caps request bodies, so a huge upload cannot use up memory.
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}

// CORS lets only the listed front-end origins call the API from a browser
// (course, lesson 19.3). Never "*" together with credentials.
// PATCH is added to the course's list because PATCH /tickets/:id needs it.
func CORS(origins []string) gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowHeaders:     []string{"Authorization", "Content-Type"},
		ExposeHeaders:    []string{requestIDHeader},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}
