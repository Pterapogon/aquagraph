package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/go-sql-driver/mysql"
)

type accountStore struct {
	db *sql.DB
}

func (s accountStore) Create(ctx context.Context, email, passwordHash string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO accounts (email, password_hash) VALUES (?, ?)", email, passwordHash)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return account.ErrDuplicate
	}
	return err
}

func hashPassword(password string) (string, error) {
	const iterations = 600000
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	if err != nil {
		return "", err
	}
	encoding := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}
