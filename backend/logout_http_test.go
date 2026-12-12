package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Pterapogon/aquagraph/backend/account"
)

type logoutTestStore struct {
	deleted [][32]byte
	err     error
}

func (s *logoutTestStore) DeleteSession(_ context.Context, digest [32]byte) error {
	s.deleted = append(s.deleted, digest)
	return s.err
}

func TestLogout(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	store := &logoutTestStore{}
	handler := http.NewCrossOriginProtection().Handler(logoutHandler(account.Logout{Sessions: store}))
	send := func(value, origin string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodDelete, "https://aquagraph.jp/api/sessions/current", nil)
		if value != "" {
			request.AddCookie(newSessionCookie(value))
		}
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := send(token, "https://other.example"); response.Code != 403 || len(store.deleted) != 0 {
		t.Fatal("cross-origin logout should be rejected")
	}
	for _, value := range []string{token, "", "malformed"} {
		response := send(value, "")
		cookies := response.Result().Cookies()
		if response.Code != 204 || len(cookies) != 1 {
			t.Fatalf("expected status 204 with one expired cookie, got %d", response.Code)
		}
		cookie := cookies[0]
		if cookie.Name != sessionCookieName || cookie.Value != "" || cookie.MaxAge != -1 ||
			!cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" {
			t.Fatal("expected expiration of the protected session cookie")
		}
	}
	if len(store.deleted) != 1 || store.deleted[0] != sha256.Sum256([]byte(token)) {
		t.Fatal("expected only the valid session digest to be deleted")
	}
	store.err = errors.New("database unavailable")
	if response := send(token, ""); response.Code != 503 || response.Header().Get("Set-Cookie") != "" {
		t.Fatal("should retain cookie when revocation fails so the user can retry")
	}
}
