package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/middleware"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

const maxBodyBytes = 1 << 20 // 1 MB

// Pinger checks the database for /readyz. repository.Store implements it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps is everything the router needs. main.go builds it.
type Deps struct {
	Log    *zap.Logger
	DB     Pinger
	Tokens middleware.TokenParser

	Auth    *service.AuthService
	Users   *service.UserService
	Tickets *service.TicketService
	KB      *service.KBService
	Drafts  *service.DraftService
	Stats   *service.StatsService

	CORSOrigins         []string
	RateLimitPerMin     int // all API routes, per client IP
	AuthRateLimitPerMin int // login and register, per client IP
}

func NewRouter(d Deps) *gin.Engine {
	useJSONFieldNames()

	r := gin.New()
	// Use the real TCP address for the client IP. Trusting X-Forwarded-For
	// from anyone would let a client fake its IP and dodge the rate limit.
	_ = r.SetTrustedProxies(nil)
	r.Use(
		middleware.RequestID(d.Log), // first: everything after it logs with the request ID
		middleware.Recovery(),
		middleware.AccessLog(),
		middleware.SecurityHeaders(),
		middleware.CORS(d.CORSOrigins),
		middleware.BodyLimit(maxBodyBytes),
	)
	r.NoRoute(func(c *gin.Context) {
		respondError(c, http.StatusNotFound, "not_found", "route not found", nil)
	})

	// Health checks (course, lesson 21.4): not rate limited, no login.
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"}) // the process is alive
	})
	r.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			middleware.LoggerFrom(c).Warn("readyz: database ping failed", zap.Error(err))
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"}) // ready for traffic
	})

	requireAuth := middleware.RequireAuth(d.Tokens)
	staffOnly := middleware.RequireRole(model.RoleStaff, model.RoleAdmin)
	adminOnly := middleware.RequireRole(model.RoleAdmin)
	authLimit := middleware.NewRateLimiter(d.AuthRateLimitPerMin).Middleware()

	api := r.Group("/api/v1", middleware.NewRateLimiter(d.RateLimitPerMin).Middleware())

	authH := NewAuthHandler(d.Auth, d.Users)
	auth := api.Group("/auth")
	auth.POST("/register", authLimit, authH.register)
	auth.POST("/login", authLimit, authH.login)
	auth.POST("/refresh", authH.refresh)
	auth.POST("/logout", authH.logout)
	auth.GET("/me", requireAuth, authH.me)

	ticketH := NewTicketHandler(d.Tickets)
	tickets := api.Group("/tickets", requireAuth)
	tickets.POST("", middleware.RequireRole(model.RoleCustomer), ticketH.create)
	tickets.GET("", ticketH.list)
	tickets.GET("/:id", ticketH.get)
	tickets.POST("/:id/messages", ticketH.addMessage)
	tickets.PATCH("/:id", ticketH.update) // staff; customers may only close their own

	draftH := NewDraftHandler(d.Drafts)
	tickets.GET("/:id/ai-draft", staffOnly, draftH.latest)
	tickets.POST("/:id/ai-draft/approve", staffOnly, draftH.approve)
	tickets.POST("/:id/ai-draft/reject", staffOnly, draftH.reject)
	tickets.POST("/:id/triage", staffOnly, draftH.retriage)

	kbH := NewKBHandler(d.KB)
	kb := api.Group("/kb", requireAuth, staffOnly) // staff read, admin write
	kb.GET("", kbH.list)
	kb.GET("/:id", kbH.get)
	kb.POST("", adminOnly, kbH.create)
	kb.PUT("/:id", adminOnly, kbH.update)
	kb.DELETE("/:id", adminOnly, kbH.delete)

	adminH := NewAdminHandler(d.Users, d.Stats)
	admin := api.Group("/admin", requireAuth, adminOnly)
	admin.GET("/users", adminH.listUsers)
	admin.PATCH("/users/:id/role", adminH.changeRole)
	admin.GET("/stats", adminH.getStats)

	return r
}
