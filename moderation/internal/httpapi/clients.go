package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

type clientBody struct {
	ID                uuid.UUID `json:"id"`
	Name              string    `json:"name"`
	RequestsPerMinute int32     `json:"requestsPerMinute"`
	IsActive          bool      `json:"isActive"`
	CreatedAt         time.Time `json:"createdAt"`
}

type keyBody struct {
	ID        uuid.UUID      `json:"id"`
	Prefix    string         `json:"prefix"`
	Scopes    []client.Scope `json:"scopes"`
	CreatedAt time.Time      `json:"createdAt"`
	RevokedAt *time.Time     `json:"revokedAt"`
}

type newKeyBody struct {
	keyBody
	Key string `json:"key"`
}

func (s *server) listClients(w http.ResponseWriter, r *http.Request) {
	clients, err := s.Clients.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]clientBody, 0, len(clients))
	for _, c := range clients {
		body = append(body, clientBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createClient(w http.ResponseWriter, r *http.Request) {
	in, ok := s.readClient(w, r)
	if !ok {
		return
	}
	created, err := s.Clients.Create(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, clientBody(created))
}

func (s *server) updateClient(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	in, ok := s.readClient(w, r)
	if !ok {
		return
	}
	updated, err := s.Clients.Update(r.Context(), id, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientBody(updated))
}

// readClient reads the client from the body. When it returns false, the error
// response is already written.
func (s *server) readClient(w http.ResponseWriter, r *http.Request) (client.Input, bool) {
	var in struct {
		Name              string `json:"name"`
		RequestsPerMinute int32  `json:"requestsPerMinute"`
		IsActive          *bool  `json:"isActive"`
	}
	if !readJSON(w, r, &in) {
		return client.Input{}, false
	}
	if in.IsActive == nil { // a missing value must not disable the client
		s.fail(w, r, validation.Field("isActive", "is required"))
		return client.Input{}, false
	}
	return client.Input{Name: in.Name, RequestsPerMinute: in.RequestsPerMinute, IsActive: *in.IsActive}, true
}

func (s *server) listKeys(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	keys, err := s.Clients.Keys(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]keyBody, 0, len(keys))
	for _, k := range keys {
		body = append(body, keyBody(k))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	var in struct {
		Scopes []client.Scope `json:"scopes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	key, secret, err := s.Clients.CreateKey(r.Context(), id, in.Scopes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newKeyBody{keyBody: keyBody(key), Key: secret})
}

func (s *server) revokeKey(w http.ResponseWriter, r *http.Request) {
	clientID, ok := pathID(w, r, "clientId")
	if !ok {
		return
	}
	keyID, ok := pathID(w, r, "keyId")
	if !ok {
		return
	}
	if err := s.Clients.RevokeKey(r.Context(), clientID, keyID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
