package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

const (
	maxBodyBytes = 1 << 20
	// Room for the largest check: base64 makes the images a third larger, and
	// every item has a label and JSON around it.
	maxCheckBytes = check.MaxItems * (check.MaxImageBytes*4/3 + 4096)
)

type errorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorBody{Error: message})
}

// readJSON decodes the body into dst. When it returns false, the error
// response is already written.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return readJSONUpTo(w, r, dst, maxBodyBytes)
}

func readJSONUpTo(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, http.StatusBadRequest, "Content-Type must be application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if tooLarge(w, err) {
			return false
		}
		writeError(w, http.StatusBadRequest, "request body is not valid JSON for this operation")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if tooLarge(w, err) {
			return false
		}
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON value")
		return false
	}
	return true
}

// tooLarge answers 413 if err means that the body is over the limit.
func tooLarge(w http.ResponseWriter, err error) bool {
	var maxBytes *http.MaxBytesError
	if !errors.As(err, &maxBytes) {
		return false
	}
	writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
	return true
}

// Statuses of the errors that the services return on purpose.
var errorStatuses = []struct {
	err    error
	status int
}{
	{client.ErrInvalidKey, http.StatusUnauthorized},
	{client.ErrNotFound, http.StatusNotFound},
	{client.ErrKeyNotFound, http.StatusNotFound},
	{client.ErrNameTaken, http.StatusConflict},
	{policy.ErrRuleNotFound, http.StatusNotFound},
	{policy.ErrRuleExists, http.StatusConflict},
	{policy.ErrTooManyRules, http.StatusConflict},
	{check.ErrNotFound, http.StatusNotFound},
	{check.ErrNoDecision, http.StatusConflict},
	{check.ErrDecided, http.StatusConflict},
	{check.ErrUnavailable, http.StatusServiceUnavailable},
}

// fail maps service errors to responses. Unknown errors are logged and hidden
// from the client.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *validation.Error
	if errors.As(err, &invalid) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: invalid.Error(), Fields: invalid.Fields})
		return
	}
	for _, known := range errorStatuses {
		if errors.Is(err, known.err) {
			writeError(w, known.status, err.Error())
			return
		}
	}
	s.Logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

// pathID reads a UUID from the path. Another value cannot belong to anything, so
// the answer is 404. When it returns false, the response is already written.
func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return uuid.UUID{}, false
	}
	return id, true
}
