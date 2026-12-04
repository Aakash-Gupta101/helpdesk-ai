package service

import (
	"context"
	"os"
	"testing"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/testdb"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m))
}

const testSecret = "test-secret-that-is-at-least-32-characters"

func newStore(t *testing.T) *repository.Store {
	t.Helper()
	return repository.NewStore(testdb.Open(t))
}

// createUser inserts a user straight into the database with password "password1".
func createUser(t *testing.T, store *repository.Store, email string, role model.Role) *model.User {
	t.Helper()
	hash, err := HashPassword("password1")
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{Name: "Test " + string(role), Email: email, PasswordHash: hash, Role: role}
	if err := store.Users.Create(context.Background(), u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}
