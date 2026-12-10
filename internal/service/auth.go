package service

import (
	"context"
	"errors"
	"strings"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

type AuthService struct {
	store  *repository.Store
	tokens *TokenManager
}

func NewAuthService(store *repository.Store, tokens *TokenManager) *AuthService {
	return &AuthService{store: store, tokens: tokens}
}

type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"` // seconds until the access token expires
}

// Register always creates a customer. Only an admin can promote someone later.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*model.User, error) {
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		Name:         strings.TrimSpace(in.Name),
		Email:        normalizeEmail(in.Email),
		PasswordHash: hash,
		Role:         model.RoleCustomer,
	}
	if err := s.store.Users.Create(ctx, user); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return user, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*TokenPair, error) {
	user, err := s.store.Users.GetByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, model.ErrNotFound) {
		return nil, ErrInvalidCredentials // same error as a wrong password: don't reveal which emails exist
	}
	if err != nil {
		return nil, err
	}
	if !checkPassword(user.PasswordHash, password) {
		return nil, ErrInvalidCredentials
	}
	return s.issuePair(ctx, s.store, user)
}

// Refresh swaps a refresh token for a new pair. The old token is deleted,
// so if it was stolen and used, the real user's next refresh fails and
// the theft shows up (rotation).
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (*TokenPair, error) {
	var pair *TokenPair
	err := s.store.Tx(ctx, func(tx *repository.Store) error {
		old, err := tx.Tokens.Consume(ctx, hashToken(refreshToken))
		if errors.Is(err, model.ErrNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		if s.tokens.now().After(old.ExpiresAt) {
			return ErrInvalidToken
		}
		// Load the user again: their role may have changed since the last login.
		user, err := tx.Users.GetByID(ctx, old.UserID)
		if err != nil {
			return err
		}
		pair, err = s.issuePair(ctx, tx, user)
		return err
	})
	if err != nil {
		return nil, err
	}
	return pair, nil
}

// Logout deletes the refresh token. Logging out twice is not an error.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	return s.store.Tokens.DeleteByHash(ctx, hashToken(refreshToken))
}

func (s *AuthService) issuePair(ctx context.Context, store *repository.Store, user *model.User) (*TokenPair, error) {
	access, err := s.tokens.issueAccess(user)
	if err != nil {
		return nil, err
	}
	plain, hash, err := newRefreshToken()
	if err != nil {
		return nil, err
	}
	err = store.Tokens.Create(ctx, &model.RefreshToken{
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: s.tokens.now().Add(RefreshTokenTTL),
	})
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:  access,
		RefreshToken: plain,
		TokenType:    "Bearer",
		ExpiresIn:    int(AccessTokenTTL.Seconds()),
	}, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
