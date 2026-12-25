// Package check decides what to do with content and keeps the results together
// with the decisions of moderators.
package check

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check/checkdb"
	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/storage"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

// Limits of the contract.
const (
	MaxItems      = 20
	MaxImageBytes = 2_000_000

	maxTextChars = 20_000
)

const (
	// A moderator may look at the queue for a while before opening an image.
	imageURLTTL = time.Hour
	// cleanupTimeout bounds the work that goes on after the client has left.
	cleanupTimeout = 10 * time.Second
)

// Origin of the findings that no analyzer makes.
const (
	rulesAnalyzer      = "rules"
	dispatcherAnalyzer = "dispatcher"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound    = errors.New("check not found")
	ErrNoDecision  = errors.New("only a check with the review verdict takes a decision")
	ErrDecided     = errors.New("the check already has another decision")
	ErrUnavailable = errors.New("the content cannot be analysed now, try again later")
)

var imageTypes = []string{"image/jpeg", "image/png", "image/webp"}

// Input is the content to check.
type Input struct {
	IdempotencyKey string
	Reference      *string
	Items          []analysis.Item
}

// Finding is a problem in one item. Positions start from 0.
type Finding struct {
	ItemPosition int
	Analyzer     string
	Category     string
	Confidence   float32
	Explanation  string
	RuleID       *uuid.UUID
}

// DecisionInput is what a moderator decided.
type DecisionInput struct {
	Outcome      policy.Verdict
	Reason       string
	ModeratorRef string
}

// Decision is a stored decision. It overrides the verdict.
type Decision struct {
	DecisionInput
	CreatedAt time.Time
}

// Check is the result of a check.
type Check struct {
	ID        uuid.UUID
	Reference *string
	Verdict   policy.Verdict
	Findings  []Finding
	Decision  *Decision
	CreatedAt time.Time
}

// Service checks content and stores the results.
type Service struct {
	pool       *pgxpool.Pool
	q          *checkdb.Queries
	files      *storage.Storage
	policy     *policy.Service
	dispatcher *analysis.Dispatcher
	skipImages bool
	logger     *slog.Logger
}

// Deps are the parts the service works with.
type Deps struct {
	Pool       *pgxpool.Pool
	Files      *storage.Storage
	Policy     *policy.Service
	Dispatcher *analysis.Dispatcher
	// SkipImages lets images pass when no analyzer understands them. It is meant
	// for local development only.
	SkipImages bool
	Logger     *slog.Logger
}

// NewService returns a service that uses the given parts.
func NewService(d Deps) *Service {
	return &Service{
		pool: d.Pool, q: checkdb.New(d.Pool), files: d.Files, policy: d.Policy,
		dispatcher: d.Dispatcher, skipImages: d.SkipImages, logger: d.Logger,
	}
}

// Create checks the content. A repeated idempotency key returns the first
// result, and the second value is false.
func (s *Service) Create(ctx context.Context, clientID uuid.UUID, in Input) (Check, bool, error) {
	if err := validate(in); err != nil {
		return Check{}, false, err
	}
	earlier, err := s.findByKey(ctx, clientID, in.IdempotencyKey)
	if !errors.Is(err, ErrNotFound) {
		return earlier, false, err
	}

	settings, err := s.policy.Policy(ctx, clientID)
	if err != nil {
		return Check{}, false, err
	}
	results, err := s.dispatcher.Analyze(ctx, in.Items)
	if err != nil {
		if ctx.Err() == nil { // otherwise the client has left, and nothing is broken
			s.logger.Error("content analysis failed", "client", clientID, "error", err)
		}
		return Check{}, false, ErrUnavailable
	}
	id := uuid.New()
	verdict, findings := s.judge(id, settings, in.Items, results)

	isNew, err := s.save(ctx, id, clientID, in, verdict, findings)
	if err != nil {
		return Check{}, false, err
	}
	if !isNew { // the same request was handled at the same time and was faster
		earlier, err := s.findByKey(ctx, clientID, in.IdempotencyKey)
		return earlier, false, err
	}
	created, err := s.Get(ctx, clientID, id)
	return created, true, err
}

// Get returns a check of the client.
func (s *Service) Get(ctx context.Context, clientID, id uuid.UUID) (Check, error) {
	row, err := s.q.GetCheck(ctx, checkdb.GetCheckParams{ID: id, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Check{}, ErrNotFound
	}
	if err != nil {
		return Check{}, fmt.Errorf("read check: %w", err)
	}
	checks, err := s.complete(ctx, []checkdb.GetCheckRow{row})
	if err != nil {
		return Check{}, err
	}
	return checks[0], nil
}

// Decide stores the decision of a moderator. Only the same decision can be
// repeated.
func (s *Service) Decide(ctx context.Context, clientID, id uuid.UUID, in DecisionInput) (Check, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.ModeratorRef = strings.TrimSpace(in.ModeratorRef)
	var fields validation.Checker
	if in.Outcome != policy.VerdictAllow && in.Outcome != policy.VerdictReject {
		fields.Fail("outcome", "must be allow or reject")
	}
	fields.Text("reason", in.Reason, 1, 1000)
	fields.Line("moderatorRef", in.ModeratorRef, 1, 200)
	if err := fields.Err(); err != nil {
		return Check{}, err
	}

	found, err := s.Get(ctx, clientID, id)
	if err != nil {
		return Check{}, err
	}
	if found.Verdict != policy.VerdictReview {
		return Check{}, ErrNoDecision
	}
	if _, err := s.q.CreateDecision(ctx, checkdb.CreateDecisionParams{
		CheckID: id, Outcome: string(in.Outcome), Reason: in.Reason, ModeratorRef: in.ModeratorRef,
	}); err != nil {
		return Check{}, fmt.Errorf("save decision: %w", err)
	}
	// Another moderator may have been faster, so compare with what is stored.
	if found, err = s.Get(ctx, clientID, id); err != nil {
		return Check{}, err
	}
	if found.Decision == nil || found.Decision.DecisionInput != in {
		return Check{}, ErrDecided
	}
	return found, nil
}

func (s *Service) findByKey(ctx context.Context, clientID uuid.UUID, key string) (Check, error) {
	id, err := s.q.FindByKey(ctx, checkdb.FindByKeyParams{ClientID: clientID, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return Check{}, ErrNotFound
	}
	if err != nil {
		return Check{}, fmt.Errorf("find check: %w", err)
	}
	return s.Get(ctx, clientID, id)
}

// judge applies the rules and thresholds of the client. The strictest result
// becomes the verdict.
func (s *Service) judge(
	id uuid.UUID, settings policy.Policy, items []analysis.Item, results []analysis.Result,
) (policy.Verdict, []Finding) {
	verdict := policy.VerdictAllow
	var findings []Finding
	skipped := 0
	for i, item := range items {
		if item.Kind == analysis.KindText {
			for _, match := range settings.Match(item.Text) {
				verdict = policy.Stricter(verdict, match.Rule.Action)
				findings = append(findings, Finding{
					ItemPosition: i, Analyzer: rulesAnalyzer, Category: string(match.Rule.Kind),
					Confidence: 1, Explanation: match.Explanation, RuleID: &match.Rule.ID,
				})
			}
			continue // the rules read every text, so it never stays unchecked
		}
		if s.dispatcher.Covers(item.Kind) {
			continue
		}
		if item.Kind == analysis.KindImage && s.skipImages {
			skipped++
			continue
		}
		// Nobody looked at the item, so a moderator has to. The confidence is 0
		// because it is not a sign of a problem.
		verdict = policy.Stricter(verdict, policy.VerdictReview)
		findings = append(findings, Finding{
			ItemPosition: i, Analyzer: dispatcherAnalyzer, Category: analysis.CategoryUnchecked,
			Explanation: fmt.Sprintf("no analyzer for the type %q", item.Kind),
		})
	}
	if skipped > 0 {
		s.logger.Warn("images pass without a check", "check", id, "images", skipped)
	}
	for _, r := range results {
		judged := settings.Judge(r.Category, r.Confidence)
		if r.Category == analysis.CategoryUnchecked { // no threshold may let it pass
			judged = policy.VerdictReview
		}
		verdict = policy.Stricter(verdict, judged)
		findings = append(findings, Finding{
			ItemPosition: r.Position, Analyzer: r.Analyzer, Category: r.Category,
			Confidence: r.Confidence, Explanation: r.Explanation,
		})
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return a.ItemPosition - b.ItemPosition })
	return verdict, findings
}

// save stores the images and the result. It returns false if the key is already
// used.
func (s *Service) save(
	ctx context.Context, id, clientID uuid.UUID, in Input, verdict policy.Verdict, findings []Finding,
) (isNew bool, err error) {
	prefix := clientID.String() + "/" + id.String() + "/"
	hasImages := slices.ContainsFunc(in.Items, func(item analysis.Item) bool { return item.Kind == analysis.KindImage })
	defer func() {
		if hasImages && !isNew {
			s.removeImages(ctx, id, prefix)
		}
	}()

	items := make([]checkdb.AddItemsParams, 0, len(in.Items))
	for i, item := range in.Items {
		row := checkdb.AddItemsParams{CheckID: id, Position: int16(i), Label: item.Label, Kind: string(item.Kind)} //nolint:gosec // at most MaxItems
		if item.Kind == analysis.KindText {
			row.Body = &item.Text
		} else {
			key := fmt.Sprintf("%s%d", prefix, i)
			if err := s.files.Put(ctx, key, http.DetectContentType(item.Image), item.Image); err != nil {
				return false, err
			}
			row.ImageKey = &key
		}
		items = append(items, row)
	}

	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.CreateCheck(ctx, checkdb.CreateCheckParams{
			ID: id, ClientID: clientID, IdempotencyKey: in.IdempotencyKey, Reference: in.Reference, Verdict: string(verdict),
		})
		if err != nil {
			return fmt.Errorf("save check: %w", err)
		}
		if n == 0 {
			return nil
		}
		if _, err := q.AddItems(ctx, items); err != nil {
			return fmt.Errorf("save items: %w", err)
		}
		rows, err := findingRows(ctx, q, id, findings)
		if err != nil {
			return err
		}
		if _, err := q.AddFindings(ctx, rows); err != nil {
			return fmt.Errorf("save findings: %w", err)
		}
		isNew = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return isNew, nil
}

// findingRows drops the links to rules that were deleted during the analysis.
func findingRows(ctx context.Context, q *checkdb.Queries, id uuid.UUID, findings []Finding) ([]checkdb.AddFindingsParams, error) {
	var ids []uuid.UUID
	for _, f := range findings {
		if f.RuleID != nil {
			ids = append(ids, *f.RuleID)
		}
	}
	existing, err := q.LockRules(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("lock rules: %w", err)
	}
	rows := make([]checkdb.AddFindingsParams, 0, len(findings))
	for _, f := range findings {
		row := checkdb.AddFindingsParams{
			CheckID: id, ItemPosition: int16(f.ItemPosition), Analyzer: f.Analyzer, Category: f.Category, //nolint:gosec // at most MaxItems
			Confidence: f.Confidence, Explanation: f.Explanation,
		}
		if f.RuleID != nil && slices.Contains(existing, *f.RuleID) {
			row.RuleID = f.RuleID
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// removeImages deletes the images of a check that was not stored. It works even
// if the client has left. A lost connection can hide a successful commit, so the
// database is asked first.
func (s *Service) removeImages(ctx context.Context, id uuid.UUID, prefix string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	exists, err := s.q.CheckExists(ctx, id)
	if exists {
		return
	}
	var keys []string
	if err == nil {
		keys, err = s.files.Keys(ctx, prefix)
	}
	for _, key := range keys {
		err = errors.Join(err, s.files.Delete(ctx, key))
	}
	if err != nil {
		s.logger.Warn("images of a failed check may stay in the storage", "prefix", prefix, "error", err)
	}
}

func validate(in Input) error {
	var fields validation.Checker
	fields.Line("Idempotency-Key", in.IdempotencyKey, 1, 200)
	if in.Reference != nil {
		fields.Line("reference", *in.Reference, 0, 200)
	}
	if len(in.Items) < 1 || len(in.Items) > MaxItems {
		fields.Fail("items", fmt.Sprintf("must have 1 to %d items", MaxItems))
	}
	for i, item := range in.Items {
		field := func(name string) string { return fmt.Sprintf("items.%d.%s", i, name) }
		fields.Line(field("label"), item.Label, 0, 50)
		switch item.Kind {
		case analysis.KindText:
			fields.Text(field("text"), item.Text, 1, maxTextChars)
		case analysis.KindImage:
			if len(item.Image) > MaxImageBytes {
				fields.Fail(field("data"), fmt.Sprintf("must be at most %d bytes before encoding", MaxImageBytes))
			}
			if !slices.Contains(imageTypes, http.DetectContentType(item.Image)) {
				fields.Fail(field("data"), "must be a JPEG, PNG or WebP image")
			}
		default:
			fields.Fail(field("kind"), "must be text or image")
		}
	}
	return fields.Err()
}
