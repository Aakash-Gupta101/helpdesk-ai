package handler

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestAdminEndpointsByRole(t *testing.T) {
	app := newTestApp(t)
	admin, adminTok := app.user("admin@example.com", model.RoleAdmin)
	_, staffTok := app.user("staff@example.com", model.RoleStaff)
	cust, custTok := app.user("cust@example.com", model.RoleCustomer)

	tests := []struct {
		name  string
		token string
		want  int
	}{
		{"admin", adminTok, http.StatusOK},
		{"staff", staffTok, http.StatusForbidden},
		{"customer", custTok, http.StatusForbidden},
		{"no token", "", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectStatus(t, app.do(http.MethodGet, "/api/v1/admin/users", tt.token, nil), tt.want)
		})
	}

	path := fmt.Sprintf("/api/v1/admin/users/%d/role", cust.ID)
	expectStatus(t, app.do(http.MethodPatch, path, staffTok, map[string]string{"role": "admin"}), http.StatusForbidden)

	rec := app.do(http.MethodPatch, path, adminTok, map[string]string{"role": "staff"})
	expectStatus(t, rec, http.StatusOK)
	if decode[model.User](t, rec).Role != model.RoleStaff {
		t.Error("role was not changed")
	}

	expectStatus(t, app.do(http.MethodPatch, path, adminTok, map[string]string{"role": "king"}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPatch, "/api/v1/admin/users/abc/role", adminTok, map[string]string{"role": "staff"}), http.StatusBadRequest)
	expectStatus(t, app.do(http.MethodPatch, "/api/v1/admin/users/9999/role", adminTok, map[string]string{"role": "staff"}), http.StatusNotFound)

	own := fmt.Sprintf("/api/v1/admin/users/%d/role", admin.ID)
	expectStatus(t, app.do(http.MethodPatch, own, adminTok, map[string]string{"role": "customer"}), http.StatusBadRequest)
}
