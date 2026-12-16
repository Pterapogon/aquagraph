package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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

func tankComponentsHandler(list func(context.Context, [32]byte, int64) ([]tank.Component, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		items, err := list(r.Context(), digest, tankID)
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

func componentEditHandler(editing tank.ComponentEditing) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		componentID, err := strconv.ParseInt(r.PathValue("componentId"), 10, 64)
		if err != nil || componentID < 1 {
			http.NotFound(w, r)
			return
		}
		var input tank.ComponentDraft
		if !readJSON(w, r, &input) {
			return
		}
		err = editing.Update(r.Context(), digest, tankID, componentID, input)
		switch {
		case errors.Is(err, tank.ErrInvalidComponent):
			http.Error(w, "invalid tank component", http.StatusBadRequest)
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "component update unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func componentDeleteHandler(deleter tank.OwnComponentDeleter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		componentID, err := strconv.ParseInt(r.PathValue("componentId"), 10, 64)
		if err != nil || componentID < 1 {
			http.NotFound(w, r)
			return
		}
		err = deleter.DeleteOwnedComponent(r.Context(), digest, tankID, componentID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "component removal unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func ownComponentHistoryHandler(reader tank.OwnComponentHistoryReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		history, err := reader.ListOwnedComponentChanges(r.Context(), digest, tankID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "component history unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(history)
		}
	}
}
