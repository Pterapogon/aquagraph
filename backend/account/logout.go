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
	digest, ok := SessionDigest(token)
	if !ok {
		return nil
	}
	return l.Sessions.DeleteSession(ctx, digest)
}

func SessionDigest(token string) ([32]byte, bool) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return [32]byte{}, false
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(token)), true
}
