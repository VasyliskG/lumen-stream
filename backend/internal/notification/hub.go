package notification

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Browsers open about six HTTP/1.1 connections to a site, and all tabs share
// them. The web client has one stream with notifications for all its tabs and one
// with comments for each visible video or post, so together they take at most four.
const (
	// One stream for a browser, so this is the number of browsers and devices.
	maxUserStreams    = 8
	maxCommentStreams = 3
)

// Errors that callers are expected to handle.
var (
	ErrTooManyStreams = errors.New("too many open streams")
	ErrStopped        = errors.New("the server is stopping")
)

// Hub receives signals from Redis and gives them to the streams of this process.
type Hub struct {
	rdb    *redis.Client
	logger *slog.Logger

	mu      sync.Mutex
	stopped bool
	// Streams by what they listen to: a user, or a video or a post with comments.
	users map[uuid.UUID]map[*Stream]struct{}
	pages map[uuid.UUID]map[*Stream]struct{}
	// commentStreams is the number of streams in pages for each user.
	commentStreams map[uuid.UUID]int
}

// NewHub returns a hub. It delivers signals while Run works.
func NewHub(rdb *redis.Client, logger *slog.Logger) *Hub {
	return &Hub{
		rdb: rdb, logger: logger,
		users: map[uuid.UUID]map[*Stream]struct{}{},
		pages: map[uuid.UUID]map[*Stream]struct{}{},

		commentStreams: map[uuid.UUID]int{},
	}
}

// Stream collects events for one open connection.
type Stream struct {
	hub    *Hub
	userID uuid.UUID
	pageID uuid.UUID // the video or the post, set only in a stream with comments

	wake    chan struct{}
	done    chan struct{}
	pending map[Event]struct{} // guarded by hub.mu
}

// Run delivers signals until the context is cancelled and then ends all streams,
// so the server does not wait for them.
func (h *Hub) Run(ctx context.Context) {
	defer h.stop()
	pubsub := h.rdb.Subscribe(ctx, redisChannel)
	defer func() { _ = pubsub.Close() }()
	// The client connects again after a failure and confirms the subscription.
	messages := pubsub.ChannelWithSubscriptions()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				return
			}
			switch m := message.(type) {
			case *redis.Subscription:
				// Signals are lost while there is no connection.
				h.syncAll()
			case *redis.Message:
				var sig signal
				if err := json.Unmarshal([]byte(m.Payload), &sig); err != nil {
					h.logger.Error("decode signal", "error", err)
					continue
				}
				h.deliver(sig)
			}
		}
	}
}

// OpenUser starts a stream with the notifications of the user and the statuses
// of the user's videos.
func (h *Hub) OpenUser(userID uuid.UUID) (*Stream, error) {
	return h.open(&Stream{hub: h, userID: userID})
}

// OpenComments starts a stream with the comments of a video or a post. The caller checks
// that the user may see it.
func (h *Hub) OpenComments(userID, pageID uuid.UUID) (*Stream, error) {
	return h.open(&Stream{hub: h, userID: userID, pageID: pageID})
}

func (h *Hub) open(s *Stream) (*Stream, error) {
	s.wake, s.done, s.pending = make(chan struct{}, 1), make(chan struct{}), map[Event]struct{}{}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil, ErrStopped
	}
	if s.pageID == uuid.Nil && len(h.users[s.userID]) >= maxUserStreams ||
		s.pageID != uuid.Nil && h.commentStreams[s.userID] >= maxCommentStreams {
		return nil, ErrTooManyStreams
	}
	index, key := s.place()
	if index[key] == nil {
		index[key] = map[*Stream]struct{}{}
	}
	index[key][s] = struct{}{}
	if s.pageID != uuid.Nil {
		h.commentStreams[s.userID]++
	}
	return s, nil
}

func (s *Stream) place() (index map[uuid.UUID]map[*Stream]struct{}, key uuid.UUID) {
	if s.pageID == uuid.Nil {
		return s.hub.users, s.userID
	}
	return s.hub.pages, s.pageID
}

func (h *Hub) deliver(sig signal) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sig.Event.Name == eventComment {
		id := sig.Event.VideoID
		if sig.Event.PostID != uuid.Nil {
			id = sig.Event.PostID
		}
		for s := range h.pages[id] {
			if len(sig.UserIDs) == 0 || sig.UserIDs[0] == s.userID {
				s.addLocked(sig.Event)
			}
		}
		return
	}
	for _, id := range sig.UserIDs {
		for s := range h.users[id] {
			s.addLocked(sig.Event)
		}
	}
}

func (h *Hub) syncAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, index := range []map[uuid.UUID]map[*Stream]struct{}{h.users, h.pages} {
		for _, streams := range index {
			for s := range streams {
				s.addLocked(Event{Name: eventSync})
			}
		}
	}
}

func (h *Hub) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopped = true
	for _, index := range []map[uuid.UUID]map[*Stream]struct{}{h.users, h.pages} {
		for _, streams := range index {
			for s := range streams {
				close(s.done)
			}
		}
		clear(index)
	}
}

// addLocked never waits. Equal events that a slow client has not taken yet
// become one, so the memory does not grow and other clients are not delayed.
func (s *Stream) addLocked(e Event) {
	s.pending[e] = struct{}{}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Wake receives a value when there are new events to take.
func (s *Stream) Wake() <-chan struct{} { return s.wake }

// Done is closed when the server stops.
func (s *Stream) Done() <-chan struct{} { return s.done }

// Take returns the events since the last call.
func (s *Stream) Take() []Event {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	events := make([]Event, 0, len(s.pending))
	for e := range s.pending {
		events = append(events, e)
	}
	clear(s.pending)
	return events
}

// Close removes the stream from the hub.
func (s *Stream) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	index, key := s.place()
	if _, ok := index[key][s]; !ok {
		return // the hub has stopped
	}
	delete(index[key], s)
	if len(index[key]) == 0 {
		delete(index, key)
	}
	if s.pageID == uuid.Nil {
		return
	}
	s.hub.commentStreams[s.userID]--
	if s.hub.commentStreams[s.userID] == 0 {
		delete(s.hub.commentStreams, s.userID)
	}
}
