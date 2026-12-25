package notification

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
)

func TestSlowStreamDoesNotDelayOthers(t *testing.T) {
	hub := NewHub(nil, slog.New(slog.DiscardHandler))
	user := uuid.New()
	slow, err := hub.OpenUser(user)
	if err != nil {
		t.Fatal(err)
	}
	quick, err := hub.OpenUser(user)
	if err != nil {
		t.Fatal(err)
	}
	for range 1000 { // nobody reads the slow stream
		hub.deliver(signal{Event: Event{Name: eventNotification}, UserIDs: []uuid.UUID{user}})
		<-quick.Wake()
		if got := quick.Take(); len(got) != 1 {
			t.Fatalf("events = %v, want one", got)
		}
	}
	if got := slow.Take(); len(got) != 1 {
		t.Errorf("%d events wait for the slow stream, want equal ones as one", len(got))
	}
}

func TestClosedStreamsFreeTheirPlaces(t *testing.T) {
	hub := NewHub(nil, slog.New(slog.DiscardHandler))
	user := uuid.New()
	for range 3 * maxCommentStreams {
		s, err := hub.OpenComments(user, uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
		s.Close() // a second call changes nothing
	}
	if len(hub.videos) != 0 || len(hub.commentStreams) != 0 {
		t.Errorf("the hub still has %d videos and %d users", len(hub.videos), len(hub.commentStreams))
	}

	s, err := hub.OpenUser(user)
	if err != nil {
		t.Fatal(err)
	}
	hub.stop()
	<-s.Done()
	s.Close()
	if _, err := hub.OpenUser(user); !errors.Is(err, ErrStopped) {
		t.Errorf("error = %v, want ErrStopped", err)
	}
}
