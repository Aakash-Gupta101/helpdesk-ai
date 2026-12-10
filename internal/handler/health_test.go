package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

type downDB struct{}

func (downDB) Ping(context.Context) error { return errors.New("connection refused") }

func TestReadyz(t *testing.T) {
	app := newTestApp(t)
	rec := app.do(http.MethodGet, "/readyz", "", nil)
	expectStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"ready"`) {
		t.Errorf("body = %s", rec.Body)
	}

	// The same router with a database that does not answer.
	r := NewRouter(Deps{Log: zap.NewNop(), DB: downDB{}, RateLimitPerMin: 100, AuthRateLimitPerMin: 5, CORSOrigins: []string{"http://localhost:3000"}})
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "db unavailable") {
		t.Errorf("down db: %d %s", rec.Code, rec.Body)
	}
	// healthz only says the process is alive, even with the database down.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("healthz with db down = %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	app := newTestApp(t)
	app.user("cust@example.com", model.RoleCustomer)
	r := NewRouter(Deps{Log: zap.NewNop(), DB: app.store, Auth: nil, RateLimitPerMin: 100, AuthRateLimitPerMin: 5, CORSOrigins: []string{"http://localhost:3000"}})

	codes := []int{}
	for range 6 {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	// The first 5 reach the handler (400: empty body); the 6th is limited.
	if codes[4] != http.StatusBadRequest || codes[5] != http.StatusTooManyRequests {
		t.Errorf("status codes = %v, want 5 × 400 then 429", codes)
	}
}
