// Package history records how videos are watched. The events give the number of
// views, the history of the user and the moment to continue from.
package history

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/history/historydb"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// ErrNotFound means that the video is not in the history of the user.
var ErrNotFound = errors.New("video is not in the history")

// minWatchMs is how long an unfinished video plays before the view counts.
const minWatchMs int32 = 10_000

// maxSkipMs is how early a viewer leaves a short video that does not interest them.
const maxSkipMs int32 = 3_000

// thumbnailTTL is how long the links to pictures work.
const thumbnailTTL = time.Hour

// Kind is what happened in the player.
type Kind string

// Kinds of events.
const (
	KindStart    Kind = "start"
	KindProgress Kind = "progress"
	KindFinish   Kind = "finish"
	// KindSkip means that the viewer went on to the next short video at once.
	KindSkip Kind = "skip"
)

// Source is the place where the viewer has opened the video.
type Source string

// Sources of views.
const (
	SourceHome          Source = "home"
	SourceSimilar       Source = "similar"
	SourceShorts        Source = "shorts"
	SourceSearch        Source = "search"
	SourceSubscriptions Source = "subscriptions"
	SourceChannel       Source = "channel"
	SourcePlaylist      Source = "playlist"
	SourceExternal      Source = "external"
	// SourceOther is any other page of the site, for example the history.
	SourceOther Source = "other"
)

var sources = []Source{
	SourceHome, SourceSimilar, SourceShorts, SourceSearch, SourceSubscriptions, SourceChannel, SourcePlaylist,
	SourceExternal, SourceOther,
}

// maxQuery is the longest text that the search takes.
const maxQuery = 200

// Event is a message of the player. One viewing keeps its ViewID.
type Event struct {
	ViewID     uuid.UUID
	Kind       Kind
	PositionMs *int32
	// Source is nil when the application does not know it.
	Source *Source
	// SearchQuery is what the viewer typed, only with SourceSearch.
	SearchQuery *string
}

func (e Event) validate() error {
	var c validation.Checker
	if e.ViewID == uuid.Nil {
		c.Fail("viewId", "is required")
	}
	if e.Kind != KindStart && e.Kind != KindProgress && e.Kind != KindFinish && e.Kind != KindSkip {
		c.Fail("kind", "must be start, progress, finish or skip")
	}
	if e.PositionMs == nil {
		c.Fail("positionMs", "is required")
	} else if *e.PositionMs < 0 {
		c.Fail("positionMs", "must not be negative")
	} else if e.Kind == KindSkip && *e.PositionMs >= maxSkipMs {
		c.Fail("positionMs", "must be less than 3000 in a skip")
	}
	if e.Source != nil && !slices.Contains(sources, *e.Source) {
		c.Fail("source", "must be one of the known places")
	}
	if e.SearchQuery != nil {
		c.Length("searchQuery", *e.SearchQuery, 0, maxQuery)
		if e.Source == nil || *e.Source != SourceSearch {
			c.Fail("searchQuery", "is allowed only with the source search")
		}
	}
	return c.Err()
}

// sameQuery makes equal the texts that differ only in letter case and spaces, so the
// people who searched for the same thing are counted together.
func sameQuery(text *string) *string {
	if text == nil {
		return nil
	}
	// Some letters get longer in lower case.
	runes := []rune(strings.Join(strings.Fields(strings.ToLower(*text)), " "))
	same := strings.TrimSpace(string(runes[:min(len(runes), maxQuery)]))
	if same == "" {
		return nil
	}
	return &same
}

// Item is a video in the history.
type Item struct {
	Video      catalog.Card
	PositionMs int32
	IsFinished bool
	WatchedAt  time.Time
}

// Service manages the watch history.
type Service struct {
	pool  *pgxpool.Pool
	q     *historydb.Queries
	files *storage.Storage
}

// NewService returns a service that stores its data in pool and links to
// pictures in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: historydb.New(pool), files: files}
}

// Record saves an event, the position of the viewer and, when it is time, the
// view. A repeated event changes nothing.
func (s *Service) Record(ctx context.Context, viewer video.Viewer, videoID uuid.UUID, e Event) error {
	if viewer.ID == nil {
		return errors.New("viewer must be signed in")
	}
	if err := e.validate(); err != nil {
		return err
	}
	userID := *viewer.ID
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := video.CheckWatchable(ctx, tx, viewer, videoID); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		if err := q.LockProgress(ctx, historydb.LockProgressParams{UserID: userID, VideoID: videoID}); err != nil {
			return fmt.Errorf("lock progress: %w", err)
		}
		v, err := q.GetVideo(ctx, videoID)
		if errors.Is(err, pgx.ErrNoRows) {
			return video.ErrNotFound // deleted after the check
		}
		if err != nil {
			return fmt.Errorf("get video: %w", err)
		}
		// The player can be a few milliseconds past the stored duration.
		position := min(*e.PositionMs, v.DurationMs)

		eventID, err := q.AddEvent(ctx, historydb.AddEventParams{
			UserID: userID, VideoID: videoID, ViewID: e.ViewID, Kind: string(e.Kind), PositionMs: position,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // repeated
		}
		if database.ForeignKeyViolation(err) != "" {
			return video.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("add watch event: %w", err)
		}
		err = q.SaveProgress(ctx, historydb.SaveProgressParams{
			UserID: userID, VideoID: videoID, ViewID: e.ViewID, EventID: eventID,
			PositionMs: position, IsFinished: e.Kind == KindFinish, IsSkipped: e.Kind == KindSkip,
		})
		if err != nil {
			return fmt.Errorf("save progress: %w", err)
		}
		if !v.IsPublished {
			return nil // the author and moderators check the video before the audience
		}
		err = q.CountView(ctx, historydb.CountViewParams{
			UserID: userID, VideoID: videoID, ViewID: e.ViewID, EventID: eventID,
			MinWatchMs: minWatchMs, Source: (*string)(e.Source), SearchQuery: sameQuery(e.SearchQuery),
		})
		if err != nil {
			return fmt.Errorf("count view: %w", err)
		}
		return nil
	})
}

// List returns a page of the history, the latest video first, and the position
// of the next page. Videos that are no longer public are left out.
func (s *Service) List(ctx context.Context, userID uuid.UUID, before *page.Position, limit int32) ([]Item, *page.Position, error) {
	params := historydb.ListHistoryParams{UserID: userID, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListHistory(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list history: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r historydb.ListHistoryRow) page.Position {
		return page.Position{Time: r.WatchedAt, ID: r.ID}
	})
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		item := Item{
			Video: catalog.Card{
				ID: r.ID, Title: r.Title, DurationMs: r.DurationMs, IsShort: r.IsShort, ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
				Channel: catalog.Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
			},
			PositionMs: r.PositionMs, IsFinished: r.IsFinished, WatchedAt: r.WatchedAt,
		}
		if r.ThumbnailKey != nil {
			url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
			if err != nil {
				return nil, nil, err
			}
			item.Video.ThumbnailURL = &url
		}
		items = append(items, item)
	}
	return items, next, nil
}

// Delete removes a video from the history. The view stays counted.
func (s *Service) Delete(ctx context.Context, userID, videoID uuid.UUID) error {
	n, err := s.q.DeleteItem(ctx, historydb.DeleteItemParams{UserID: userID, VideoID: videoID})
	if err != nil {
		return fmt.Errorf("delete history item: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Clear removes everything from the history, also videos that are hidden now.
func (s *Service) Clear(ctx context.Context, userID uuid.UUID) error {
	if err := s.q.Clear(ctx, userID); err != nil {
		return fmt.Errorf("clear history: %w", err)
	}
	return nil
}
