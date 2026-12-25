package recommendation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
)

const (
	updateInterval = time.Hour
	// retryInterval is shorter, because without the first result there is nothing to show.
	retryInterval = time.Minute
	// updateThreads leaves the processor to the conversion of videos.
	updateThreads = 1
)

// videoParameters differ from the ones chosen on MovieLens. Its films have
// thousands of viewers, but videos of a young platform have a few, and there the
// common viewers are mostly chance. So tags and the category weigh more, and
// common viewers win only when there are many of them. The page shows 12
// videos; the others replace those that are hidden before the next update.
var videoParameters = Parameters{Neighbours: 30, Shrinkage: 20, ContentWeight: 0.3, UserLimit: DefaultParameters.UserLimit}

// Updater counts in the worker which videos are similar.
type Updater struct {
	pool   *pgxpool.Pool
	q      *recommendationdb.Queries
	logger *slog.Logger
}

// NewUpdater returns an updater for the worker.
func NewUpdater(pool *pgxpool.Pool, logger *slog.Logger) *Updater {
	return &Updater{pool: pool, q: recommendationdb.New(pool), logger: logger}
}

// Run updates the similarities every hour until the context is cancelled.
func (u *Updater) Run(ctx context.Context) {
	for {
		pause := updateInterval
		if err := u.Update(ctx); err != nil && ctx.Err() == nil {
			u.logger.Error("update similar videos", "error", err)
			pause = retryInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// Update replaces all similarities in one transaction, so readers see either the
// old ones or the new ones. It does nothing while another worker does the same.
func (u *Updater) Update(ctx context.Context) error {
	start := time.Now()
	return database.InTx(ctx, u.pool, func(tx pgx.Tx) error {
		q := u.q.WithTx(tx)
		free, err := q.TryLockUpdate(ctx)
		if err != nil {
			return fmt.Errorf("lock similarities: %w", err)
		}
		if !free {
			return nil
		}
		videos, err := q.ListPublishedVideos(ctx)
		if err != nil {
			return fmt.Errorf("list videos: %w", err)
		}
		votes, err := q.ListVotes(ctx, nil)
		if err != nil {
			return fmt.Errorf("list votes: %w", err)
		}
		neighbours := Similar(events(videos, votes), features(videos), videoParameters, updateThreads)
		saved, err := replace(ctx, q, videos, neighbours)
		if err != nil {
			return err
		}
		u.logger.Info("similar videos updated",
			"videos", len(videos), "votes", len(votes), "pairs", saved, "took", time.Since(start).Round(time.Millisecond))
		return nil
	})
}

// replace writes the neighbours and returns the number of rows.
func replace(
	ctx context.Context, q *recommendationdb.Queries, videos []recommendationdb.ListPublishedVideosRow, neighbours [][]Neighbour,
) (int64, error) {
	ids := make([]uuid.UUID, 0, len(videos))
	for _, v := range videos {
		ids = append(ids, v.ID)
	}
	left, err := q.KeepVideos(ctx, ids)
	if err != nil {
		return 0, fmt.Errorf("keep videos: %w", err)
	}
	exists := make(map[uuid.UUID]bool, len(left))
	for _, id := range left {
		exists[id] = true
	}
	var rows []recommendationdb.AddSimilaritiesParams
	for i, list := range neighbours {
		if !exists[ids[i]] {
			continue
		}
		for _, n := range list {
			if exists[ids[n.Item]] {
				rows = append(rows, recommendationdb.AddSimilaritiesParams{VideoID: ids[i], SimilarID: ids[n.Item], Score: n.Score})
			}
		}
	}
	if err := q.ClearSimilarities(ctx); err != nil {
		return 0, fmt.Errorf("clear similarities: %w", err)
	}
	saved, err := q.AddSimilarities(ctx, rows)
	if err != nil {
		return 0, fmt.Errorf("add similarities: %w", err)
	}
	return saved, nil
}

// events gives videos and users their numbers. A video published between the two
// queries waits for the next update.
func events(videos []recommendationdb.ListPublishedVideosRow, votes []recommendationdb.ListVotesRow) []Event {
	items := make(map[uuid.UUID]int32, len(videos))
	for i, v := range videos {
		items[v.ID] = int32(i) //nolint:gosec // the platform has far fewer videos than 2^31
	}
	users := map[uuid.UUID]int32{}
	result := make([]Event, 0, len(votes))
	for _, vote := range votes {
		item, known := items[vote.VideoID]
		if !known {
			continue
		}
		user, known := users[vote.UserID]
		if !known {
			user = int32(len(users)) //nolint:gosec // and far fewer users
			users[vote.UserID] = user
		}
		result = append(result, Event{Item: item, User: user, Time: vote.At})
	}
	return result
}

// features gives a number to every category and tag. The category weighs as much
// as one tag.
func features(videos []recommendationdb.ListPublishedVideosRow) [][]int32 {
	type feature struct {
		isTag bool
		id    int64
	}
	numbers := map[feature]int32{}
	number := func(f feature) int32 {
		if _, known := numbers[f]; !known {
			numbers[f] = int32(len(numbers)) //nolint:gosec // there are far fewer tags than 2^31
		}
		return numbers[f]
	}
	result := make([][]int32, len(videos))
	for i, v := range videos {
		result[i] = append(result[i], number(feature{id: int64(v.CategoryID)}))
		for _, tag := range v.TagIds {
			result[i] = append(result[i], number(feature{isTag: true, id: tag}))
		}
	}
	return result
}
