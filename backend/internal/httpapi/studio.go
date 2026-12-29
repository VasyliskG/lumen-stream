package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// A video can take up to 500 MB of disk space, so new ones are limited per user.
var createVideoLimit = ratelimit.Rule{Name: "create-video", Max: 20, Window: 24 * time.Hour}

type studioVideoBody struct {
	ID           uuid.UUID    `json:"id"`
	Title        string       `json:"title"`
	Description  string       `json:"description"`
	CategoryID   int16        `json:"categoryId"`
	Tags         []string     `json:"tags"`
	Status       video.Status `json:"status"`
	Reason       *string      `json:"reason"`
	ThumbnailURL *string      `json:"thumbnailUrl"`
	DurationMs   *int32       `json:"durationMs"`
	IsShort      bool         `json:"isShort"`
	ViewCount    int64        `json:"viewCount"`
	LikeCount    int64        `json:"likeCount"`
	CreatedAt    time.Time    `json:"createdAt"`
	PublishedAt  *time.Time   `json:"publishedAt"`
}

func newStudioVideoBody(v video.Video) studioVideoBody {
	return studioVideoBody(v)
}

type videoInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	CategoryID  int16    `json:"categoryId"`
	Tags        []string `json:"tags"`
}

func (s *server) createVideo(w http.ResponseWriter, r *http.Request) {
	var in videoInput
	if !readJSON(w, r, &in) {
		return
	}
	owner := currentUser(r.Context()).ID
	if !s.allow(w, r, createVideoLimit, owner.String()) {
		return
	}
	created, err := s.Videos.Create(r.Context(), owner, video.Input(in))
	s.writeVideo(w, r, http.StatusCreated, created, err)
}

func (s *server) listMyVideos(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	status := video.Status(r.URL.Query().Get("status"))
	if status != "" && !status.Valid() {
		writeError(w, http.StatusBadRequest, "status is unknown")
		return
	}
	videos, next, err := s.Videos.List(r.Context(), currentUser(r.Context()).ID,
		video.Filter{Status: status, Before: before, Limit: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(videos, next, newStudioVideoBody))
}

func (s *server) getMyVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	found, err := s.Videos.Get(r.Context(), currentUser(r.Context()).ID, id)
	s.writeVideo(w, r, http.StatusOK, found, err)
}

func (s *server) updateVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in videoInput
	if !readJSON(w, r, &in) {
		return
	}
	updated, err := s.Videos.Update(r.Context(), currentUser(r.Context()).ID, id, video.Input(in))
	s.writeVideo(w, r, http.StatusOK, updated, err)
}

func (s *server) deleteVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	if err := s.Videos.Delete(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) startUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in struct {
		ContentType string `json:"contentType"`
		SizeBytes   int64  `json:"sizeBytes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	target, err := s.Videos.StartUpload(r.Context(), currentUser(r.Context()).ID, id, in.ContentType, in.SizeBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expiresAt"`
	}(target))
}

func (s *server) completeUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	accepted, err := s.Videos.CompleteUpload(r.Context(), currentUser(r.Context()).ID, id)
	s.writeVideo(w, r, http.StatusAccepted, accepted, err)
}

func (s *server) writeVideo(w http.ResponseWriter, r *http.Request, status int, v video.Video, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, status, newStudioVideoBody(v))
}
