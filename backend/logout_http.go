package main

import (
	"net/http"
	"time"

	"github.com/Pterapogon/aquagraph/backend/account"
)

func logoutHandler(logout account.Logout) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			if err := logout.Revoke(r.Context(), cookie.Value); err != nil {
				http.Error(w, "logout unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		cookie := newSessionCookie("")
		cookie.Expires = time.Unix(0, 0).UTC()
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		w.WriteHeader(http.StatusNoContent)
	}
}
