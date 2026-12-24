package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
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
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	users, next, err := s.Identity.ListUsers(r.Context(), identity.UserFilter{Search: search, Before: before, Limit: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(users, next, newAdminUserBody))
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
	writeJSON(w, http.StatusOK, newAdminUserBody(user))
}
