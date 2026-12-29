package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

type adminUserBody struct {
	userBody
	IsBlocked bool      `json:"isBlocked"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *server) newAdminUserBody(u identity.User) adminUserBody {
	return adminUserBody{userBody: s.newUserBody(u), IsBlocked: u.IsBlocked, CreatedAt: u.CreatedAt}
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if !isText(search) || utf8.RuneCountInString(search) > maxSearchLength {
		writeError(w, http.StatusBadRequest, "q must be text of at most 200 characters")
		return
	}
	users, next, err := s.Identity.ListUsers(r.Context(), identity.UserFilter{Search: search, Before: before, Limit: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(users, next, s.newAdminUserBody))
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "userId")
	if !ok {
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
		s.fail(w, r, validation.Field("roles", "must not be empty"))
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
	writeJSON(w, http.StatusOK, s.newAdminUserBody(user))
}

func (s *server) createCategory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug   string `json:"slug"`
		Name   string `json:"name"`
		NameEn string `json:"nameEn"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	category, err := s.Catalog.CreateCategory(r.Context(), currentUser(r.Context()).ID, in.Slug, in.Name, in.NameEn)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, categoryBody(category))
}

func (s *server) renameCategory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("categoryId"), 10, 16)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var in struct {
		Name   string `json:"name"`
		NameEn string `json:"nameEn"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	category, err := s.Catalog.RenameCategory(r.Context(), currentUser(r.Context()).ID, int16(id), in.Name, in.NameEn)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, categoryBody(category))
}

type auditEntryBody struct {
	ID         int64           `json:"id"`
	ActorID    *uuid.UUID      `json:"actorId"`
	ActorName  *string         `json:"actorName"`
	Action     string          `json:"action"`
	TargetType string          `json:"targetType"`
	TargetID   string          `json:"targetId"`
	TargetName *string         `json:"targetName"`
	Details    json.RawMessage `json:"details"`
	CreatedAt  time.Time       `json:"createdAt"`
}

func (s *server) listAuditLog(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	entries, next, err := s.Audit.List(r.Context(), before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(entries, next, func(e audit.Entry) auditEntryBody { return auditEntryBody(e) }))
}
