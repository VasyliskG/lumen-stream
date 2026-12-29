package check

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check/checkdb"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

// Item is a stored part of the content. Text is set for texts and recognized speech,
// and ImageURL, a signed link, for images.
type Item struct {
	Position int
	Label    string
	Kind     analysis.Kind
	Text     *string
	ImageURL *string
}

// Details is a check together with its content.
type Details struct {
	Check
	Items []Item
}

// Filter chooses checks of a client.
type Filter struct {
	// AwaitingDecision leaves only the queue of moderators, the oldest first.
	// Otherwise the newest checks come first.
	AwaitingDecision bool
	// IDs leaves only these checks; nil means any.
	IDs      []uuid.UUID
	Category string
	Cursor   string
	Limit    int32
}

// Page is a part of the list. NextCursor is nil on the last page.
type Page struct {
	Checks     []Details
	NextCursor *string
}

// List returns the checks of the client.
func (s *Service) List(ctx context.Context, clientID uuid.UUID, filter Filter) (Page, error) {
	var fields validation.Checker
	fields.Line("category", filter.Category, 0, 50)
	afterTime, afterID, ok := parseCursor(filter.Cursor)
	if !ok {
		fields.Fail("cursor", "is not valid")
	}
	if err := fields.Err(); err != nil {
		return Page{}, err
	}

	// One more row tells whether there is a next page.
	params := checkdb.ListChecksParams{
		ClientID: clientID, Ids: filter.IDs, Category: filter.Category, AfterTime: afterTime, AfterID: afterID, MaxRows: filter.Limit + 1,
	}
	var rows []checkdb.GetCheckRow
	if filter.AwaitingDecision {
		found, err := s.q.ListQueue(ctx, checkdb.ListQueueParams(params))
		if err != nil {
			return Page{}, fmt.Errorf("list queue: %w", err)
		}
		for _, row := range found {
			rows = append(rows, checkdb.GetCheckRow(row))
		}
	} else {
		found, err := s.q.ListChecks(ctx, params)
		if err != nil {
			return Page{}, fmt.Errorf("list checks: %w", err)
		}
		for _, row := range found {
			rows = append(rows, checkdb.GetCheckRow(row))
		}
	}

	var page Page
	if len(rows) > int(filter.Limit) {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next := newCursor(last.CreatedAt, last.ID)
		page.NextCursor = &next
	}
	checks, err := s.complete(ctx, rows)
	if err != nil {
		return Page{}, err
	}
	items, err := s.items(ctx, rows)
	if err != nil {
		return Page{}, err
	}
	for _, c := range checks {
		page.Checks = append(page.Checks, Details{Check: c, Items: items[c.ID]})
	}
	return page, nil
}

// complete adds findings and decisions to the checks.
func (s *Service) complete(ctx context.Context, rows []checkdb.GetCheckRow) ([]Check, error) {
	ids := checkIDs(rows)
	findingRows, err := s.q.ListFindings(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list findings: %w", err)
	}
	findings := map[uuid.UUID][]Finding{}
	for _, f := range findingRows {
		finding := Finding{
			ItemPosition: int(f.ItemPosition), Analyzer: f.Analyzer, Category: f.Category,
			Confidence: f.Confidence, Explanation: f.Explanation, RuleID: f.RuleID,
		}
		if f.Phrase != nil && f.StartMs != nil && f.EndMs != nil {
			finding.Speech = &analysis.Moment{
				Phrase: *f.Phrase, IsExact: f.IsExact,
				Start: time.Duration(*f.StartMs) * time.Millisecond, End: time.Duration(*f.EndMs) * time.Millisecond,
			}
		}
		findings[f.CheckID] = append(findings[f.CheckID], finding)
	}
	decisionRows, err := s.q.ListDecisions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list decisions: %w", err)
	}
	decisions := map[uuid.UUID]*Decision{}
	for _, d := range decisionRows {
		decisions[d.CheckID] = &Decision{
			DecisionInput: DecisionInput{Outcome: policy.Verdict(d.Outcome), Reason: d.Reason, ModeratorRef: d.ModeratorRef},
			CreatedAt:     d.CreatedAt,
		}
	}
	checks := make([]Check, 0, len(rows))
	for _, row := range rows {
		checks = append(checks, Check{
			ID: row.ID, Reference: row.Reference, Verdict: policy.Verdict(row.Verdict),
			Findings: findings[row.ID], Decision: decisions[row.ID], CreatedAt: row.CreatedAt,
		})
	}
	return checks, nil
}

func (s *Service) items(ctx context.Context, rows []checkdb.GetCheckRow) (map[uuid.UUID][]Item, error) {
	itemRows, err := s.q.ListItems(ctx, checkIDs(rows))
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	items := map[uuid.UUID][]Item{}
	for _, row := range itemRows {
		item := Item{Position: int(row.Position), Label: row.Label, Kind: analysis.Kind(row.Kind), Text: row.Body}
		if row.ImageKey != nil {
			link, err := s.files.URL(ctx, *row.ImageKey, imageURLTTL)
			if err != nil {
				return nil, err
			}
			item.ImageURL = &link
		}
		items[row.CheckID] = append(items[row.CheckID], item)
	}
	return items, nil
}

func checkIDs(rows []checkdb.GetCheckRow) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// newCursor points to the last check of a page.
func newCursor(createdAt time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d.%s", createdAt.UnixMicro(), id))
}

// parseCursor reads a cursor. An empty one means the first page.
func parseCursor(cursor string) (*time.Time, *uuid.UUID, bool) {
	if cursor == "" {
		return nil, nil, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, nil, false
	}
	first, second, _ := strings.Cut(string(raw), ".")
	micros, timeErr := strconv.ParseInt(first, 10, 64)
	id, idErr := uuid.Parse(second)
	if timeErr != nil || idErr != nil {
		return nil, nil, false
	}
	createdAt := time.UnixMicro(micros)
	return &createdAt, &id, true
}
