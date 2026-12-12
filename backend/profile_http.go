package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Pterapogon/aquagraph/backend/account"
)

func profileHandler(profile account.Profile) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			profileError(w, account.ErrSession)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			name, err := profile.Read(r.Context(), cookie.Value)
			if err != nil {
				profileError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				DisplayName string `json:"displayName"`
			}{name})
			return
		}
		var input struct {
			DisplayName string `json:"displayName"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if err := profile.Update(r.Context(), cookie.Value, input.DisplayName); err != nil {
			profileError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func profileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrSession):
		http.Error(w, "valid session required", http.StatusUnauthorized)
	case errors.Is(err, account.ErrDisplayName):
		http.Error(w, "invalid display name", http.StatusBadRequest)
	default:
		http.Error(w, "profile unavailable", http.StatusServiceUnavailable)
	}
}
