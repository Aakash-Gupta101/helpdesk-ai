package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestChangeRole(t *testing.T) {
	store := newStore(t)
	users := NewUserService(store)
	admin := createUser(t, store, "admin@example.com", model.RoleAdmin)
	cust := createUser(t, store, "cust@example.com", model.RoleCustomer)
	actor := model.Actor{UserID: admin.ID, Role: model.RoleAdmin}
	ctx := context.Background()

	updated, err := users.ChangeRole(ctx, actor, cust.ID, model.RoleStaff)
	if err != nil {
		t.Fatalf("change role: %v", err)
	}
	if updated.Role != model.RoleStaff {
		t.Errorf("role = %q, want staff", updated.Role)
	}

	var verr *ValidationError
	if _, err := users.ChangeRole(ctx, actor, admin.ID, model.RoleCustomer); !errors.As(err, &verr) {
		t.Errorf("own role: err = %v, want ValidationError", err)
	}
	if _, err := users.ChangeRole(ctx, actor, 9999, model.RoleStaff); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("unknown user: err = %v, want ErrNotFound", err)
	}

	list, err := users.List(ctx)
	if err != nil || len(list) != 2 {
		t.Errorf("list = %d users, %v; want 2", len(list), err)
	}
}
