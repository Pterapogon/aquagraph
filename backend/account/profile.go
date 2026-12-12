package account

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrSession     = errors.New("valid session required")
	ErrDisplayName = errors.New("invalid display name")
)

type ProfileRepository interface {
	DisplayName(ctx context.Context, digest [32]byte) (string, error)
	UpdateDisplayName(ctx context.Context, digest [32]byte, name string) error
}

type Profile struct {
	Accounts ProfileRepository
}

func (p Profile) Read(ctx context.Context, token string) (string, error) {
	digest, ok := sessionDigest(token)
	if !ok {
		return "", ErrSession
	}
	return p.Accounts.DisplayName(ctx, digest)
}

func (p Profile) Update(ctx context.Context, token, name string) error {
	digest, ok := sessionDigest(token)
	if !ok {
		return ErrSession
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 50 || strings.ContainsFunc(name, unicode.IsControl) {
		return ErrDisplayName
	}
	return p.Accounts.UpdateDisplayName(ctx, digest, name)
}
