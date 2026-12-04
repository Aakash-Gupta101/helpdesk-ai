package handler

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestTicketAccessByRole(t *testing.T) {
	app := newTestApp(t)
	_, aliceTok := app.user("alice@example.com", model.RoleCustomer)
	_, bobTok := app.user("bob@example.com", model.RoleCustomer)
	_, staffTok := app.user("staff@example.com", model.RoleStaff)
	_, adminTok := app.user("admin@example.com", model.RoleAdmin)

	// Only customers raise tickets.
	expectStatus(t, app.do(http.MethodPost, "/api/v1/tickets", staffTok, map[string]string{"subject": "Help", "body": "x"}), http.StatusForbidden)
	expectStatus(t, app.do(http.MethodPost, "/api/v1/tickets", "", map[string]string{"subject": "Help", "body": "x"}), http.StatusUnauthorized)
	expectStatus(t, app.do(http.MethodPost, "/api/v1/tickets", aliceTok, map[string]string{"subject": "", "body": ""}), http.StatusBadRequest)

	rec := app.do(http.MethodPost, "/api/v1/tickets", aliceTok, map[string]string{
		"subject": "Password reset email never arrives", "body": "I asked twice, nothing came.",
	})
	expectStatus(t, rec, http.StatusCreated)
	ticket := decode[map[string]any](t, rec)
	path := fmt.Sprintf("/api/v1/tickets/%v", ticket["id"])
	if _, leaked := ticket["triage_status"]; leaked {
		t.Error("customer create response includes triage_status")
	}

	// Staff add an internal note and a public reply.
	expectStatus(t, app.do(http.MethodPost, path+"/messages", staffTok, map[string]any{"body": "SECRET-NOTE check mail logs", "internal": true}), http.StatusCreated)
	expectStatus(t, app.do(http.MethodPost, path+"/messages", adminTok, map[string]any{"body": "Please check your spam folder."}), http.StatusCreated)
	expectStatus(t, app.do(http.MethodPost, path+"/messages", aliceTok, map[string]any{"body": "x", "internal": true}), http.StatusForbidden)

	tests := []struct {
		name       string
		token      string
		want       int
		seesSecret bool
	}{
		{"owner", aliceTok, http.StatusOK, false},
		{"other customer gets 404, not 403", bobTok, http.StatusNotFound, false},
		{"staff", staffTok, http.StatusOK, true},
		{"admin", adminTok, http.StatusOK, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := app.do(http.MethodGet, path, tt.token, nil)
			expectStatus(t, rec, tt.want)
			body := rec.Body.String()
			if got := strings.Contains(body, "SECRET-NOTE"); got != tt.seesSecret {
				t.Errorf("sees internal note = %v, want %v", got, tt.seesSecret)
			}
			if tt.want == http.StatusOK && !tt.seesSecret && strings.Contains(body, `"internal"`) {
				t.Error("customer response has an internal field")
			}
		})
	}

	// The status flow through HTTP: staff reply → waiting_customer; customer reply → open.
	staffView := decode[map[string]any](t, app.do(http.MethodGet, path, staffTok, nil))
	if staffView["status"] != "waiting_customer" {
		t.Errorf("status after staff reply = %v", staffView["status"])
	}
	expectStatus(t, app.do(http.MethodPost, path+"/messages", aliceTok, map[string]any{"body": "Not in spam either."}), http.StatusCreated)
	if v := decode[map[string]any](t, app.do(http.MethodGet, path, staffTok, nil)); v["status"] != "open" {
		t.Errorf("status after customer reply = %v", v["status"])
	}
}

func TestTicketPatchAndList(t *testing.T) {
	app := newTestApp(t)
	_, aliceTok := app.user("alice@example.com", model.RoleCustomer)
	staff, staffTok := app.user("staff@example.com", model.RoleStaff)

	var path string
	for i := range 3 {
		rec := app.do(http.MethodPost, "/api/v1/tickets", aliceTok, map[string]string{"subject": fmt.Sprintf("Ticket %d", i), "body": "body"})
		expectStatus(t, rec, http.StatusCreated)
		path = fmt.Sprintf("/api/v1/tickets/%v", decode[map[string]any](t, rec)["id"])
	}

	expectStatus(t, app.do(http.MethodPatch, path, staffTok, map[string]any{}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPatch, path, staffTok, map[string]any{"status": "open"}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPatch, path, staffTok, map[string]any{"priority": "critical"}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPatch, path, aliceTok, map[string]any{"priority": "high"}), http.StatusForbidden)

	rec := app.do(http.MethodPatch, path, staffTok, map[string]any{"status": "in_progress", "priority": "high", "category": "account", "assignee_id": staff.ID})
	expectStatus(t, rec, http.StatusOK)
	if got := decode[model.Ticket](t, rec); got.Priority != model.PriorityHigh || got.AssigneeID == nil {
		t.Errorf("patch result = %+v", got)
	}

	// Staff queue filters.
	page := decode[map[string]any](t, app.do(http.MethodGet, "/api/v1/tickets?priority=high&assignee=me", staffTok, nil))
	if page["total"].(float64) != 1 {
		t.Errorf("filtered total = %v, want 1", page["total"])
	}
	page = decode[map[string]any](t, app.do(http.MethodGet, "/api/v1/tickets?page=2&limit=2", staffTok, nil))
	if len(page["items"].([]any)) != 1 || page["total"].(float64) != 3 {
		t.Errorf("page 2 = %v", page)
	}
	expectStatus(t, app.do(http.MethodGet, "/api/v1/tickets?limit=500", staffTok, nil), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodGet, "/api/v1/tickets?status=lost", staffTok, nil), http.StatusBadRequest)

	// Customer list uses the customer shape.
	rec = app.do(http.MethodGet, "/api/v1/tickets", aliceTok, nil)
	expectStatus(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "assignee_id") {
		t.Error("customer list leaks assignee_id")
	}

	// Customer closes; then replies and changes are refused.
	expectStatus(t, app.do(http.MethodPatch, path, aliceTok, map[string]any{"status": "closed"}), http.StatusOK)
	expectStatus(t, app.do(http.MethodPost, path+"/messages", aliceTok, map[string]any{"body": "wait"}), http.StatusConflict)
	expectStatus(t, app.do(http.MethodPatch, path, staffTok, map[string]any{"status": "in_progress"}), http.StatusConflict)

	expectStatus(t, app.do(http.MethodGet, "/api/v1/tickets/abc", staffTok, nil), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodGet, "/api/v1/tickets/9999", staffTok, nil), http.StatusNotFound)
}
