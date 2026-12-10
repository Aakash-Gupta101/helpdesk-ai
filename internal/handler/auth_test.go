package handler

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

func TestRegisterAlwaysCreatesCustomer(t *testing.T) {
	app := newTestApp(t)

	// A client trying to make itself admin: the extra "role" field is ignored.
	rec := app.do(http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name": "Mallory", "email": "mallory@example.com", "password": "password1", "role": "admin",
	})
	expectStatus(t, rec, http.StatusCreated)
	user := decode[map[string]any](t, rec)
	if user["role"] != "customer" {
		t.Errorf("role = %v, want customer", user["role"])
	}
	if _, leaked := user["password_hash"]; leaked || strings.Contains(rec.Body.String(), "$2a$") {
		t.Error("password hash returned in JSON")
	}

	rec = app.do(http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name": "Mallory", "email": "MALLORY@example.com", "password": "password1",
	})
	expectStatus(t, rec, http.StatusConflict)
}

func TestRegisterValidation(t *testing.T) {
	app := newTestApp(t)
	rec := app.do(http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name": "A", "email": "not-an-email", "password": "short",
	})
	expectStatus(t, rec, http.StatusBadRequest)
	body := decode[errorBody](t, rec)
	if body.Code != "validation_error" {
		t.Errorf("code = %q, want validation_error", body.Code)
	}
	for _, field := range []string{"name", "email", "password"} {
		if body.Details[field] == "" {
			t.Errorf("details missing %q: %v", field, body.Details)
		}
	}
}

func TestLoginRefreshLogout(t *testing.T) {
	app := newTestApp(t)
	app.user("cust@example.com", model.RoleCustomer)

	rec := app.do(http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": "cust@example.com", "password": "wrong"})
	expectStatus(t, rec, http.StatusUnauthorized)

	rec = app.do(http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": "cust@example.com", "password": "password1"})
	expectStatus(t, rec, http.StatusOK)
	pair := decode[service.TokenPair](t, rec)

	rec = app.do(http.MethodGet, "/api/v1/auth/me", pair.AccessToken, nil)
	expectStatus(t, rec, http.StatusOK)
	if me := decode[model.User](t, rec); me.Email != "cust@example.com" {
		t.Errorf("me = %q", me.Email)
	}

	rec = app.do(http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken})
	expectStatus(t, rec, http.StatusOK)
	next := decode[service.TokenPair](t, rec)

	// Rotation: the first refresh token is now dead.
	rec = app.do(http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken})
	expectStatus(t, rec, http.StatusUnauthorized)

	rec = app.do(http.MethodPost, "/api/v1/auth/logout", "", map[string]string{"refresh_token": next.RefreshToken})
	expectStatus(t, rec, http.StatusNoContent)
	rec = app.do(http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refresh_token": next.RefreshToken})
	expectStatus(t, rec, http.StatusUnauthorized)
}

func TestMeNeedsToken(t *testing.T) {
	app := newTestApp(t)
	expectStatus(t, app.do(http.MethodGet, "/api/v1/auth/me", "", nil), http.StatusUnauthorized)
	expectStatus(t, app.do(http.MethodGet, "/api/v1/auth/me", "garbage", nil), http.StatusUnauthorized)
}

func TestHealthzAndUnknownRoute(t *testing.T) {
	app := newTestApp(t)
	expectStatus(t, app.do(http.MethodGet, "/healthz", "", nil), http.StatusOK)
	rec := app.do(http.MethodGet, "/nope", "", nil)
	expectStatus(t, rec, http.StatusNotFound)
	if decode[errorBody](t, rec).Code != "not_found" {
		t.Error("unknown route does not use the error shape")
	}
}
