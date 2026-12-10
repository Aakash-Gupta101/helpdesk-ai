package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestRegister(t *testing.T) {
	store := newStore(t)
	auth := NewAuthService(store, NewTokenManager(testSecret))
	ctx := context.Background()

	user, err := auth.Register(ctx, RegisterInput{Name: " Asha ", Email: " Asha@Example.COM ", Password: "password1"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if user.Role != model.RoleCustomer {
		t.Errorf("role = %q, want customer", user.Role)
	}
	if user.Email != "asha@example.com" || user.Name != "Asha" {
		t.Errorf("got email %q name %q, want trimmed lowercase email and trimmed name", user.Email, user.Name)
	}
	if user.PasswordHash == "password1" {
		t.Error("password stored in plain text")
	}

	_, err = auth.Register(ctx, RegisterInput{Name: "Other", Email: "ASHA@example.com", Password: "password2"})
	if !errors.Is(err, ErrEmailTaken) {
		t.Errorf("duplicate email: err = %v, want ErrEmailTaken", err)
	}
}

func TestLogin(t *testing.T) {
	store := newStore(t)
	tokens := NewTokenManager(testSecret)
	auth := NewAuthService(store, tokens)
	user := createUser(t, store, "staff@example.com", model.RoleStaff)

	tests := []struct {
		name     string
		email    string
		password string
		wantErr  error
	}{
		{"correct", "staff@example.com", "password1", nil},
		{"email in any case", "STAFF@example.com", "password1", nil},
		{"wrong password", "staff@example.com", "nope", ErrInvalidCredentials},
		{"unknown email", "ghost@example.com", "password1", ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pair, err := auth.Login(context.Background(), tt.email, tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			actor, err := tokens.ParseAccess(pair.AccessToken)
			if err != nil {
				t.Fatalf("parse access token: %v", err)
			}
			if actor.UserID != user.ID || actor.Role != model.RoleStaff {
				t.Errorf("actor = %+v, want user %d staff", actor, user.ID)
			}
			if pair.RefreshToken == "" || pair.ExpiresIn != 900 {
				t.Errorf("pair = %+v, want refresh token and expires_in 900", pair)
			}
		})
	}
}

func TestRefreshRotation(t *testing.T) {
	store := newStore(t)
	auth := NewAuthService(store, NewTokenManager(testSecret))
	createUser(t, store, "cust@example.com", model.RoleCustomer)
	ctx := context.Background()

	first, err := auth.Login(ctx, "cust@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Error("refresh returned the same refresh token")
	}
	// The old token was used once, so it must not work again.
	if _, err := auth.Refresh(ctx, first.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("reused token: err = %v, want ErrInvalidToken", err)
	}
	if _, err := auth.Refresh(ctx, "made-up-token"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("unknown token: err = %v, want ErrInvalidToken", err)
	}

	// Logout deletes the current token.
	if err := auth.Logout(ctx, second.RefreshToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := auth.Refresh(ctx, second.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("after logout: err = %v, want ErrInvalidToken", err)
	}
}

func TestRefreshExpired(t *testing.T) {
	store := newStore(t)
	tokens := NewTokenManager(testSecret)
	auth := NewAuthService(store, tokens)
	createUser(t, store, "cust@example.com", model.RoleCustomer)

	pair, err := auth.Login(context.Background(), "cust@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	tokens.now = func() time.Time { return time.Now().Add(RefreshTokenTTL + time.Hour) }
	if _, err := auth.Refresh(context.Background(), pair.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("err = %v, want ErrInvalidToken", err)
	}
}

func TestRefreshPicksUpNewRole(t *testing.T) {
	store := newStore(t)
	tokens := NewTokenManager(testSecret)
	auth := NewAuthService(store, tokens)
	user := createUser(t, store, "cust@example.com", model.RoleCustomer)
	ctx := context.Background()

	pair, err := auth.Login(ctx, "cust@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Users.UpdateRole(ctx, user.ID, model.RoleStaff); err != nil {
		t.Fatal(err)
	}
	next, err := auth.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	actor, _ := tokens.ParseAccess(next.AccessToken)
	if actor.Role != model.RoleStaff {
		t.Errorf("role after refresh = %q, want staff", actor.Role)
	}
}

func TestParseAccessRejectsBadTokens(t *testing.T) {
	tokens := NewTokenManager(testSecret)
	user := &model.User{ID: 7, Role: model.RoleAdmin}
	good, err := tokens.issueAccess(user)
	if err != nil {
		t.Fatal(err)
	}

	otherKey, _ := NewTokenManager("a-different-secret-of-32-characters!!").issueAccess(user)
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "7", "role": "admin", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	expired := NewTokenManager(testSecret)
	expired.now = func() time.Time { return time.Now().Add(-time.Hour) }
	old, _ := expired.issueAccess(user)

	tests := []struct {
		name  string
		token string
		ok    bool
	}{
		{"valid", good, true},
		{"signed with another key", otherKey, false},
		{"alg none", unsigned, false},
		{"expired", old, false},
		{"garbage", "not-a-jwt", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actor, err := tokens.ParseAccess(tt.token)
			if tt.ok && (err != nil || actor.UserID != 7 || actor.Role != model.RoleAdmin) {
				t.Errorf("got %+v, %v; want user 7 admin", actor, err)
			}
			if !tt.ok && !errors.Is(err, ErrInvalidToken) {
				t.Errorf("err = %v, want ErrInvalidToken", err)
			}
		})
	}
}
