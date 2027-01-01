package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Likes and their removal share one limit per user. Clicking without a pause through
// the pages of videos makes about 90 a minute.
var likeLimit = ratelimit.Rule{Name: "like", Max: 120, Window: time.Minute}

func (s *server) likeVideo(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, "videoId", s.Social.Like)
}

func (s *server) unlikeVideo(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, "videoId", s.Social.Unlike)
}

func (s *server) likePost(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, "postId", s.Social.LikePost)
}

func (s *server) unlikePost(w http.ResponseWriter, r *http.Request) {
	s.changeLike(w, r, "postId", s.Social.UnlikePost)
}

func (s *server) changeLike(
	w http.ResponseWriter, r *http.Request, name string, change func(context.Context, video.Viewer, uuid.UUID) error,
) {
	id, ok := pathID(w, r, name)
	if !ok || !s.allow(w, r, likeLimit, currentUser(r.Context()).ID.String()) {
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
