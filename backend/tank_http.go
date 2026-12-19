package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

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

func tankListHandler(list func(context.Context, [32]byte) ([]tank.ListEntry, error)) http.HandlerFunc {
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
		tanks, err := list(r.Context(), digest)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case err != nil:
			http.Error(w, "tank list unavailable", http.StatusServiceUnavailable)
		default:
			type listResponse struct {
				tank.ListEntry
				ElapsedDays int64 `json:"elapsedDays"`
			}
			entries := make([]listResponse, 0, len(tanks))
			now := time.Now()
			for _, entry := range tanks {
				days, err := tank.ElapsedDays(entry.StartedOn, now)
				if err != nil {
					http.Error(w, "tank list unavailable", http.StatusServiceUnavailable)
					return
				}
				entries = append(entries, listResponse{entry, days})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(entries)
		}
	}
}

func tankDetailHandler(find func(context.Context, [32]byte, int64) (tank.Detail, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, id, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}

		detail, err := find(r.Context(), digest, id)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
			return
		case err != nil:
			http.Error(w, "tank detail unavailable", http.StatusServiceUnavailable)
			return
		}

		elapsedDays, err := tank.ElapsedDays(detail.StartedOn, time.Now())
		if err != nil {
			http.Error(w, "tank detail unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			tank.Detail
			ElapsedDays int64 `json:"elapsedDays"`
		}{detail, elapsedDays})
	}
}

func tankEditHandler(editing tank.Editing) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, id, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		var input tank.Draft
		if !readJSON(w, r, &input) {
			return
		}
		err := editing.Update(r.Context(), digest, id, input)
		switch {
		case errors.Is(err, tank.ErrInvalid):
			http.Error(w, "invalid tank", http.StatusBadRequest)
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "tank update unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func tankOwnerTarget(w http.ResponseWriter, r *http.Request) ([32]byte, int64, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		http.Error(w, "valid session required", http.StatusUnauthorized)
		return [32]byte{}, 0, false
	}
	digest, ok := account.SessionDigest(cookie.Value)
	if !ok {
		http.Error(w, "valid session required", http.StatusUnauthorized)
		return [32]byte{}, 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("tankId"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return [32]byte{}, 0, false
	}
	return digest, id, true
}

func tankVisibilityHandler(change tank.VisibilityChange) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, id, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		var input struct {
			Visibility string `json:"visibility"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		err := change.Update(r.Context(), digest, id, input.Visibility)
		switch {
		case errors.Is(err, tank.ErrInvalid):
			http.Error(w, "invalid visibility", http.StatusBadRequest)
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "visibility update unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func tankDeleteHandler(deleter tank.OwnDeleter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, id, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		err := deleter.DeleteOwned(r.Context(), digest, id)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "tank deletion unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
