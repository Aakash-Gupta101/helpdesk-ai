package handler

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestKBAccessByRole(t *testing.T) {
	app := newTestApp(t)
	_, adminTok := app.user("admin@example.com", model.RoleAdmin)
	_, staffTok := app.user("staff@example.com", model.RoleStaff)
	_, custTok := app.user("cust@example.com", model.RoleCustomer)
	article := map[string]string{"title": "Refund policy", "body": "Annual plans can be refunded within 14 days."}

	// Write: admin only.
	expectStatus(t, app.do(http.MethodPost, "/api/v1/kb", staffTok, article), http.StatusForbidden)
	expectStatus(t, app.do(http.MethodPost, "/api/v1/kb", custTok, article), http.StatusForbidden)
	rec := app.do(http.MethodPost, "/api/v1/kb", adminTok, article)
	expectStatus(t, rec, http.StatusCreated)
	path := fmt.Sprintf("/api/v1/kb/%v", decode[map[string]any](t, rec)["id"])

	// Read: staff and admin, not customers.
	expectStatus(t, app.do(http.MethodGet, "/api/v1/kb", custTok, nil), http.StatusForbidden)
	expectStatus(t, app.do(http.MethodGet, path, staffTok, nil), http.StatusOK)
	list := decode[[]model.KBArticle](t, app.do(http.MethodGet, "/api/v1/kb?search=refunded", staffTok, nil))
	if len(list) != 1 {
		t.Errorf("search returned %d articles, want 1", len(list))
	}
	if all := decode[[]model.KBArticle](t, app.do(http.MethodGet, "/api/v1/kb", staffTok, nil)); len(all) != 1 {
		t.Errorf("list returned %d articles", len(all))
	}

	expectStatus(t, app.do(http.MethodPut, path, staffTok, article), http.StatusForbidden)
	rec = app.do(http.MethodPut, path, adminTok, map[string]string{"title": "Refunds", "body": "Updated."})
	expectStatus(t, rec, http.StatusOK)
	if decode[model.KBArticle](t, rec).Title != "Refunds" {
		t.Error("update did not change the title")
	}
	expectStatus(t, app.do(http.MethodPut, path, adminTok, map[string]string{"title": "x"}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPut, "/api/v1/kb/9999", adminTok, article), http.StatusNotFound)

	expectStatus(t, app.do(http.MethodDelete, path, staffTok, nil), http.StatusForbidden)
	expectStatus(t, app.do(http.MethodDelete, path, adminTok, nil), http.StatusNoContent)
	expectStatus(t, app.do(http.MethodGet, path, staffTok, nil), http.StatusNotFound)
	expectStatus(t, app.do(http.MethodDelete, "/api/v1/kb/abc", adminTok, nil), http.StatusBadRequest)
}
