package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

type moderationClientBody struct {
	ID                uuid.UUID `json:"id"`
	Name              string    `json:"name"`
	RequestsPerMinute int32     `json:"requestsPerMinute"`
	IsActive          bool      `json:"isActive"`
	CreatedAt         time.Time `json:"createdAt"`
}

func newModerationClientBody(c moderation.ServiceClient) moderationClientBody {
	return moderationClientBody{
		ID: c.ID, Name: c.Name, RequestsPerMinute: c.RequestsPerMinute, IsActive: c.IsActive, CreatedAt: c.CreatedAt,
	}
}

type moderationKeyBody struct {
	ID        uuid.UUID          `json:"id"`
	Prefix    string             `json:"prefix"`
	Scopes    []moderation.Scope `json:"scopes"`
	CreatedAt time.Time          `json:"createdAt"`
	RevokedAt *time.Time         `json:"revokedAt"`
	IsOwn     bool               `json:"isOwn"`
}

type newModerationKeyBody struct {
	moderationKeyBody
	Key string `json:"key"`
}

func (s *server) listModerationClients(w http.ResponseWriter, r *http.Request) {
	clients, err := s.Clients.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]moderationClientBody, 0, len(clients))
	for _, c := range clients {
		body = append(body, newModerationClientBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createModerationClient(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readModerationClient(w, r)
	if !ok {
		return
	}
	created, err := s.Clients.Create(r.Context(), currentUser(r.Context()).ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newModerationClientBody(created))
}

func (s *server) updateModerationClient(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	in, ok := s.readModerationClient(w, r)
	if !ok {
		return
	}
	updated, err := s.Clients.Update(r.Context(), currentUser(r.Context()).ID, id, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newModerationClientBody(updated))
}

// readModerationClient reads the client from the body. The moderation service
// checks the values. When it returns false, the error response is already written.
func (s *server) readModerationClient(w http.ResponseWriter, r *http.Request) (moderation.ServiceClientInput, bool) {
	var in struct {
		Name              string `json:"name"`
		RequestsPerMinute int32  `json:"requestsPerMinute"`
		IsActive          *bool  `json:"isActive"`
	}
	if !readJSON(w, r, &in) {
		return moderation.ServiceClientInput{}, false
	}
	if in.IsActive == nil { // a missing value must not disable the client
		s.fail(w, r, validation.Field("isActive", "is required"))
		return moderation.ServiceClientInput{}, false
	}
	return moderation.ServiceClientInput{Name: in.Name, RequestsPerMinute: in.RequestsPerMinute, IsActive: *in.IsActive}, true
}

func (s *server) listModerationKeys(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	keys, err := s.Clients.Keys(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]moderationKeyBody, 0, len(keys))
	for _, k := range keys {
		body = append(body, moderationKeyBody(k))
	}
	writeJSON(w, http.StatusOK, body)
}

// createModerationKey is the only answer with a full key. Like every answer it
// has "Cache-Control: no-store".
func (s *server) createModerationKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	var in struct {
		Scopes []moderation.Scope `json:"scopes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Scopes) == 0 {
		s.fail(w, r, validation.Field("scopes", "must not be empty"))
		return
	}
	key, secret, err := s.Clients.CreateKey(r.Context(), currentUser(r.Context()).ID, id, in.Scopes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newModerationKeyBody{moderationKeyBody: moderationKeyBody(key), Key: secret})
}

func (s *server) revokeModerationKey(w http.ResponseWriter, r *http.Request) {
	clientID, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	keyID, ok := pathID(w, r, "keyId")
	if !ok {
		return
	}
	if err := s.Clients.RevokeKey(r.Context(), currentUser(r.Context()).ID, clientID, keyID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
