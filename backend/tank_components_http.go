package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

func componentAdditionHandler(addition tank.ComponentAddition) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		var draft tank.ComponentDraft
		if !readJSON(w, r, &draft) {
			return
		}
		id, err := addition.Add(r.Context(), digest, tankID, draft)
		switch {
		case errors.Is(err, tank.ErrInvalidComponent):
			http.Error(w, "invalid tank component", http.StatusBadRequest)
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "component addition unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(struct {
				ID int64 `json:"id,string"`
			}{id})
		}
	}
}

func ownComponentsHandler(reader tank.OwnComponentsReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		items, err := reader.ListOwnedComponents(r.Context(), digest, tankID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "component list unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(items)
		}
	}
}
