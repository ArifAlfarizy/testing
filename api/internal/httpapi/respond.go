package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

// errorBody is the uniform error format: {"error":{"code":"...","message":"..."}}.
type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: apiError{Code: code, Message: message}})
}

func internalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi masalah di server. Coba lagi sebentar lagi.")
}

// decode reads exactly one JSON object into dst, rejecting unknown fields,
// trailing data and bodies over the configured limit. It writes the error
// response itself and returns false on failure.
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Kirim data sebagai JSON (Content-Type: application/json).")
			return false
		}
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &maxErr):
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "Data yang dikirim terlalu besar.")
		case errors.Is(err, io.EOF):
			writeError(w, http.StatusBadRequest, "invalid_json", "Data kosong. Kirim objek JSON.")
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			writeError(w, http.StatusBadRequest, "invalid_json", "Format JSON tidak valid.")
		case errors.As(err, &typeErr):
			writeError(w, http.StatusBadRequest, "invalid_json", "Kolom "+typeErr.Field+" memiliki tipe yang salah.")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			writeError(w, http.StatusBadRequest, "unknown_field", "Kolom "+strings.TrimPrefix(err.Error(), "json: unknown field ")+" tidak dikenal.")
		default:
			writeError(w, http.StatusBadRequest, "invalid_json", "Format JSON tidak valid.")
		}
		return false
	}
	if dec.More() {
		writeError(w, http.StatusBadRequest, "invalid_json", "Kirim hanya satu objek JSON.")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "Data yang dikirim terlalu besar.")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "Kirim hanya satu objek JSON.")
		return false
	}
	return true
}
