package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// Every new text goes to the content check, so adding and editing share one
// limit per user.
var commentLimit = ratelimit.Rule{Name: "comment", Max: 20, Window: 10 * time.Minute}

type commentAuthorBody struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
}

type commentBody struct {
	ID        uuid.UUID         `json:"id"`
	Author    commentAuthorBody `json:"author"`
	Body      string            `json:"body"`
	Status    comment.Status    `json:"status"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

func newCommentBody(c comment.Comment) commentBody {
	return commentBody{
		ID: c.ID, Author: commentAuthorBody(c.Author), Body: c.Body, Status: c.Status,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

type commentInput struct {
	Body string `json:"body"`
}

func (s *server) listComments(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	comments, next, err := s.Comments.List(r.Context(), currentViewer(r), id, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(comments, next, newCommentBody))
}

func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in commentInput
	if !readJSON(w, r, &in) || !s.allow(w, r, commentLimit, currentUser(r.Context()).ID.String()) {
		return
	}
	created, err := s.Comments.Add(r.Context(), currentViewer(r), id, in.Body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, newCommentBody(created))
}

func (s *server) updateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "commentId")
	if !ok {
		return
	}
	var in commentInput
	if !readJSON(w, r, &in) || !s.allow(w, r, commentLimit, currentUser(r.Context()).ID.String()) {
		return
	}
	updated, err := s.Comments.Update(r.Context(), currentViewer(r), id, in.Body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, newCommentBody(updated))
}

func (s *server) deleteComment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "commentId")
	if !ok {
		return
	}
	if err := s.Comments.Delete(r.Context(), currentViewer(r), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
