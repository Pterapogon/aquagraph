package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/photo"
)

func (s accountStore) avatar(ctx context.Context, digest [32]byte) ([]byte, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx, `
 SELECT avatar FROM accounts JOIN account_sessions ON accounts.id = account_sessions.account_id
 WHERE token_digest = ? AND expires_at > UTC_TIMESTAMP(6)`, digest[:]).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, account.ErrSession
	}
	return data, err
}

func (s accountStore) saveAvatar(ctx context.Context, digest [32]byte, data []byte) error {
	result, err := s.db.ExecContext(ctx, `
 UPDATE accounts JOIN account_sessions ON accounts.id = account_sessions.account_id
 SET avatar = ? WHERE token_digest = ? AND expires_at > UTC_TIMESTAMP(6)`, data, digest[:])
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return account.ErrSession
	}
	return err
}

func avatarHandler(store accountStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			profileError(w, account.ErrSession)
			return
		}
		digest, ok := account.SessionDigest(cookie.Value)
		if !ok {
			profileError(w, account.ErrSession)
			return
		}
		if r.Method != http.MethodPut {
			data, err := store.avatar(r.Context(), digest)
			if err != nil {
				profileError(w, err)
				return
			}
			if len(data) == 0 {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", http.DetectContentType(data))
			w.Write(data)
			return
		}
		if _, err := store.DisplayName(r.Context(), digest); err != nil {
			profileError(w, err)
			return
		}
		image, err := photo.Avatar(r.Body)
		if errors.Is(err, photo.ErrTooLarge) {
			http.Error(w, "photo too large", 413)
			return
		}
		if err != nil {
			http.Error(w, "invalid image", 400)
			return
		}
		if err := store.saveAvatar(r.Context(), digest, image.Data); err != nil {
			profileError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
