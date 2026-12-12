package main

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Pterapogon/aquagraph/backend/account"
)

type loginTestStore struct {
	passwordHash string
	accountID    uint64
	digest       [32]byte
	expiresAt    time.Time
}

func (s *loginTestStore) Credentials(_ context.Context, email string) (uint64, string, error) {
	if email != "test@example.com" {
		return 0, "", account.ErrCredentials
	}
	return 1, s.passwordHash, nil
}

func (s *loginTestStore) CreateSession(_ context.Context, id uint64, digest [32]byte, expiresAt time.Time) error {
	s.accountID, s.digest, s.expiresAt = id, digest, expiresAt
	return nil
}

func TestLoginHandler(t *testing.T) {
	hash, err := hashPassword("a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	store := &loginTestStore{passwordHash: hash}
	handler := loginHandler(account.Login{Accounts: store, VerifyPassword: verifyPassword})
	send := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "https://aquagraph.jp/api/sessions", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	badPassword := send(`{"email":"test@example.com","password":"wrong-password"}`)
	unknown := send(`{"email":"missing@example.com","password":"a-long-password"}`)
	if badPassword.Code != 401 || unknown.Code != 401 || badPassword.Body.String() != unknown.Body.String() ||
		badPassword.Header().Get("Set-Cookie") != "" || unknown.Header().Get("Set-Cookie") != "" || store.accountID != 0 {
		t.Fatal("invalid credentials must fail without issuing a session")
	}
	response := send(`{"email":" Test@Example.com ","password":"a-long-password"}`)
	cookies := response.Result().Cookies()
	if response.Code != 204 || len(cookies) != 1 {
		t.Fatalf("expected one session cookie, got status %d", response.Code)
	}
	cookie := cookies[0]
	if cookie.Name != "__Host-aquagraph_session" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" || cookie.MaxAge != 86400 {
		t.Fatal("unexpected cookie security attributes")
	}
	if store.accountID != 1 || cookie.Value == "" || store.digest != sha256.Sum256([]byte(cookie.Value)) ||
		!store.expiresAt.Truncate(time.Second).Equal(cookie.Expires) {
		t.Fatal("stored session does not match the issued cookie")
	}
}
