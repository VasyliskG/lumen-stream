// Package stats tells authors how their videos are watched. It only reads what
// other modules have written, and it never tells who has watched.
package stats

import (
	"context"
	"errors"
	"fmt"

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
)

// Views are the numbers of a period.
type Views struct {
	Count   int64
	Viewers int64
	// WatchedMs and AverageShare are nil when there are too few viewers.
	WatchedMs    *int64
	AverageShare *float64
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

// Channel is the statistics of a channel.
type Channel struct {
	// AllViews is the sum of the counters under the videos.
	AllViews  int64
	Current   ChannelTotals
	Previous  ChannelTotals
	Daily     []Day
	TopVideos []TopVideo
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
}

// Video is the statistics of a video.
type Video struct {
	Title string
	// AllViews is the counter under the video.
	AllViews int64
	Current  VideoTotals
	Previous VideoTotals
	Daily    []Day
	// Retention is nil when there are too few viewers.
	Retention []Point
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
		result.AllViews = own.ViewCount
		of := scope{ownerID: ownerID, channelID: own.ID}

		if result.Current, err = channelTotals(ctx, q, of, p.current()); err != nil {
			return err
		}
		if result.Previous, err = channelTotals(ctx, q, of, p.previous()); err != nil {
			return err
		}
		if result.Daily, err = daily(ctx, q, of, p); err != nil {
			return err
		}
		rows, err := q.ListTopVideos(ctx, statsdb.ListTopVideosParams{
			ChannelID: own.ID, Since: p.current().since, Until: p.current().until, MaxRows: topVideos,
		})
		if err != nil {
			return fmt.Errorf("list top videos: %w", err)
		}
		for _, r := range rows {
			result.TopVideos = append(result.TopVideos, TopVideo(r))
		}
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
		result.Title, result.AllViews = own.Title, own.ViewCount
		of := scope{ownerID: ownerID, channelID: own.ChannelID, videoID: &id}

		marks := curveMarks(own.DurationMs)
		var stopped []int64
		if result.Current, stopped, err = videoTotals(ctx, q, of, p.current(), marks); err != nil {
			return err
		}
		if result.Previous, _, err = videoTotals(ctx, q, of, p.previous(), nil); err != nil {
			return err
		}
		if result.Current.WatchedMs != nil {
			result.Retention = curve(marks, stopped)
		}
		result.Daily, err = daily(ctx, q, of, p)
		return err
	})
	return result, err
}

func channelTotals(ctx context.Context, q *statsdb.Queries, of scope, w window) (ChannelTotals, error) {
	views, _, err := sumViews(ctx, q, of, w, nil)
	if err != nil {
		return ChannelTotals{}, err
	}
	subscribers, err := q.CountSubscribers(ctx, statsdb.CountSubscribersParams{
		ChannelID: of.channelID, Since: w.since, Until: w.until,
	})
	if err != nil {
		return ChannelTotals{}, fmt.Errorf("count subscribers: %w", err)
	}
	return ChannelTotals{Views: views, NewSubscribers: subscribers}, nil
}

func videoTotals(ctx context.Context, q *statsdb.Queries, of scope, w window, marks []int32) (VideoTotals, []int64, error) {
	views, stopped, err := sumViews(ctx, q, of, w, marks)
	if err != nil {
		return VideoTotals{}, nil, err
	}
	reactions, err := q.CountReactions(ctx, statsdb.CountReactionsParams{
		VideoID: *of.videoID, Since: w.since, Until: w.until,
	})
	if err != nil {
		return VideoTotals{}, nil, fmt.Errorf("count reactions: %w", err)
	}
	return VideoTotals{Views: views, Likes: reactions.Likes, Comments: reactions.Comments}, stopped, nil
}

// sumViews also returns how many views stopped after each of the marks.
func sumViews(ctx context.Context, q *statsdb.Queries, of scope, w window, marks []int32) (Views, []int64, error) {
	if marks == nil {
		marks = []int32{} // nil would be NULL
	}
	r, err := q.SumViews(ctx, statsdb.SumViewsParams{
		ChannelID: of.channelID, VideoID: of.videoID, Since: w.since, Until: w.until,
		MaxStepMs: maxStepMs, Marks: marks, OwnerID: of.ownerID,
	})
	if err != nil {
		return Views{}, nil, fmt.Errorf("sum views: %w", err)
	}
	views := Views{Count: r.Views, Viewers: r.Viewers}
	if r.OtherViewers >= minViewers {
		views.WatchedMs, views.AverageShare = &r.WatchedMs, &r.AverageShare
	}
	return views, r.Stopped, nil
}

// daily returns every day of the period, also those without views.
func daily(ctx context.Context, q *statsdb.Queries, of scope, p Period) ([]Day, error) {
	w := p.current()
	rows, err := q.CountByDay(ctx, statsdb.CountByDayParams{
		Days: p.starts(), ChannelID: of.channelID, VideoID: of.videoID, Since: w.since, Until: w.until,
	})
	if err != nil {
		return nil, fmt.Errorf("count views by day: %w", err)
	}
	days := make([]Day, 0, p.days)
	for _, date := range p.dates() {
		days = append(days, Day{Date: date})
	}
	for _, r := range rows {
		days[r.Day-1].Views = r.Views
	}
	return days, nil
}

// curveMarks returns the positions of the curve: the start, the end and steps
// that are never shorter than the pause between two events of the player.
func curveMarks(durationMs int32) []int32 {
	if durationMs <= 0 {
		return nil
	}
	step := int32(eventStepMs)
	for durationMs/step > maxCurveSteps {
		step += eventStepMs
	}
	var marks []int32
	for mark := int32(0); mark < durationMs; mark += step {
		marks = append(marks, mark)
	}
	return append(marks, durationMs)
}

// curve turns the numbers of views that stopped after each mark into the shares
// of views that reached it.
func curve(marks []int32, stopped []int64) []Point {
	points := make([]Point, len(marks))
	var reached int64
	for i := len(marks) - 1; i >= 0; i-- {
		reached += stopped[i]
		points[i] = Point{PositionMs: marks[i], Share: float64(reached)}
	}
	for i := range points {
		points[i].Share /= float64(reached)
	}
	return points
}
