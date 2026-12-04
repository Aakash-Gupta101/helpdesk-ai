package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func init() { gin.SetMode(gin.TestMode) }

func serve(r *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequestIDAndAccessLog(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	r := gin.New()
	r.Use(RequestID(zap.New(core)), AccessLog())
	r.GET("/x/:id", func(c *gin.Context) {
		LoggerFrom(c).Info("inside handler")
		c.Status(http.StatusTeapot)
	})

	rec := serve(r, httptest.NewRequest(http.MethodGet, "/x/5", nil))
	id := rec.Header().Get("X-Request-ID")
	if len(id) != 16 {
		t.Fatalf("generated request id = %q", id)
	}
	entries := logs.All()
	if len(entries) != 2 {
		t.Fatalf("got %d log lines, want 2", len(entries))
	}
	for _, e := range entries {
		if e.ContextMap()["request_id"] != id {
			t.Errorf("log line %q has request_id %v, want %s", e.Message, e.ContextMap()["request_id"], id)
		}
	}
	access := entries[1].ContextMap()
	if access["path"] != "/x/:id" || access["status"] != int64(http.StatusTeapot) || access["method"] != "GET" {
		t.Errorf("access log = %v", access)
	}

	// A safe client ID is kept; an unsafe one is replaced.
	req := httptest.NewRequest(http.MethodGet, "/x/1", nil)
	req.Header.Set("X-Request-ID", "client-abc.123")
	if got := serve(r, req).Header().Get("X-Request-ID"); got != "client-abc.123" {
		t.Errorf("safe id replaced: %q", got)
	}
	req.Header.Set("X-Request-ID", "bad id\nwith newline")
	if got := serve(r, req).Header().Get("X-Request-ID"); strings.Contains(got, " ") || len(got) != 16 {
		t.Errorf("unsafe id kept: %q", got)
	}
}

func TestRecoveryReturnsErrorShape(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	r := gin.New()
	r.Use(RequestID(zap.New(core)), Recovery())
	r.GET("/boom", func(*gin.Context) { panic("boom") })

	rec := serve(r, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal_error"`) {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Error("panic message leaked to the client")
	}
	if logs.FilterMessage("panic").Len() != 1 {
		t.Error("panic was not logged")
	}
}

func TestSecurityHeadersAndBodyLimit(t *testing.T) {
	r := gin.New()
	r.Use(SecurityHeaders(), BodyLimit(10))
	r.POST("/", func(c *gin.Context) {
		var v map[string]any
		if err := c.ShouldBindJSON(&v); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	rec := serve(r, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":"this body is too long"}`)))
	for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy", "Referrer-Policy", "Strict-Transport-Security"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: status %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	r := gin.New()
	r.Use(CORS([]string{"http://localhost:3000"}))
	r.PATCH("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, "/x", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "PATCH")
		return serve(r, req)
	}
	ok := preflight("http://localhost:3000")
	if ok.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" ||
		ok.Header().Get("Access-Control-Allow-Credentials") != "true" ||
		!strings.Contains(ok.Header().Get("Access-Control-Allow-Methods"), "PATCH") {
		t.Errorf("allowed origin preflight headers = %v", ok.Header())
	}
	if bad := preflight("http://evil.example"); bad.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("unknown origin was allowed")
	}
}

func TestRateLimit(t *testing.T) {
	l := NewRateLimiter(5)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	r := gin.New()
	r.Use(l.Middleware())
	r.POST("/login", func(c *gin.Context) { c.Status(http.StatusOK) })
	hit := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = ip + ":1234"
		return serve(r, req)
	}

	for i := range 5 {
		if rec := hit("10.0.0.1"); rec.Code != http.StatusOK {
			t.Fatalf("request %d: status %d", i+1, rec.Code)
		}
	}
	rec := hit("10.0.0.1")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "rate_limited") {
		t.Errorf("6th request: %d %s", rec.Code, rec.Body)
	}
	if hit("10.0.0.2").Code != http.StatusOK {
		t.Error("another IP was limited too")
	}

	now = now.Add(12 * time.Second) // 5 per minute refills one token every 12s
	if hit("10.0.0.1").Code != http.StatusOK {
		t.Error("token did not refill")
	}

	now = now.Add(time.Hour) // idle clients are forgotten
	hit("10.0.0.3")
	if _, kept := l.visitors["10.0.0.1"]; kept {
		t.Error("idle visitor was not removed")
	}
}

type fakeTokens struct{}

func (fakeTokens) ParseAccess(token string) (model.Actor, error) {
	if token == "staff-token" {
		return model.Actor{UserID: 7, Role: model.RoleStaff}, nil
	}
	return model.Actor{}, errors.New("bad token")
}

func TestRequireAuthAndRole(t *testing.T) {
	r := gin.New()
	r.GET("/staff", RequireAuth(fakeTokens{}), RequireRole(model.RoleStaff, model.RoleAdmin), func(c *gin.Context) {
		c.String(http.StatusOK, "user %d", ActorFrom(c).UserID)
	})
	r.GET("/admin", RequireAuth(fakeTokens{}), RequireRole(model.RoleAdmin), func(c *gin.Context) { c.Status(http.StatusOK) })

	tests := []struct {
		name, path, header string
		want               int
	}{
		{"no header", "/staff", "", http.StatusUnauthorized},
		{"not bearer", "/staff", "Basic abc", http.StatusUnauthorized},
		{"empty bearer", "/staff", "Bearer ", http.StatusUnauthorized},
		{"invalid token", "/staff", "Bearer nope", http.StatusUnauthorized},
		{"staff allowed", "/staff", "Bearer staff-token", http.StatusOK},
		{"staff on admin route", "/admin", "Bearer staff-token", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := serve(r, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusOK && rec.Body.String() != "user 7" {
				t.Errorf("actor not set: %q", rec.Body)
			}
		})
	}
	if LoggerFrom(&gin.Context{}) == nil {
		t.Error("LoggerFrom should never return nil")
	}
}
