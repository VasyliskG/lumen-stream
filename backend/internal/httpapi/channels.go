package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
)

type channelBody struct {
	ID              uuid.UUID `json:"id"`
	Handle          string    `json:"handle"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	SubscriberCount int64     `json:"subscriberCount"`
	IsSubscribed    bool      `json:"isSubscribed"`
}

type channelInput struct {
	Handle      string `json:"handle"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (s *server) createChannel(w http.ResponseWriter, r *http.Request) {
	var in channelInput
	if !readJSON(w, r, &in) {
		return
	}
	created, err := s.Channels.Create(r.Context(), currentUser(r.Context()).ID, channel.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, channelBody(created))
}

func (s *server) getChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok {
		return
	}
	var viewer *uuid.UUID
	if user := currentUser(r.Context()); user.ID != uuid.Nil {
		viewer = &user.ID
	}
	found, err := s.Channels.Get(r.Context(), id, viewer)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, channelBody(found))
}

func (s *server) updateChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok {
		return
	}
	var in channelInput
	if !readJSON(w, r, &in) {
		return
	}
	updated, err := s.Channels.Update(r.Context(), currentUser(r.Context()).ID, id, channel.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, channelBody(updated))
}
