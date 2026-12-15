package main

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

func growthPhotoHandler(store growthStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		digest, tankID, ok := tankOwnerTarget(w, r)
		if !ok {
			return
		}
		recordID, err := strconv.ParseInt(r.PathValue("recordId"), 10, 64)
		if err != nil || recordID < 1 {
			http.NotFound(w, r)
			return
		}

		ref, err := store.findReadablePhoto(r.Context(), digest, tankID, recordID)
		switch {
		case errors.Is(err, account.ErrSession):
			http.Error(w, "valid session required", http.StatusUnauthorized)
			return
		case errors.Is(err, tank.ErrNotFound):
			http.NotFound(w, r)
			return
		case err != nil:
			http.Error(w, "photo unavailable", http.StatusServiceUnavailable)
			return
		}

		file, err := os.OpenInRoot(store.photoDirectory, ref.key)
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "photo unavailable", http.StatusServiceUnavailable)
			return
		}
		defer file.Close()

		if ref.contentType != "image/png" && ref.contentType != "image/jpeg" {
			http.Error(w, "photo unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", ref.contentType)
		http.ServeContent(w, r, "", time.Time{}, file)
	}
}
