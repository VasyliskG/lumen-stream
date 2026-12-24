package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (s *server) likeVideo(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, s.Social.Like)
}

func (s *server) unlikeVideo(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, s.Social.Unlike)
}

func (s *server) changeLike(w http.ResponseWriter, r *http.Request, change func(context.Context, video.Viewer, uuid.UUID) error) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	if err := change(r.Context(), currentViewer(r), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) subscribe(w http.ResponseWriter, r *http.Request) {
	s.changeSubscription(w, r, s.Social.Subscribe)
}

func (s *server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	s.changeSubscription(w, r, s.Social.Unsubscribe)
}

func (s *server) changeSubscription(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, userID, channelID uuid.UUID) error) {
	id, ok := pathID(w, r, "channelId")
	if !ok {
		return
	}
	if err := change(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	channels, next, err := s.Social.Subscriptions(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(channels, next, func(c social.Channel) channelRefBody {
		return channelRefBody(c)
	}))
}
