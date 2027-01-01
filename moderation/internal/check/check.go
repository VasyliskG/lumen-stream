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
	"github.com/VasyliskG/lumen-stream/moderation/internal/speech"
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
	// WithTranscript asks for the recognized words.
	WithTranscript bool
}

// Finding is a problem in one item. Positions start from 0.
type Finding struct {
	ItemPosition int
	Analyzer     string
	Category     string
	Confidence   float32
	Explanation  string
	RuleID       *uuid.UUID
	// Speech is set for findings about recognized speech.
	Speech *analysis.Moment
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
	// Transcript is set only by Create, when the client asks and something listened.
	Transcript *analysis.Transcript
	CreatedAt  time.Time
}

// Service checks content and stores the results.
type Service struct {
	pool       *pgxpool.Pool
	q          *checkdb.Queries
	files      *storage.Storage
	policy     *policy.Service
	dispatcher *analysis.Dispatcher
	skipImages bool
	skipAudio  bool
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
	// SkipAudio does the same for sound.
	SkipAudio bool
	Logger    *slog.Logger
}

// NewService returns a service that uses the given parts.
func NewService(d Deps) *Service {
	return &Service{
		pool: d.Pool, q: checkdb.New(d.Pool), files: d.Files, policy: d.Policy,
		dispatcher: d.Dispatcher, skipImages: d.SkipImages, skipAudio: d.SkipAudio, logger: d.Logger,
	}
}

// Create checks the content. A repeated idempotency key returns the first
// result, and the second value is false.
func (s *Service) Create(ctx context.Context, clientID uuid.UUID, in Input) (Check, bool, error) {
	result, isNew, err := s.create(ctx, clientID, in)
	if err != nil || !in.WithTranscript {
		return result, isNew, err
	}
	result.Transcript, err = s.transcript(ctx, result.ID)
	return result, isNew, err
}

func (s *Service) create(ctx context.Context, clientID uuid.UUID, in Input) (Check, bool, error) {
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
	report, err := s.dispatcher.Analyze(ctx, in.Items)
	if err != nil {
		if ctx.Err() == nil { // otherwise the client has left, and nothing is broken
			s.logger.ErrorContext(ctx, "content analysis failed", "client", clientID, "error", err)
		}
		return Check{}, false, ErrUnavailable
	}
	id := uuid.New()
	verdict, findings := s.judge(id, settings, in.Items, report)

	isNew, err := s.save(ctx, id, clientID, in, report.Transcripts, verdict, findings)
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

// ceiling returns the strictest verdict that an item of this kind may give. It is
// the only place that keeps sound from rejecting content: speech is recognized with
// mistakes, so a person has to listen.
func ceiling(kind analysis.Kind) policy.Verdict {
	if kind == analysis.KindAudio {
		return policy.VerdictReview
	}
	return policy.VerdictReject
}

// judge applies the rules and thresholds of the client. The strictest result
// becomes the verdict, within the ceiling of the item it is about.
func (s *Service) judge(
	id uuid.UUID, settings policy.Policy, items []analysis.Item, report analysis.Report,
) (policy.Verdict, []Finding) {
	verdict := policy.VerdictAllow
	var findings []Finding
	add := func(judged policy.Verdict, f Finding) {
		verdict = policy.Stricter(verdict, policy.Milder(judged, ceiling(items[f.ItemPosition].Kind)))
		findings = append(findings, f)
	}
	skipped := map[analysis.Kind]int{}
	for i, item := range items {
		if transcript, ok := report.Transcripts[i]; ok {
			matchSpeech(settings, i, transcript, add)
			continue
		}
		if item.Kind == analysis.KindText {
			for _, match := range settings.Match(item.Text) {
				add(match.Rule.Action, newRuleFinding(i, match))
			}
			continue // the rules read every text, so it never stays unchecked
		}
		if s.dispatcher.Covers(item.Kind) {
			continue
		}
		if item.Kind == analysis.KindImage && s.skipImages || item.Kind == analysis.KindAudio && s.skipAudio {
			skipped[item.Kind]++
			continue
		}
		// Nobody looked at the item, so a moderator has to. The confidence is 0
		// because it is not a sign of a problem.
		add(policy.VerdictReview, Finding{
			ItemPosition: i, Analyzer: dispatcherAnalyzer, Category: analysis.CategoryUnchecked,
			Explanation: fmt.Sprintf("no analyzer for the type %q", item.Kind),
		})
	}
	if n := skipped[analysis.KindImage]; n > 0 {
		s.logger.Warn("images pass without a check", "check", id, "images", n)
	}
	if skipped[analysis.KindAudio] > 0 {
		s.logger.Warn("sound passes without a check", "check", id)
	}
	for _, r := range report.Results {
		judged := settings.Judge(r.Category, r.Confidence)
		if r.Category == analysis.CategoryUnchecked { // no threshold may let it pass
			judged = policy.VerdictReview
		}
		add(judged, Finding{
			ItemPosition: r.Position, Analyzer: r.Analyzer, Category: r.Category,
			Confidence: r.Confidence, Explanation: r.Explanation, Speech: r.Moment,
		})
	}
	slices.SortStableFunc(findings, func(a, b Finding) int { return a.ItemPosition - b.ItemPosition })
	return verdict, findings
}

func newRuleFinding(position int, match policy.Match) Finding {
	return Finding{
		ItemPosition: position, Analyzer: rulesAnalyzer, Category: string(match.Rule.Kind),
		Confidence: 1, Explanation: match.Explanation, RuleID: &match.Rule.ID,
	}
}

// matchSpeech looks for the stop words of the client in the recognized speech. The
// phrase has some words around, because a moderator has to understand the context.
func matchSpeech(
	settings policy.Policy, position int, transcript analysis.Transcript, add func(policy.Verdict, Finding),
) {
	const around = 5
	words := transcript.Words()
	texts := make([]string, len(words))
	for i, w := range words {
		texts[i] = w.Text
	}
	for _, match := range settings.MatchSpeech(texts) {
		f := newRuleFinding(position, match.Match)
		f.Speech = analysis.NewMoment(words[match.First : match.Last+1])
		f.Speech.Phrase = strings.Join(texts[max(match.First-around, 0):min(match.Last+1+around, len(texts))], " ")
		f.Speech.IsExact = &match.IsExact
		add(match.Rule.Action, f)
	}
}

// save stores the images, the recognized speech and the result. The sound is not
// stored. It returns false if the key is already used.
func (s *Service) save(
	ctx context.Context, id, clientID uuid.UUID, in Input, transcripts map[int]analysis.Transcript,
	verdict policy.Verdict, findings []Finding,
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
		switch item.Kind {
		case analysis.KindText:
			row.Body = &item.Text
		case analysis.KindAudio:
			if transcript, ok := transcripts[i]; ok {
				text := transcript.String()
				row.Body = &text
				if row.Words, err = encodeTranscript(transcript); err != nil {
					return false, err
				}
			}
		default:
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
		if f.Speech != nil {
			start, end := milliseconds(f.Speech.Start), milliseconds(f.Speech.End)
			row.Phrase, row.StartMs, row.EndMs, row.IsExact = &f.Speech.Phrase, &start, &end, f.Speech.IsExact
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func milliseconds(d time.Duration) int32 {
	return int32(d.Milliseconds()) // #nosec G115 -- an excerpt has at most a minute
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
		s.logger.WarnContext(ctx, "images of a failed check may stay in the storage", "prefix", prefix, "error", err)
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
	hasAudio := false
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
		case analysis.KindAudio:
			if hasAudio { // several minutes of sound would not fit into the time of one request
				fields.Fail("items", "must have at most one audio item")
			}
			hasAudio = true
			if _, err := speech.Decode(item.Audio); err != nil {
				fields.Fail(field("data"), err.Error())
			}
		default:
			fields.Fail(field("kind"), "must be text, image or audio")
		}
	}
	return fields.Err()
}
