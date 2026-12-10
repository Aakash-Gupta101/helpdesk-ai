package service

import (
	"context"
	"os"
	"sync"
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
	u := &model.User{Name: "Test " + string(role), Email: email, PasswordHash: password1Hash(t), Role: role}
	if err := store.Users.Create(context.Background(), u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

// bcrypt is slow on purpose (even more under -race), so the hash of
// "password1" is computed once and shared by every test user.
var password1Hash = func() func(t *testing.T) string {
	var once sync.Once
	var hash string
	var err error
	return func(t *testing.T) string {
		t.Helper()
		once.Do(func() { hash, err = HashPassword("password1") })
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
}()

// fakeQueue stands in for the triage pool.
type fakeQueue struct {
	ids  []uint
	full bool
}

func (q *fakeQueue) Enqueue(id uint) bool {
	if q.full {
		return false
	}
	q.ids = append(q.ids, id)
	return true
}
