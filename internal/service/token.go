package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

const (
	AccessTokenTTL  = 15 * time.Minute   // course, lesson 18.4
	RefreshTokenTTL = 7 * 24 * time.Hour // course, lesson 18.4
)

// TokenManager signs and checks access tokens (JWTs).
type TokenManager struct {
	secret []byte
	now    func() time.Time
}

func NewTokenManager(secret string) *TokenManager {
	return &TokenManager{secret: []byte(secret), now: time.Now}
}

type accessClaims struct {
	Role model.Role `json:"role"`
	jwt.RegisteredClaims
}

func (m *TokenManager) issueAccess(user *model.User) (string, error) {
	now := m.now()
	claims := accessClaims{
		Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(uint64(user.ID), 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// ParseAccess checks the signature and expiry and returns who the token belongs to.
func (m *TokenManager) ParseAccess(tokenString string) (model.Actor, error) {
	claims := &accessClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims,
		func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // reject "alg: none" and other tricks
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		return model.Actor{}, ErrInvalidToken
	}
	id, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || id == 0 {
		return model.Actor{}, ErrInvalidToken
	}
	return model.Actor{UserID: uint(id), Role: claims.Role}, nil
}

// newRefreshToken returns a random token for the client and its hash for the database.
// SHA-256 is enough here (not bcrypt): the token is 32 random bytes, so it
// cannot be guessed, and we need a fixed hash to look it up.
func newRefreshToken() (plain, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	return plain, hashToken(plain), nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
