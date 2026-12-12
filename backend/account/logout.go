package account

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
)

type LogoutRepository interface {
	DeleteSession(ctx context.Context, digest [32]byte) error
}

type Logout struct {
	Sessions LogoutRepository
}

func (l Logout) Revoke(ctx context.Context, token string) error {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return nil
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
		return nil
	}
	return l.Sessions.DeleteSession(ctx, sha256.Sum256([]byte(token)))
}
