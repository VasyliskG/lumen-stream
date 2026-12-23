package httpapi

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

type adminUserBody struct {
	userBody
	IsBlocked bool      `json:"isBlocked"`
	CreatedAt time.Time `json:"createdAt"`
}

func newAdminUserBody(u identity.User) adminUserBody {
	return adminUserBody{userBody: newUserBody(u), IsBlocked: u.IsBlocked, CreatedAt: u.CreatedAt}
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	limit, err := pageSize(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	filter := identity.UserFilter{Search: strings.TrimSpace(r.URL.Query().Get("q")), Limit: limit}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		if filter.Before, err = decodeUserCursor(cursor); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	users, next, err := s.Identity.ListUsers(r.Context(), filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := struct {
		Items      []adminUserBody `json:"items"`
		NextCursor *string         `json:"nextCursor"`
	}{Items: make([]adminUserBody, 0, len(users))}
	for _, u := range users {
		body.Items = append(body.Items, newAdminUserBody(u))
	}
	if next != nil {
		cursor := encodeUserCursor(*next)
		body.NextCursor = &cursor
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "userId must be a UUID")
		return
	}
	var in struct {
		Roles     *[]identity.Role `json:"roles"`
		IsBlocked *bool            `json:"isBlocked"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	update := identity.UserUpdate{IsBlocked: in.IsBlocked}
	switch {
	case in.Roles == nil && in.IsBlocked == nil:
		writeError(w, http.StatusBadRequest, "nothing to change")
		return
	case in.Roles != nil && len(*in.Roles) == 0:
		s.fail(w, r, &identity.ValidationError{Fields: map[string]string{"roles": "must not be empty"}})
		return
	case in.Roles != nil:
		update.Roles = *in.Roles
	}
	actor := currentUser(r.Context()).ID
	user, err := s.Identity.UpdateUser(r.Context(), &actor, id, update)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newAdminUserBody(user))
}

func pageSize(r *http.Request) (int32, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultPageSize, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 || n > maxPageSize {
		return 0, errors.New("limit must be between 1 and 100")
	}
	return int32(n), nil
}

func encodeUserCursor(p identity.UserPosition) string {
	raw := strconv.FormatInt(p.CreatedAt.UnixMicro(), 10) + "." + p.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeUserCursor(cursor string) (*identity.UserPosition, error) {
	errCursor := errors.New("cursor is not valid")
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, errCursor
	}
	micros, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return nil, errCursor
	}
	n, err := strconv.ParseInt(micros, 10, 64)
	if err != nil {
		return nil, errCursor
	}
	userID, err := uuid.Parse(id)
	if err != nil {
		return nil, errCursor
	}
	return &identity.UserPosition{CreatedAt: time.UnixMicro(n), ID: userID}, nil
}
