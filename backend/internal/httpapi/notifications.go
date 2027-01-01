package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const (
	// defaultStreamPing is shorter than the 60 seconds after which nginx closes a silent connection. A
	// stream of an ended session is also closed after this time.
	defaultStreamPing = 25 * time.Second
	// streamWriteTimeout ends the stream of a client that does not read.
	streamWriteTimeout = 10 * time.Second
)

type notificationBody struct {
	ID        uuid.UUID               `json:"id"`
	Kind      notification.Kind       `json:"kind"`
	Payload   notificationPayloadBody `json:"payload"`
	ReadAt    *time.Time              `json:"readAt"`
	CreatedAt time.Time               `json:"createdAt"`
}

type notificationPayloadBody struct {
	VideoID       *uuid.UUID `json:"videoId"`
	VideoTitle    *string    `json:"videoTitle"`
	PostID        *uuid.UUID `json:"postId"`
	PostBody      *string    `json:"postBody"`
	ChannelTitle  *string    `json:"channelTitle"`
	CommentID     *uuid.UUID `json:"commentId"`
	ThreadID      *uuid.UUID `json:"threadId"`
	CommentAuthor *string    `json:"commentAuthor"`
	CommentBody   *string    `json:"commentBody"`
	PlaylistTitle *string    `json:"playlistTitle"`
	Reason        *string    `json:"reason"`
	AppealAbout   *string    `json:"appealAbout"`
}

func newNotificationBody(n notification.Notification) notificationBody {
	return notificationBody{
		ID: n.ID, Kind: n.Kind, ReadAt: n.ReadAt, CreatedAt: n.CreatedAt,
		Payload: notificationPayloadBody{
			VideoID: n.VideoID, VideoTitle: n.VideoTitle, ChannelTitle: n.ChannelTitle,
			PostID: n.PostID, PostBody: n.PostBody, CommentID: n.CommentID, ThreadID: n.ThreadID,
			CommentAuthor: n.CommentAuthor, CommentBody: n.CommentBody, PlaylistTitle: n.PlaylistTitle,
			Reason: n.Reason, AppealAbout: n.AppealAbout,
		},
	}
}

func (s *server) listNotifications(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := readPage(w, r)
	if !ok {
		return
	}
	items, next, err := s.Notifications.List(r.Context(), currentUser(r.Context()).ID, before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPageBody(items, next, newNotificationBody))
}

func (s *server) countUnreadNotifications(w http.ResponseWriter, r *http.Request) {
	n, err := s.Notifications.CountUnread(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Count int64 `json:"count"`
	}{n})
}

func (s *server) markNotificationsRead(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Until *time.Time `json:"until"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Until == nil {
		s.fail(w, r, validation.Field("until", "is required"))
		return
	}
	if err := s.Notifications.MarkRead(r.Context(), currentUser(r.Context()).ID, *in.Until); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type notificationSettingsBody struct {
	NewPosts bool `json:"newPosts"`
}

func (s *server) getNotificationSettings(w http.ResponseWriter, r *http.Request) {
	found, err := s.Notifications.Settings(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, notificationSettingsBody(found))
}

func (s *server) setNotificationSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NewPosts *bool `json:"newPosts"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.NewPosts == nil {
		s.fail(w, r, validation.Field("newPosts", "is required"))
		return
	}
	settings := notification.Settings{NewPosts: *in.NewPosts}
	if err := s.Notifications.SaveSettings(r.Context(), currentUser(r.Context()).ID, settings); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, notificationSettingsBody(settings))
}

func (s *server) streamNotifications(w http.ResponseWriter, r *http.Request) {
	stream, err := s.Hub.OpenUser(currentUser(r.Context()).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer stream.Close()
	s.serveStream(w, r, stream, nil)
}

func (s *server) streamComments(w http.ResponseWriter, r *http.Request) {
	target, ok := commentTarget(w, r)
	if !ok {
		return
	}
	check := func(r *http.Request) error {
		return s.Comments.CheckTarget(r.Context(), currentViewer(r), target)
	}
	if err := check(r); err != nil {
		s.fail(w, r, err)
		return
	}
	stream, err := s.Hub.OpenComments(currentUser(r.Context()).ID, target.ID())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer stream.Close()
	s.serveStream(w, r, stream, check)
}

// serveStream writes events until the client leaves, the server stops, or the
// user loses the session or the access. The browser connects again by itself, and
// then the ordinary answer tells it what is wrong.
func (s *server) serveStream(w http.ResponseWriter, r *http.Request, stream *notification.Stream, check func(*http.Request) error) {
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	// Tells nginx to pass every event on at once.
	header.Set("X-Accel-Buffering", "no")

	// The deadline of the last write must not reach the next request.
	header.Set("Connection", "close")

	out := http.NewResponseController(w)
	defer func() { _ = out.SetWriteDeadline(time.Now().Add(streamWriteTimeout)) }()
	write := func(text string) bool {
		if err := out.SetWriteDeadline(time.Now().Add(streamWriteTimeout)); err != nil {
			return false
		}
		if _, err := w.Write([]byte(text)); err != nil {
			return false
		}
		return out.Flush() == nil
	}
	// After a restart of the server the browsers must not come back all at once.
	if !write(fmt.Sprintf("retry: %d\n\n", 2000+rand.IntN(4000))) { //nolint:gosec // only spreads the load
		return
	}

	ping := time.NewTicker(s.StreamPing)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-stream.Done():
			return
		case <-ping.C:
			if !s.mayContinue(r, check) || !write("event: ping\ndata: {}\n\n") {
				return
			}
		case <-stream.Wake():
			for _, e := range stream.Take() {
				if !write(formatEvent(e)) {
					return
				}
			}
		}
	}
}

// mayContinue checks the session again: it ends after a sign-out, a block or 30
// days. Any other failure closes the stream too, because access is not proven.
func (s *server) mayContinue(r *http.Request, check func(*http.Request) error) bool {
	ctx, cancel := context.WithTimeout(r.Context(), streamWriteTimeout)
	defer cancel()
	user, err := s.authenticate(r.WithContext(ctx))
	if err != nil {
		return false
	}
	return check == nil || check(r.WithContext(context.WithValue(ctx, userKey{}, user))) == nil
}

func formatEvent(e notification.Event) string {
	data := []byte("{}")
	if e.VideoID != uuid.Nil || e.PostID != uuid.Nil {
		data, _ = json.Marshal(struct { // a UUID is always encoded
			VideoID uuid.UUID `json:"videoId,omitzero"`
			PostID  uuid.UUID `json:"postId,omitzero"`
		}{e.VideoID, e.PostID})
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", e.Name, data)
}
