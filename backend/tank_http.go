package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

func tankRegistrationHandler(registration tank.Registration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		}
		digest, ok := account.SessionDigest(cookie.Value)
		if !ok {
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		}

		var input tank.Draft
		if !readJSON(w, r, &input) {
			return
		}
		id, err := registration.Register(r.Context(), digest, input)
		switch {
		case errors.Is(err, tank.ErrInvalid):
			http.Error(w, "invalid tank", http.StatusBadRequest)
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case err != nil:
			http.Error(w, "tank registration unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(struct {
				ID int64 `json:"id,string"`
			}{id})
		}
	}
}

func ownTankListHandler(reader tank.OwnListReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		}
		digest, ok := account.SessionDigest(cookie.Value)
		if !ok {
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		}
		tanks, err := reader.ListOwned(r.Context(), digest)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case err != nil:
			http.Error(w, "tank list unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(tanks)
		}
	}
}
