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
		http.SetCookie(w, &http.Cookie{
			Name: "__Host-aquagraph_session", Value: session.Token, Path: "/",
			Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
			Expires: session.ExpiresAt, MaxAge: int(account.SessionLifetime / time.Second),
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
