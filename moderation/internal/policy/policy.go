// Package policy stores the moderation settings of every client.
package policy

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy/policydb"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

const (
	maxThresholds  = 50
	maxCategoryLen = 50
)

// Threshold tells how confident a finding of the category must be to send the
// content to a moderator or to reject it.
type Threshold struct {
	Category string
	ReviewAt float32
	RejectAt float32
}

// Service manages the settings.
type Service struct {
	pool *pgxpool.Pool
	q    *policydb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: policydb.New(pool)}
}

// Thresholds returns the thresholds that the client has set, by category.
func (s *Service) Thresholds(ctx context.Context, clientID uuid.UUID) ([]Threshold, error) {
	rows, err := s.q.ListThresholds(ctx, clientID)
	if err != nil {
		return nil, fmt.Errorf("list thresholds: %w", err)
	}
	thresholds := make([]Threshold, 0, len(rows))
	for _, row := range rows {
		thresholds = append(thresholds, Threshold(row))
	}
	return thresholds, nil
}

// SetThresholds replaces all thresholds of the client and returns the new ones.
func (s *Service) SetThresholds(ctx context.Context, clientID uuid.UUID, thresholds []Threshold) ([]Threshold, error) {
	thresholds, err := clean(thresholds)
	if err != nil {
		return nil, err
	}
	rows := make([]policydb.AddThresholdsParams, 0, len(thresholds))
	for _, t := range thresholds {
		rows = append(rows, policydb.AddThresholdsParams{
			ClientID: clientID, Category: t.Category, ReviewAt: t.ReviewAt, RejectAt: t.RejectAt,
		})
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Two replacements at the same time would insert the same categories.
		if err := q.LockClient(ctx, clientID); err != nil {
			return fmt.Errorf("lock client: %w", err)
		}
		if err := q.DeleteThresholds(ctx, clientID); err != nil {
			return fmt.Errorf("delete thresholds: %w", err)
		}
		if _, err := q.AddThresholds(ctx, rows); err != nil {
			return fmt.Errorf("add thresholds: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return thresholds, nil
}

// clean returns a checked copy in the order in which the list is read back.
func clean(in []Threshold) ([]Threshold, error) {
	if len(in) > maxThresholds {
		return nil, validation.Field("thresholds", fmt.Sprintf("must have at most %d items", maxThresholds))
	}
	var check validation.Checker
	seen := make(map[string]bool, len(in))
	out := make([]Threshold, 0, len(in))
	for i, t := range in {
		t.Category = strings.TrimSpace(t.Category)
		field := func(name string) string { return fmt.Sprintf("%d.%s", i, name) }
		check.Line(field("category"), t.Category, 1, maxCategoryLen)
		if seen[t.Category] {
			check.Fail(field("category"), "must not repeat")
		}
		seen[t.Category] = true
		if t.ReviewAt < 0 || t.ReviewAt > 1 {
			check.Fail(field("reviewAt"), "must be between 0 and 1")
		}
		if t.RejectAt < 0 || t.RejectAt > 1 {
			check.Fail(field("rejectAt"), "must be between 0 and 1")
		}
		if t.ReviewAt > t.RejectAt {
			check.Fail(field("reviewAt"), "must not exceed rejectAt")
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Threshold) int { return cmp.Compare(a.Category, b.Category) })
	return out, check.Err()
}
