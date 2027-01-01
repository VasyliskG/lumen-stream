// Package audit keeps the log of important actions. Modules write to it in the
// transaction of the action, administrators read it.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit/auditdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
)

// Change is an action of a user. Before is nil for new things and After for
// deleted ones.
type Change struct {
	ActorID       uuid.UUID
	Action        string
	TargetType    string
	TargetID      string
	Before, After any
}

// Add writes the change inside the transaction of another module.
func Add(ctx context.Context, tx pgx.Tx, c Change) error {
	details, err := json.Marshal(map[string]any{"before": c.Before, "after": c.After})
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	if err := auditdb.New(tx).AddEntry(ctx, auditdb.AddEntryParams{
		ActorID: c.ActorID, Action: c.Action, TargetType: c.TargetType, TargetID: c.TargetID, Details: details,
	}); err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

// Entry is one action in the log.
type Entry struct {
	ID int64
	// ActorID is nil for the command line and for deleted users.
	ActorID    *uuid.UUID
	ActorName  *string
	Action     string
	TargetType string
	TargetID   string
	// TargetName is nil when the target is deleted or has no name of its own.
	TargetName *string
	Details    json.RawMessage
	CreatedAt  time.Time
}

// Log reads the entries.
type Log struct {
	q *auditdb.Queries
}

// NewLog returns the log stored in pool.
func NewLog(pool *pgxpool.Pool) *Log {
	return &Log{q: auditdb.New(pool)}
}

// List returns a page of the log, the newest entries first, and the position of
// the next page.
func (l *Log) List(ctx context.Context, before *page.Position, limit int32) ([]Entry, *page.Position, error) {
	params := auditdb.ListEntriesParams{MaxRows: limit + 1}
	if before != nil {
		params.BeforeID = &before.Score
	}
	rows, err := l.q.ListEntries(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list audit entries: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r auditdb.ListEntriesRow) page.Position {
		return page.Position{Score: r.ID, Time: r.CreatedAt}
	})
	names, err := l.targetNames(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	entries := make([]Entry, 0, len(rows))
	for _, r := range rows {
		entry := Entry{
			ID: r.ID, ActorID: r.ActorID, ActorName: r.ActorName, Action: r.Action,
			TargetType: r.TargetType, TargetID: r.TargetID, Details: r.Details, CreatedAt: r.CreatedAt,
		}
		if name, ok := names[r.TargetID]; ok {
			entry.TargetName = &name
		}
		entries = append(entries, entry)
	}
	return entries, next, nil
}

// targetNames returns the names of users and content by identifier. The details of the other targets have their names already.
func (l *Log) targetNames(ctx context.Context, rows []auditdb.ListEntriesRow) (map[string]string, error) {
	// An empty list is not NULL in the query.
	params := auditdb.ListTargetNamesParams{
		UserIds: []uuid.UUID{}, VideoIds: []uuid.UUID{}, CommentIds: []uuid.UUID{},
		ChannelIds: []uuid.UUID{}, PlaylistIds: []uuid.UUID{}, PostIds: []uuid.UUID{},
	}
	for _, r := range rows {
		id, err := uuid.Parse(r.TargetID)
		if err != nil {
			continue
		}
		switch r.TargetType {
		case "user":
			params.UserIds = append(params.UserIds, id)
		case "video", "subtitles": // subtitles are known by their video
			params.VideoIds = append(params.VideoIds, id)
		case "comment":
			params.CommentIds = append(params.CommentIds, id)
		case "channel":
			params.ChannelIds = append(params.ChannelIds, id)
		case "playlist":
			params.PlaylistIds = append(params.PlaylistIds, id)
		case "post":
			params.PostIds = append(params.PostIds, id)
		}
	}
	found, err := l.q.ListTargetNames(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list audit targets: %w", err)
	}
	names := make(map[string]string, len(found))
	for _, f := range found {
		names[f.ID.String()] = f.Name
	}
	return names, nil
}
