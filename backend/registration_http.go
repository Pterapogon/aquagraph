package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/Pterapogon/aquagraph/backend/account"
)

func registrationHandler(registration account.Registration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		input, ok := readCredentials(w, r)
		if !ok {
			return
		}
		err := registration.Register(r.Context(), input.Email, input.Password)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusCreated)
		case errors.Is(err, account.ErrEmail), errors.Is(err, account.ErrPassword):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, account.ErrDuplicate):
			http.Error(w, "account already exists", http.StatusConflict)
		default:
			http.Error(w, "registration unavailable", http.StatusServiceUnavailable)
		}
	}
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var input credentials
	ok := readJSON(w, r, &input)
	return input, ok
}

func readJSON(w http.ResponseWriter, r *http.Request, input any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return false
	}
	return true
}
