package account

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	ErrEmail     = errors.New("invalid email")
	ErrPassword  = errors.New("invalid password")
	ErrDuplicate = errors.New("account already exists")
)

type Repository interface {
	Create(ctx context.Context, email, passwordHash string) error
}

type Registration struct {
	Accounts     Repository
	HashPassword func(string) (string, error)
}

func (r Registration) Register(ctx context.Context, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return ErrEmail
	}
	if utf8.RuneCountInString(password) < 12 || len(password) > 1024 {
		return ErrPassword
	}
	hash, err := r.HashPassword(password)
	if err != nil {
		return err
	}
	return r.Accounts.Create(ctx, email, hash)
}
