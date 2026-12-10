package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/testdb"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(testdb.Run(m))
}

// fakeQueue stands in for the triage pool: it records queued IDs and never runs the AI.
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

// testApp is the full HTTP API on a real test database.
type testApp struct {
	t      *testing.T
	router *gin.Engine
	store  *repository.Store
	queue  *fakeQueue
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	store := repository.NewStore(testdb.Open(t))
	tokens := service.NewTokenManager("test-secret-that-is-at-least-32-characters")
	users := service.NewUserService(store)
	queue := &fakeQueue{}
	router := NewRouter(Deps{
		Log:     zap.NewNop(),
		DB:      store,
		Tokens:  tokens,
		Auth:    service.NewAuthService(store, tokens),
		Users:   users,
		Tickets: service.NewTicketService(store, queue),
		KB:      service.NewKBService(store),
		Drafts:  service.NewDraftService(store, queue),
		Stats:   service.NewStatsService(store),

		CORSOrigins:         []string{"http://localhost:3000"},
		RateLimitPerMin:     10000, // tests send many requests from one IP
		AuthRateLimitPerMin: 10000,
	})
	return &testApp{t: t, router: router, store: store, queue: queue}
}

// do sends a request; body is encoded as JSON when not nil.
func (a *testApp) do(method, path, token string, body any) *httptest.ResponseRecorder {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			a.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// user creates an account with password "password1" and returns it with an access token.
func (a *testApp) user(email string, role model.Role) (*model.User, string) {
	a.t.Helper()
	u := &model.User{Name: "Test " + string(role), Email: email, PasswordHash: password1Hash(a.t), Role: role}
	if err := a.store.Users.Create(context.Background(), u); err != nil {
		a.t.Fatal(err)
	}
	rec := a.do(http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": "password1"})
	if rec.Code != http.StatusOK {
		a.t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body)
	}
	return u, decode[service.TokenPair](a.t, rec).AccessToken
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body)
	}
}

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details"`
}

// bcrypt is slow on purpose (even more under -race), so the hash of
// "password1" is computed once and shared by every test user.
var password1Hash = func() func(t *testing.T) string {
	var once sync.Once
	var hash string
	var err error
	return func(t *testing.T) string {
		t.Helper()
		once.Do(func() { hash, err = service.HashPassword("password1") })
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
}()
