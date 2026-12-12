package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/Pterapogon/aquagraph/backend/account"
)

func loginHandler(login account.Login) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		input, ok := readCredentials(w, r)
		if !ok {
			return
		}
		session, err := login.Authenticate(r.Context(), input.Email, input.Password)
		if errors.Is(err, account.ErrCredentials) {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "login unavailable", http.StatusServiceUnavailable)
			return
		}
		cookie := newSessionCookie(session.Token)
		cookie.Expires = session.ExpiresAt
		cookie.MaxAge = int(account.SessionLifetime / time.Second)
		http.SetCookie(w, cookie)
		w.WriteHeader(http.StatusNoContent)
	}
}

const sessionCookieName = "__Host-aquagraph_session"

func newSessionCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name: sessionCookieName, Value: value, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}
