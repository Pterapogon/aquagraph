package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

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

const passwordIterations = 600000

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", err
	}
	encoding := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", passwordIterations, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

func (s accountStore) Credentials(ctx context.Context, email string) (uint64, string, error) {
	var id uint64
	var hash string
	err := s.db.QueryRowContext(ctx, "SELECT id, password_hash FROM accounts WHERE email = ?", email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", account.ErrCredentials
	}
	return id, hash, err
}

func (s accountStore) CreateSession(ctx context.Context, accountID uint64, digest [32]byte, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO account_sessions (account_id, token_digest, expires_at) VALUES (?, ?, ?)", accountID, digest[:], expiresAt)
	return err
}

func verifyPassword(password, encoded string) bool {
	if encoded == "" {
		// Match the work done for an existing account, even for an unknown email.
		_, _ = pbkdf2.Key(sha256.New, password, make([]byte, 16), passwordIterations, 32)
		return false
	}
	fields := strings.Split(encoded, "$")
	if len(fields) != 4 || fields[0] != "pbkdf2-sha256" || fields[1] != fmt.Sprint(passwordIterations) {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(fields[2])
	want, keyErr := base64.RawStdEncoding.DecodeString(fields[3])
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func (s accountStore) DeleteSession(ctx context.Context, digest [32]byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM account_sessions WHERE token_digest = ?", digest[:])
	return err
}

func (s accountStore) DisplayName(ctx context.Context, digest [32]byte) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `
		SELECT accounts.display_name
		FROM accounts JOIN account_sessions ON accounts.id = account_sessions.account_id
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, digest[:]).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", account.ErrSession
	}
	return name, err
}

func (s accountStore) UpdateDisplayName(ctx context.Context, digest [32]byte, name string) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE accounts JOIN account_sessions ON accounts.id = account_sessions.account_id
		SET accounts.display_name = ?
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, name, digest[:])
	if err != nil {
		return err
	}
	matched, err := result.RowsAffected()
	if err == nil && matched == 0 {
		return account.ErrSession
	}
	return err
}
