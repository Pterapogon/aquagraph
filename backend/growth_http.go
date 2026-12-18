package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/growth"
	"github.com/Pterapogon/aquagraph/backend/photo"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

func growthPostHandler(owner tank.OwnDetailReader, posting growth.Posting) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		if _, err := owner.FindOwned(r.Context(), digest, tankID); err != nil {
			writeGrowthPostError(w, r, err)
			return
		}
		const maxRequestBytes = photo.MaxUploadBytes + 64*1024
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
		if err := r.ParseMultipartForm(maxRequestBytes); err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				writeGrowthPostError(w, r, photo.ErrTooLarge)
			} else {
				writeGrowthPostError(w, r, growth.ErrInvalidRecord)
			}
			return
		}
		defer r.MultipartForm.RemoveAll()
		form := r.MultipartForm
		dates, comments := form.Value["photographedOn"], form.Value["comment"]
		if len(form.File) != 1 || len(form.File["photo"]) != 1 || len(dates) != 1 || len(comments) > 1 ||
			len(form.Value) != 1+len(comments) {
			writeGrowthPostError(w, r, growth.ErrInvalidRecord)
			return
		}
		file, err := form.File["photo"][0].Open()
		if err != nil {
			writeGrowthPostError(w, r, err)
			return
		}
		defer file.Close()
		var comment string
		if len(comments) == 1 {
			comment = comments[0]
		}
		id, err := posting.Post(r.Context(), digest, tankID, dates[0], comment, file)
		if err != nil {
			writeGrowthPostError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(struct {
			ID int64 `json:"id,string"`
		}{id})
	}
}

func writeGrowthPostError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, account.ErrSession):
		http.Error(w, "valid session required", http.StatusUnauthorized)
	case errors.Is(err, tank.ErrNotFound):
		http.NotFound(w, r)
	case errors.Is(err, photo.ErrTooLarge):
		http.Error(w, "photo exceeds 10 MB", http.StatusRequestEntityTooLarge)
	case errors.Is(err, photo.ErrInvalid), errors.Is(err, photo.ErrDimensions), errors.Is(err, growth.ErrInvalidRecord):
		http.Error(w, "invalid growth record or photo", http.StatusBadRequest)
	default:
		http.Error(w, "growth record posting unavailable", http.StatusServiceUnavailable)
	}
}

func growthTimelineHandler(list func(context.Context, [32]byte, int64) ([]growth.Entry, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		entries, err := list(r.Context(), digest, tankID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "growth timeline unavailable", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(entries)
		}
	}
}

func growthDeleteHandler(store growthStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		recordID, err := strconv.ParseInt(r.PathValue("recordId"), 10, 64)
		if err != nil || recordID < 1 {
			http.NotFound(w, r)
			return
		}
		err = store.deleteOwnedRecord(r.Context(), digest, tankID, recordID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "growth record deletion unavailable", http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func growthComparisonHandler(list func(context.Context, [32]byte, int64) ([]growth.Entry, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		firstID, firstErr := strconv.ParseInt(query.Get("before"), 10, 64)
		secondID, secondErr := strconv.ParseInt(query.Get("after"), 10, 64)
		if firstErr != nil || secondErr != nil || firstID < 1 || secondID < 1 || firstID == secondID {
			http.Error(w, "select two different records", http.StatusBadRequest)
			return
		}
		entries, err := list(r.Context(), digest, tankID)
		if err != nil {
			writeGrowthPostError(w, r, err)
			return
		}
		var first, second growth.Entry
		for _, entry := range entries {
			switch entry.ID {
			case firstID:
				first = entry
			case secondID:
				second = entry
			}
		}
		if first.ID == 0 || second.ID == 0 {
			http.NotFound(w, r)
			return
		}
		comparison, err := growth.Compare(first, second)
		if err != nil {
			http.Error(w, "growth comparison unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(comparison)
	}
}
