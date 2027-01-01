// Package stats tells authors how their videos are watched. It only reads what
// other modules have written, and it never tells who has watched.
package stats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/stats/statsdb"
)

// ErrNotFound means that the user has no such video or no channel.
var ErrNotFound = errors.New("statistics not found")

const (
	// minViewers is how many people hide each other. With fewer of them, the
	// watch time would tell the author what one person did.
	minViewers = 5
	// eventStepMs is how often the player sends its position.
	eventStepMs = 10_000
	// maxStepMs is how far a video goes between two events at the double speed,
	// with some time for the network.
	maxStepMs = 2*eventStepMs + 2_000
	// maxCurveSteps keeps the curve and its table readable.
	maxCurveSteps = 30
	topVideos     = 5
	maxSearches   = 20
	// earlierVideos is how many videos give the usual start of a new one.
	earlierVideos = 10
)

// UnknownSource is the place of the views that were recorded without one.
const UnknownSource = "unknown"

// Watching is how long views lasted.
type Watching struct {
	TotalMs      int64
	AverageMs    int64
	AverageShare float64
	// FinishedShare is the part of the views that reached the end.
	FinishedShare float64
}

// Views are the numbers of a period.
type Views struct {
	Count   int64
	Viewers int64
	// Watching is nil when there are too few viewers.
	Watching *Watching
}

// Day is the number of views on a date like 2026-12-25.
type Day struct {
	Date  string
	Views int64
}

// ChannelTotals are the numbers of a channel for a period.
type ChannelTotals struct {
	Views
	// NewSubscribers does not include those who have left since then.
	NewSubscribers int64
}

// TopVideo is a video with its views in the period.
type TopVideo struct {
	ID    uuid.UUID
	Title string
	Views int64
}

// Source is a place from where viewers come. Views is nil when they are too few.
type Source struct {
	Name  string
	Views *int64
}

// Audience tells who watches without telling who exactly. A number is nil when it
// would be about too few people.
type Audience struct {
	// New and Returning are also nil for all time.
	New             *int64
	Returning       *int64
	SubscriberShare *float64
}

// Subscribers are the changes of a period. People who have joined and left count in both.
type Subscribers struct {
	Joined int64
	// Left is nil when the whole period is before KnownSince.
	Left *int64
	// KnownSince is set when nobody recorded those who left at the start of the period.
	KnownSince *time.Time
}

// Format is the watching of ordinary or of short videos.
type Format struct {
	Views    int64
	Watching *Watching
}

// VideoRow is a video in the table of a channel.
type VideoRow struct {
	ID          uuid.UUID
	Title       string
	IsShort     bool
	PublishedAt time.Time
	Views       int64
	Likes       int64
	Comments    int64
	// Watching and NewSubscribers are nil when there are too few viewers.
	Watching       *Watching
	NewSubscribers *int64
}

// Channel is the statistics of a channel.
type Channel struct {
	// AllViews is the sum of the counters under the videos.
	AllViews int64
	Current  ChannelTotals
	// Previous is nil for all time.
	Previous    *ChannelTotals
	Daily       []Day
	TopVideos   []TopVideo
	Sources     []Source
	Audience    Audience
	Subscribers Subscribers
	// Weekdays start with Monday, Hours with midnight. nil means too few viewers.
	Weekdays []*int64
	Hours    []*int64
	Regular  Format
	Short    Format
	Videos   []VideoRow
}

// VideoTotals are the numbers of a video for a period.
type VideoTotals struct {
	Views
	Likes    int64
	Comments int64
}

// Point is the share of views that reached a position.
type Point struct {
	PositionMs int32
	Share      float64
	// ChannelShare is the same for the other videos of the channel, at the same part of
	// their length. It is nil when they have too few viewers.
	ChannelShare *float64
}

// Start is the number of views in the first hours of a video.
type Start struct {
	Views  int64
	IsOver bool
	// Usual is the average of the videos before it at the same age, nil without them.
	Usual    *float64
	Compared int
}

// Search is a text that led to a video.
type Search struct {
	Query string
	Views int64
}

// Video is the statistics of a video.
type Video struct {
	Title string
	// AllViews is the counter under the video.
	AllViews int64
	Current  VideoTotals
	// Previous is nil for all time.
	Previous *VideoTotals
	Daily    []Day
	// Retention is nil when there are too few viewers.
	Retention []Point
	// FirstDay and FirstWeek are nil for a video that was never published.
	FirstDay  *Start
	FirstWeek *Start
	Searches  []Search
}

// Service counts the statistics.
type Service struct {
	pool *pgxpool.Pool
}

// NewService returns a service that reads from pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// read runs fn on one state of the data, so the numbers of a page agree.
func (s *Service) read(ctx context.Context, fn func(*statsdb.Queries) error) error {
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		// Compiling the largest query takes longer than it saves.
		if _, err := tx.Exec(ctx, "SET LOCAL jit = off"); err != nil {
			return fmt.Errorf("turn off jit: %w", err)
		}
		// After five calls PostgreSQL may take one plan for all channels and periods. For
		// this query it is a hundred times slower than a plan for the real values.
		if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_custom_plan"); err != nil {
			return fmt.Errorf("ask for own plans: %w", err)
		}
		return fn(statsdb.New(tx))
	})
}

// scope is the channel or the video whose views are counted.
type scope struct {
	ownerID   uuid.UUID
	channelID uuid.UUID
	videoID   *uuid.UUID // nil means the whole channel
}

// Channel returns the statistics of the user's channel.
func (s *Service) Channel(ctx context.Context, ownerID uuid.UUID, p Period) (Channel, error) {
	var result Channel
	err := s.read(ctx, func(q *statsdb.Queries) error {
		own, err := q.GetOwnChannel(ctx, ownerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get channel: %w", err)
		}
		p = p.from(own.CreatedAt)
		of := scope{ownerID: ownerID, channelID: own.ID}
		views, err := listViews(ctx, q, of, p.current())
		if err != nil {
			return err
		}
		result.AllViews = own.ViewCount
		if result.Current, err = channelTotals(ctx, q, of, p.current(), views); err != nil {
			return err
		}
		if !p.isAll {
			before, err := listViews(ctx, q, of, p.previous())
			if err != nil {
				return err
			}
			previous, err := channelTotals(ctx, q, of, p.previous(), before)
			if err != nil {
				return err
			}
			result.Previous = &previous
		}

		// Before all time there was nobody, so nobody could return.
		if !p.isAll {
			earlier, err := q.ListEarlierViewers(ctx, statsdb.ListEarlierViewersParams{ChannelID: own.ID, Since: p.current().since})
			if err != nil {
				return fmt.Errorf("list earlier viewers: %w", err)
			}
			result.Audience.New, result.Audience.Returning = newAndReturning(ownerID, views, earlier)
		}
		events, err := q.ListSubscriptionEvents(ctx, own.ID)
		if err != nil {
			return fmt.Errorf("list subscription events: %w", err)
		}
		videos, err := q.ListVideos(ctx, statsdb.ListVideosParams{
			ChannelID: own.ID, Since: p.current().since, Until: p.current().until,
		})
		if err != nil {
			return fmt.Errorf("list videos: %w", err)
		}

		log, zone := newSubscriptionLog(events), p.until.Location()
		result.Daily = daily(p, views)
		result.Sources = bySource(ownerID, views)
		result.Audience.SubscriberShare = subscriberShare(ownerID, views, log)
		result.Subscribers = countChanges(events, p.current(), own.CreatedAt, own.LeaversKnownSince)
		result.Weekdays = byWeekday(ownerID, views, zone)
		result.Hours = byHour(ownerID, views, zone)
		result.Regular, result.Short = byFormat(ownerID, views)
		result.Videos = byVideo(ownerID, videos, views, log)
		result.TopVideos = topOf(result.Videos)
		return nil
	})
	return result, err
}

// Video returns the statistics of one of the user's videos. A video of another
// author looks the same as a missing one.
func (s *Service) Video(ctx context.Context, ownerID, id uuid.UUID, p Period) (Video, error) {
	var result Video
	err := s.read(ctx, func(q *statsdb.Queries) error {
		own, err := q.GetOwnVideo(ctx, statsdb.GetOwnVideoParams{ID: id, OwnerID: ownerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get video: %w", err)
		}
		p = p.from(own.CreatedAt)
		// The other videos are here for the comparison of the curves.
		all, err := listViews(ctx, q, scope{ownerID: ownerID, channelID: own.ChannelID}, p.current())
		if err != nil {
			return err
		}
		var views, others []view
		for _, v := range all {
			if v.VideoID == id {
				views = append(views, v)
			} else if v.IsShort == own.IsShort {
				others = append(others, v)
			}
		}

		result.Title, result.AllViews = own.Title, own.ViewCount
		if result.Current, err = videoTotals(ctx, q, ownerID, id, p.current(), views); err != nil {
			return err
		}
		if !p.isAll {
			before, err := listViews(ctx, q, scope{ownerID: ownerID, channelID: own.ChannelID, videoID: &id}, p.previous())
			if err != nil {
				return err
			}
			previous, err := videoTotals(ctx, q, ownerID, id, p.previous(), before)
			if err != nil {
				return err
			}
			result.Previous = &previous
		}
		if result.Current.Watching != nil {
			result.Retention = curve(own.DurationMs, views, others, sumViews(ownerID, others).Watching != nil)
		}
		result.Daily = daily(p, views)
		result.Searches = searches(ownerID, views)
		if own.PublishedAt == nil {
			return nil
		}
		// The start of a video does not depend on the period.
		now := time.Now()
		rows, err := q.CountFirstViews(ctx, statsdb.CountFirstViewsParams{
			ChannelID: own.ChannelID, IsShort: own.IsShort, PublishedAt: *own.PublishedAt, VideoID: id,
			MaxRows: earlierVideos + 1, Now: now,
		})
		if err != nil {
			return fmt.Errorf("count first views: %w", err)
		}
		result.FirstDay, result.FirstWeek = firstViews(rows, now.Sub(*own.PublishedAt))
		return nil
	})
	return result, err
}

func listViews(ctx context.Context, q *statsdb.Queries, of scope, w window) ([]view, error) {
	views, err := q.ListViews(ctx, statsdb.ListViewsParams{
		ChannelID: of.channelID, VideoID: of.videoID, Since: w.since, Until: w.until, MaxStepMs: maxStepMs,
	})
	if err != nil {
		return nil, fmt.Errorf("list views: %w", err)
	}
	return views, nil
}

func channelTotals(ctx context.Context, q *statsdb.Queries, of scope, w window, views []view) (ChannelTotals, error) {
	subscribers, err := q.CountSubscribers(ctx, statsdb.CountSubscribersParams{
		ChannelID: of.channelID, Since: w.since, Until: w.until,
	})
	if err != nil {
		return ChannelTotals{}, fmt.Errorf("count subscribers: %w", err)
	}
	return ChannelTotals{Views: sumViews(of.ownerID, views), NewSubscribers: subscribers}, nil
}

func videoTotals(ctx context.Context, q *statsdb.Queries, ownerID, id uuid.UUID, w window, views []view) (VideoTotals, error) {
	reactions, err := q.CountReactions(ctx, statsdb.CountReactionsParams{VideoID: id, Since: w.since, Until: w.until})
	if err != nil {
		return VideoTotals{}, fmt.Errorf("count reactions: %w", err)
	}
	return VideoTotals{Views: sumViews(ownerID, views), Likes: reactions.Likes, Comments: reactions.Comments}, nil
}

// countChanges counts who has joined and left in the window.
func countChanges(events []statsdb.ListSubscriptionEventsRow, w window, created, knownSince time.Time) Subscribers {
	var result Subscribers
	var left int64
	for _, e := range events {
		if e.CreatedAt.Before(w.since) || !e.CreatedAt.Before(w.until) {
			continue
		}
		if e.HasJoined {
			result.Joined++
		} else {
			left++
		}
	}
	if knownSince.Before(w.until) {
		result.Left = &left
	}
	// A channel that is newer than the log has nothing to warn about.
	if knownSince.After(created) && knownSince.After(w.since) {
		result.KnownSince = &knownSince
	}
	return result
}
