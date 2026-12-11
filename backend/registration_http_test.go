package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pterapogon/aquagraph/backend/account"
)

type memoryAccounts map[string]string

func (m memoryAccounts) Create(_ context.Context, email, hash string) error {
	if _, exists := m[email]; exists {
		return account.ErrDuplicate
	}
	m[email] = hash
	return nil
}

func TestRegistration(t *testing.T) {
	accounts := memoryAccounts{}
	handler := http.NewCrossOriginProtection().Handler(registrationHandler(account.Registration{
		Accounts: accounts, HashPassword: hashPassword,
	}))
	for _, test := range []struct {
		body, origin string
		status       int
	}{
		{`{"email":" Test@example.com ","password":"twelve-plus-characters"}`, "https://aquagraph.jp", 201},
		{`{"email":"test@EXAMPLE.COM","password":"twelve-plus-characters"}`, "", 409},
		{`{"email":"not-an-email","password":"twelve-plus-characters"}`, "", 400},
		{`{"email":"other@example.com","password":"short"}`, "", 400},
		{`{"email":"other@example.com","password":"twelve-plus-characters"} {}`, "", 400},
		{`{"email":"other@example.com","password":"twelve-plus-characters"}`, "https://example.org", 403},
	} {
		request := httptest.NewRequest(http.MethodPost, "https://aquagraph.jp/api/accounts", strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		if test.origin != "" {
			request.Header.Set("Origin", test.origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Errorf("status = %d, want %d", response.Code, test.status)
		}
	}
	if len(accounts) != 1 || !strings.HasPrefix(accounts["test@example.com"], "pbkdf2-sha256$600000$") {
		t.Fatal("expected one account with a normalized email and a password hash")
	}
}
