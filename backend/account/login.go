package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrCredentials = errors.New("invalid credentials")

const SessionLifetime = 24 * time.Hour

type LoginRepository interface {
	Credentials(ctx context.Context, email string) (uint64, string, error)
	CreateSession(ctx context.Context, accountID uint64, digest [32]byte, expiresAt time.Time) error
}

type Login struct {
	Accounts       LoginRepository
	VerifyPassword func(password, encoded string) bool
}

type Session struct {
	Token     string
	ExpiresAt time.Time
}

func (l Login) Authenticate(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) == 0 || len(email) > 254 || len(password) == 0 || len(password) > 1024 {
		return Session{}, ErrCredentials
	}
	id, hash, err := l.Accounts.Credentials(ctx, email)
	if err != nil && !errors.Is(err, ErrCredentials) {
		return Session{}, err
	}
	if !l.VerifyPassword(password, hash) || err != nil {
		return Session{}, ErrCredentials
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Session{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	digest := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(SessionLifetime)
	if err := l.Accounts.CreateSession(ctx, id, digest, expiresAt); err != nil {
		return Session{}, err
	}
	return Session{Token: token, ExpiresAt: expiresAt}, nil
}
