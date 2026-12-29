package httpapi

import (
	"net/http"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// All changes of the recommendations share one limit per user. It is the same as for
// likes, because they are clicked in the same way.
var feedControlLimit = ratelimit.Rule{Name: "feed-control", Max: 120, Window: time.Minute}

type topicsBody struct {
	CategoryIDs []int16 `json:"categoryIds"`
}

func (s *server) getMyCategories(w http.ResponseWriter, r *http.Request) {
	ids, err := s.Recommender.Topics(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, topicsBody{CategoryIDs: append([]int16{}, ids...)})
}

func (s *server) hideVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok || !s.allowFeedControl(w, r) {
		return
	}
	s.finishFeedControl(w, r, s.Recommender.HideVideo(r.Context(), currentViewer(r), currentUser(r.Context()).ID, id))
}

func (s *server) showVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok || !s.allowFeedControl(w, r) {
		return
	}
	s.finishFeedControl(w, r, s.Recommender.ShowVideo(r.Context(), currentUser(r.Context()).ID, id))
}

func (s *server) hideChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok || !s.allowFeedControl(w, r) {
		return
	}
	s.finishFeedControl(w, r, s.Recommender.HideChannel(r.Context(), currentUser(r.Context()).ID, id))
}

func (s *server) showChannel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "channelId")
	if !ok || !s.allowFeedControl(w, r) {
		return
	}
	s.finishFeedControl(w, r, s.Recommender.ShowChannel(r.Context(), currentUser(r.Context()).ID, id))
}

func (s *server) resetFeed(w http.ResponseWriter, r *http.Request) {
	if !s.allowFeedControl(w, r) {
		return
	}
	s.finishFeedControl(w, r, s.Recommender.Reset(r.Context(), currentUser(r.Context()).ID))
}

func (s *server) allowFeedControl(w http.ResponseWriter, r *http.Request) bool {
	return s.allow(w, r, feedControlLimit, currentUser(r.Context()).ID.String())
}

func (s *server) finishFeedControl(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listHiddenVideos(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	cards, next, err := s.Recommender.HiddenVideos(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(cards, next, newVideoCardBody))
}

func (s *server) listHiddenChannels(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	channels, next, err := s.Recommender.HiddenChannels(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(channels, next, func(c catalog.Channel) channelRefBody {
		return channelRefBody(c)
	}))
}
