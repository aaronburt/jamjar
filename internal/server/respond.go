package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxRequestBodyBytes = 64 * 1024

type errorDetail struct {
	Code              string `json:"code"`
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

func (s *server) writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.logger.ErrorContext(r.Context(), "write response failed", "error", err)
	}
}

func (s *server) writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	s.writeJSON(w, r, status, errorResponse{Error: errorDetail{Code: code, Message: message}})
}

func (s *server) writeInternalError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.ErrorContext(r.Context(), "request failed", "error", err, "method", r.Method, "path", r.URL.Path)
	s.writeError(w, r, http.StatusInternalServerError, "internal_error", "Something went wrong on the server.")
}

func (s *server) readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	return s.readJSONUpTo(w, r, into, maxRequestBodyBytes)
}

func (s *server) readJSONUpTo(w http.ResponseWriter, r *http.Request, into any, most int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, most))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "The request body is not the JSON this address expects.")
		return false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "The request body must hold exactly one JSON value.")
		return false
	}
	return true
}
