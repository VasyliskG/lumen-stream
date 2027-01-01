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
	ID                  uuid.UUID         `json:"id"`
	ThreadID            *uuid.UUID        `json:"threadId"`
	Author              commentAuthorBody `json:"author"`
	Body                string            `json:"body"`
	Status              comment.Status    `json:"status"`
	IsDeleted           bool              `json:"isDeleted"`
	ReplyToName         *string           `json:"replyToName"`
	ReplyCount          int64             `json:"replyCount"`
	HasOwnHiddenReplies bool              `json:"hasOwnHiddenReplies"`
	CreatedAt           time.Time         `json:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}

func newCommentBody(c comment.Comment) commentBody {
	return commentBody{
		ID: c.ID, ThreadID: c.ThreadID, Author: commentAuthorBody(c.Author), Body: c.Body, Status: c.Status,
		IsDeleted: c.IsDeleted, ReplyToName: c.ReplyToName, ReplyCount: c.ReplyCount,
		HasOwnHiddenReplies: c.HasOwnHiddenReplies, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

type commentInput struct {
	Body string `json:"body"`
}

// commentTarget reads what the comments are about: the same handlers serve the comments
// of videos and posts.
func commentTarget(w http.ResponseWriter, r *http.Request) (comment.Target, bool) {
	if r.PathValue("postId") != "" {
		id, ok := pathID(w, r, "postId")
		return comment.Target{PostID: &id}, ok
	}
	id, ok := pathID(w, r, "videoId")
	return comment.Target{VideoID: &id}, ok
}

func (s *server) listComments(w http.ResponseWriter, r *http.Request) {
	target, ok := commentTarget(w, r)
	if !ok {
		return
	}
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	comments, next, err := s.Comments.List(r.Context(), currentViewer(r), target, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(comments, next, newCommentBody))
}

func (s *server) getComment(w http.ResponseWriter, r *http.Request) {
	target, ok := commentTarget(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "commentId")
	if !ok {
		return
	}
	found, err := s.Comments.Get(r.Context(), currentViewer(r), target, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newCommentBody(found))
}

func (s *server) listReplies(w http.ResponseWriter, r *http.Request) {
	target, ok := commentTarget(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "commentId")
	if !ok {
		return
	}
	after, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	replies, next, err := s.Comments.ListReplies(r.Context(), currentViewer(r), target, id, after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(replies, next, newCommentBody))
}

func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	target, ok := commentTarget(w, r)
	if !ok {
		return
	}
	var in struct {
		commentInput
		ReplyToID *uuid.UUID `json:"replyToId"`
	}
	if !readJSON(w, r, &in) || !s.allow(w, r, commentLimit, currentUser(r.Context()).ID.String()) {
		return
	}
	created, err := s.Comments.Add(r.Context(), currentViewer(r), target, in.Body, in.ReplyToID)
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
