package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/complaint"
	"github.com/VasyliskG/lumen-stream/backend/internal/history"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const maxBodyBytes = 1 << 20

type errorBody struct {
	Error string `json:"error"`
	// Code tells apart the reasons that share a status.
	Code   string            `json:"code,omitempty"`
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
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, http.StatusBadRequest, "Content-Type must be application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "request body is not valid JSON for this operation")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON value")
		return false
	}
	return true
}

// Statuses of the errors that the services return on purpose.
var errorStatuses = []struct {
	err    error
	status int
}{
	{identity.ErrInvalidCredentials, http.StatusUnauthorized},
	{identity.ErrNoSession, http.StatusUnauthorized},
	{identity.ErrBlocked, http.StatusForbidden},
	{identity.ErrUserNotFound, http.StatusNotFound},
	{identity.ErrSessionNotFound, http.StatusNotFound},
	{identity.ErrNoMail, http.StatusNotFound},
	{letter.ErrLink, http.StatusNotFound},
	{identity.ErrEmailTaken, http.StatusConflict},
	{identity.ErrLastAdmin, http.StatusConflict},
	{catalog.ErrCategoryNotFound, http.StatusNotFound},
	{channel.ErrNotFound, http.StatusNotFound},
	{channel.ErrExists, http.StatusConflict},
	{video.ErrNoChannel, http.StatusForbidden},
	{video.ErrNotFound, http.StatusNotFound},
	{video.ErrUploadClosed, http.StatusConflict},
	{video.ErrUploadNotReady, http.StatusConflict},
	{video.ErrUploadFailed, http.StatusConflict},
	{social.ErrChannelNotFound, http.StatusNotFound},
	{social.ErrOwnChannel, http.StatusForbidden},
	{comment.ErrNotFound, http.StatusNotFound},
	{complaint.ErrNotFound, http.StatusNotFound},
	{complaint.ErrOwnContent, http.StatusForbidden},
	{complaint.ErrNotRejected, http.StatusConflict},
	{complaint.ErrAppealExists, http.StatusConflict},
	{history.ErrNotFound, http.StatusNotFound},
	{moderation.ErrCheckNotFound, http.StatusNotFound},
	{moderation.ErrNotInQueue, http.StatusConflict},
	{moderation.ErrRuleNotFound, http.StatusNotFound},
	{moderation.ErrRuleConflict, http.StatusConflict},
	{moderation.ErrUnavailable, http.StatusBadGateway},
	{moderation.ErrClientNotFound, http.StatusNotFound},
	{moderation.ErrKeyNotFound, http.StatusNotFound},
	{notification.ErrTooManyStreams, http.StatusTooManyRequests},
	{notification.ErrStopped, http.StatusServiceUnavailable},
	{post.ErrNotFound, http.StatusNotFound},
	{post.ErrNoChannel, http.StatusForbidden},
	{post.ErrHidden, http.StatusConflict},
	{post.ErrVoted, http.StatusConflict},
	{playlist.ErrNotFound, http.StatusNotFound},
	{playlist.ErrTooMany, http.StatusConflict},
	{playlist.ErrFull, http.StatusConflict},
	{playlist.ErrChanged, http.StatusConflict},
	{stats.ErrNotFound, http.StatusNotFound},
	{subtitle.ErrNotFound, http.StatusNotFound},
	{subtitle.ErrChanged, http.StatusConflict},
	{page.ErrCursor, http.StatusBadRequest},
}

// Errors about a value that must be unique.
var takenFields = []struct {
	err   error
	field string
}{
	{channel.ErrHandleTaken, "handle"},
	{catalog.ErrSlugTaken, "slug"},
	{moderation.ErrNameTaken, "name"},
}

// Errors that share a status, but need different actions of the user.
var errorCodes = []struct {
	err    error
	status int
	code   string
}{
	{identity.ErrEmailNotConfirmed, http.StatusForbidden, "email_not_confirmed"},
	{post.ErrNotUploaded, http.StatusConflict, "image_not_uploaded"},
	{post.ErrPollPublished, http.StatusConflict, "poll_published"},
	{moderation.ErrNotConnected, http.StatusBadGateway, "not_connected"},
	{moderation.ErrWrongKey, http.StatusBadGateway, "wrong_key"},
	{moderation.ErrNoAdminScope, http.StatusBadGateway, "no_admin_scope"},
	{moderation.ErrOwnKey, http.StatusConflict, "own_key"},
	{moderation.ErrOwnLimit, http.StatusConflict, "own_limit"},
	{moderation.ErrInvolved, http.StatusForbidden, "other_moderator"},
}

// fail maps service errors to responses. Unknown errors are logged and hidden
// from the client.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *validation.Error
	if errors.As(err, &invalid) {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: invalid.Error(), Fields: invalid.Fields})
		return
	}
	for _, taken := range takenFields {
		if errors.Is(err, taken.err) {
			writeJSON(w, http.StatusConflict, errorBody{Error: err.Error(), Fields: map[string]string{taken.field: "is taken"}})
			return
		}
	}
	for _, known := range errorCodes {
		if errors.Is(err, known.err) {
			writeJSON(w, known.status, errorBody{Error: err.Error(), Code: known.code})
			return
		}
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

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// readPage reads the cursor and the page size. When it returns false, the error
// response is already written.
func readPage(w http.ResponseWriter, r *http.Request) (before *page.Position, limit int32, ok bool) {
	limit = defaultPageSize
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n < 1 || n > maxPageSize {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return nil, 0, false
		}
		limit = int32(n)
	}
	before, err := page.Parse(r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, 0, false
	}
	return before, limit, true
}

type pageBody[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func newPageBody[T, B any](items []T, next *page.Position, body func(T) B) pageBody[B] {
	p := pageBody[B]{Items: make([]B, 0, len(items))}
	for _, item := range items {
		p.Items = append(p.Items, body(item))
	}
	if next != nil {
		cursor := next.Cursor()
		p.NextCursor = &cursor
	}
	return p
}
