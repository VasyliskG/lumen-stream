package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	maxReasonChars = 1000
	// A moderator waits for the answer, so the limit is shorter than for checks.
	queueTimeout = 10 * time.Second
	// applyTimeout bounds the work that goes on after the moderator has left.
	applyTimeout = 10 * time.Second
	// postImageTTL is as long as the links of the service to the frames live.
	postImageTTL = time.Hour
)

// Errors that callers are expected to handle.
var (
	ErrCheckNotFound = errors.New("check not found")
	ErrNotInQueue    = errors.New("the content has changed or already has a decision")
	ErrUnavailable   = errors.New("the moderation service is unavailable")
)

// ContentType tells what a check is about.
type ContentType string

// Content that goes through moderation.
const (
	ContentVideo    ContentType = "video"
	ContentComment  ContentType = "comment"
	ContentChannel  ContentType = "channel"
	ContentPlaylist ContentType = "playlist"
	// ContentSubtitles has the identifier of its video.
	ContentSubtitles ContentType = "subtitles"
	ContentPost      ContentType = "post"
)

// Author is the user who published the content.
type Author struct {
	ID          uuid.UUID
	DisplayName string
}

// LabeledText is a text part of the content, for example the title.
type LabeledText struct {
	Label string
	Text  string
}

// QueueFinding is a problem in the part of the content with this label.
type QueueFinding struct {
	Label       string
	Analyzer    string
	Category    string
	Confidence  float64
	Explanation string
	// Speech has its times from the start of the video.
	Speech *Speech
}

// QueueItem is content that waits for a moderator.
type QueueItem struct {
	ID          uuid.UUID // of the check or of the case
	Source      Source
	ContentType ContentType
	ContentID   uuid.UUID
	// ContentVersion is the version that the item shows.
	ContentVersion int32
	VideoID        *uuid.UUID // for a comment, the video above it, for subtitles, their video; otherwise nil
	PostID         *uuid.UUID // the post itself or the post above the comment
	Author         Author
	Texts          []LabeledText
	FrameURLs      []string
	Findings       []QueueFinding
	Note           *string       // why there was no automatic check, or why it was not enough
	Reports        *QueueReports // nil without open reports
	Appeal         *QueueAppeal  // only for an appeal
	// HasDetails is false when the service does not answer, so there may be
	// findings and frames that are not shown.
	HasDetails bool
	// CanDecide is false when another moderator has to decide.
	CanDecide bool
	CreatedAt time.Time
}

// QueueFilter selects a part of the queue. Empty fields mean any.
type QueueFilter struct {
	Category string
	Source   Source
}

// Queue shows moderators the content that waits for them and applies their
// decisions.
type Queue struct {
	pool   *pgxpool.Pool
	q      *moderationdb.Queries
	files  *storage.Storage
	client *Client
	logger *slog.Logger
}

// NewQueue returns the queue of the platform. Without a client the items have no
// findings, and only reports and appeals can be decided.
func NewQueue(pool *pgxpool.Pool, files *storage.Storage, client *Client, logger *slog.Logger) *Queue {
	return &Queue{pool: pool, q: moderationdb.New(pool), files: files, client: client, logger: logger}
}

// List returns the content that waits for a decision, the oldest first, and the
// position of the next page. Reports and appeals can be decided without the
// moderation service, so its failure only takes the details away.
func (s *Queue) List(
	ctx context.Context, moderatorID uuid.UUID, filter QueueFilter, after *page.Position, limit int32,
) ([]QueueItem, *page.Position, error) {
	var fields validation.Checker
	fields.Line("category", filter.Category, 0, 50)
	switch filter.Source {
	case "", SourceCheck, SourceReport, SourceAppeal:
	default:
		fields.Fail("source", "must be check, report or appeal")
	}
	if err := fields.Err(); err != nil {
		return nil, nil, err
	}
	params := moderationdb.ListQueueParams{Category: filter.Category, Source: string(filter.Source), MaxRows: limit + 1}
	if after != nil {
		params.AfterID, params.AfterTime = &after.ID, &after.Time
	}
	rows, err := s.q.ListQueue(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list queue: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r moderationdb.ListQueueRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})

	audio, err := s.suspiciousAudio(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	checks, err := s.details(ctx, rows, audio)
	hasDetails := err == nil
	if err != nil && !errors.Is(err, ErrUnavailable) {
		return nil, nil, err
	}
	items := make([]QueueItem, 0, len(rows))
	for _, r := range rows {
		item := toQueueItem(r)
		var excerpts []moderationdb.ListSuspiciousAudioRow
		if r.CheckID != nil {
			excerpts = audio[*r.CheckID]
		}
		item.HasDetails = hasDetails || r.ExternalID == nil && len(excerpts) == 0
		if r.ExternalID != nil && hasDetails {
			if check, ok := checks[*r.ExternalID]; ok {
				item.addDetails(check)
			} else {
				s.logger.WarnContext(ctx, "the moderation service does not know a check", "check", r.ID, "external", *r.ExternalID)
			}
		}
		for _, excerpt := range excerpts {
			if check, ok := checks[excerpt.ExternalID]; ok {
				item.addAudio(check, int64(excerpt.StartMs))
			}
		}
		if item.ContentType == ContentPost {
			if item.FrameURLs, err = s.postImages(ctx, r.ImageIds); err != nil {
				return nil, nil, err
			}
		}
		items = append(items, item)
	}
	if err := s.addCases(ctx, moderatorID, rows, items); err != nil {
		return nil, nil, err
	}
	return items, next, nil
}

// postImages returns links to the images of a post. The service forgets the images that it
// has allowed, and a moderator needs them for a report too.
func (s *Queue) postImages(ctx context.Context, ids []uuid.UUID) ([]string, error) {
	urls := make([]string, 0, len(ids))
	for _, id := range ids {
		url, err := s.files.DownloadURL(ctx, post.ImageKey(id), postImageTTL)
		if err != nil {
			return nil, err
		}
		urls = append(urls, url)
	}
	return urls, nil
}

// maxShownExcerpts bounds the requests for one page. A video that swears for hours
// needs no more examples.
const maxShownExcerpts = 10

// suspiciousAudio returns the first excerpts to hear by the ID of the check.
func (s *Queue) suspiciousAudio(
	ctx context.Context, rows []moderationdb.ListQueueRow,
) (map[uuid.UUID][]moderationdb.ListSuspiciousAudioRow, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		if r.CheckID != nil {
			ids = append(ids, *r.CheckID)
		}
	}
	found, err := s.q.ListSuspiciousAudio(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list the checks of sound: %w", err)
	}
	audio := map[uuid.UUID][]moderationdb.ListSuspiciousAudioRow{}
	for _, excerpt := range found {
		if len(audio[excerpt.CheckID]) < maxShownExcerpts {
			audio[excerpt.CheckID] = append(audio[excerpt.CheckID], excerpt)
		}
	}
	return audio, nil
}

// details asks the service about all checks of a page with as few requests as
// possible: the limit of requests is shared with the worker.
func (s *Queue) details(
	ctx context.Context, rows []moderationdb.ListQueueRow, audio map[uuid.UUID][]moderationdb.ListSuspiciousAudioRow,
) (map[uuid.UUID]CheckDetails, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		if r.ExternalID != nil {
			ids = append(ids, *r.ExternalID)
		}
	}
	for _, excerpts := range audio {
		for _, excerpt := range excerpts {
			ids = append(ids, excerpt.ExternalID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if s.client == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	checks := make(map[uuid.UUID]CheckDetails, len(ids))
	for part := range slices.Chunk(ids, maxListIDs) {
		found, err := s.client.List(ctx, part)
		if err != nil {
			return nil, unavailable(ctx, s.logger, err)
		}
		maps.Copy(checks, found)
	}
	return checks, nil
}

// unavailable hides the reason from the moderator and keeps it in the log.
func unavailable(ctx context.Context, logger *slog.Logger, err error) error {
	if !errors.Is(ctx.Err(), context.Canceled) { // otherwise the moderator has left, and nothing is broken
		logger.ErrorContext(ctx, "moderation request failed", "error", err)
	}
	return ErrUnavailable
}

// toQueueItem describes the content with the data of the platform. The service
// replaces the texts with the ones it has checked.
func toQueueItem(r moderationdb.ListQueueRow) QueueItem {
	item := QueueItem{
		ID: r.ID, Source: Source(r.Source), ContentVersion: r.CurrentVersion, VideoID: r.VideoID,
		Author: Author{ID: r.AuthorID, DisplayName: r.AuthorName}, CreatedAt: r.CreatedAt,
	}
	if item.Source == SourceCheck {
		item.Note = r.Reason
	}
	item.ContentType, item.ContentID = contentOf(r.VideoID, r.CommentID, r.ChannelID, r.PlaylistID, r.SubtitlesID, r.PostID)
	if item.ContentType == ContentPost {
		item.PostID = r.PostID
		item.Texts = []LabeledText{{labelPost, r.Body}}
		for _, option := range r.Options {
			item.Texts = append(item.Texts, LabeledText{labelOption, option})
		}
		return item
	}
	if item.ContentType == ContentComment {
		item.PostID = r.CommentPostID
		item.Texts = []LabeledText{{labelComment, r.Body}}
		return item
	}
	if item.ContentType == ContentSubtitles {
		item.Texts = []LabeledText{{labelSubtitles, r.Body}}
		return item
	}
	item.Texts = []LabeledText{{labelTitle, r.Title}}
	if r.Description != "" {
		item.Texts = append(item.Texts, LabeledText{labelDescription, r.Description})
	}
	if len(r.Tags) > 0 {
		item.Texts = append(item.Texts, LabeledText{labelTags, strings.Join(r.Tags, ", ")})
	}
	return item
}

// contentOf tells what a check is about. The row of a comment or of subtitles may have
// its video too, otherwise only one identifier is set.
func contentOf(videoID, commentID, channelID, playlistID, subtitlesID, postID *uuid.UUID) (ContentType, uuid.UUID) {
	switch {
	case commentID != nil:
		return ContentComment, *commentID
	case channelID != nil:
		return ContentChannel, *channelID
	case playlistID != nil:
		return ContentPlaylist, *playlistID
	case subtitlesID != nil:
		return ContentSubtitles, *subtitlesID
	case postID != nil:
		return ContentPost, *postID
	default:
		return ContentVideo, *videoID
	}
}

func (item *QueueItem) addDetails(check CheckDetails) {
	item.Texts = nil
	labels := make(map[int]string, len(check.Items))
	for _, part := range check.Items {
		labels[part.Position] = part.Label
		if part.Text != nil {
			item.Texts = append(item.Texts, LabeledText{part.Label, *part.Text})
		}
		if part.ImageURL != nil {
			item.FrameURLs = append(item.FrameURLs, *part.ImageURL)
		}
	}
	for _, f := range check.Findings {
		item.Findings = append(item.Findings, QueueFinding{
			Label: labels[f.ItemPosition], Analyzer: f.Analyzer, Category: f.Category,
			Confidence: f.Confidence, Explanation: f.Explanation,
		})
	}
}

// addAudio adds what was heard in an excerpt. The excerpts overlap, so the same
// words may come twice.
func (item *QueueItem) addAudio(check CheckDetails, startMs int64) {
	const sameMoment = 1000
	for _, f := range check.Findings {
		added := QueueFinding{
			Label: labelAudio, Analyzer: f.Analyzer, Category: f.Category,
			Confidence: f.Confidence, Explanation: f.Explanation,
		}
		if f.Speech != nil {
			speech := *f.Speech
			speech.StartMs += startMs
			speech.EndMs += startMs
			added.Speech = &speech
		}
		if !slices.ContainsFunc(item.Findings, func(old QueueFinding) bool {
			return old.Label == labelAudio && old.Category == added.Category && old.Explanation == added.Explanation &&
				(old.Speech == nil) == (added.Speech == nil) &&
				(old.Speech == nil || max(old.Speech.StartMs-added.Speech.StartMs, added.Speech.StartMs-old.Speech.StartMs) < sameMoment)
		}) {
			item.Findings = append(item.Findings, added)
		}
	}
}

// Decide publishes or rejects the content of a check. The service gets the
// decision first, because it keeps the examples for training. If the next step
// fails, a repeated call finishes the work. When the service already has another
// decision, that one is applied, and the answer is ErrNotInQueue.
//
// Reports and appeals are decided only on the platform, see decideCase. The seen
// version is the one that the moderator had on the screen.
func (s *Queue) Decide(ctx context.Context, moderatorID, id uuid.UUID, outcome Verdict, reason string, seenVersion int32) error {
	wanted := Decision{Outcome: outcome, Reason: strings.TrimSpace(reason), ModeratorRef: moderatorID.String()}
	if err := wanted.clean(); err != nil {
		return err
	}
	found, err := s.q.GetCase(ctx, id)
	if err == nil {
		return s.decideCase(ctx, moderatorID, id, found, wanted, seenVersion)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("get case: %w", err)
	}
	check, err := s.q.GetCheck(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCheckNotFound
	}
	if err != nil {
		return fmt.Errorf("get check: %w", err)
	}
	audio, err := s.q.ListSuspiciousAudio(ctx, []uuid.UUID{id})
	if err != nil {
		return fmt.Errorf("list the checks of sound: %w", err)
	}
	isStoredInService := check.ExternalID != nil && !check.IsPlatformReview
	if s.client == nil && (isStoredInService || len(audio) > 0) {
		return ErrUnavailable
	}
	// The service must not get a decision about content that is gone.
	if err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := lockWaiting(ctx, q, id, check); err != nil {
			return err
		}
		// Only here: a decision that the service already has must be applied.
		return checkInvolved(ctx, q, moderatorID, check.AuthorID, nil)
	}); err != nil {
		return err
	}

	stored := wanted
	callCtx, cancelCalls := context.WithTimeout(ctx, queueTimeout)
	defer cancelCalls()
	if isStoredInService {
		stored, err = s.client.Decide(callCtx, *check.ExternalID, wanted)
		if errors.Is(err, errUnknownCheck) {
			// The content would wait forever, so the platform decides alone.
			s.logger.WarnContext(ctx, "the decision is not saved in the moderation service", "check", id, "error", err)
			stored = wanted
		} else if err != nil {
			return unavailable(ctx, s.logger, err)
		}
	}
	if err := s.decideAudio(callCtx, id, audio, stored); err != nil {
		return unavailable(ctx, s.logger, err)
	}
	// The service has the decision, so a closed browser must not stop the rest.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), applyTimeout)
	defer cancel()
	err = s.apply(ctx, id, check, stored, moderatorID)
	if stored != wanted && err == nil {
		return ErrNotInQueue
	}
	if errors.Is(err, ErrNotInQueue) && stored == wanted && (isStoredInService || len(audio) > 0) {
		// A parallel request may have applied this decision from the service.
		current, readErr := s.q.GetCheck(ctx, id)
		if readErr == nil && current.Status == checkStatus(wanted.Outcome) {
			return nil
		}
	}
	return err
}

// decideAudio gives the decision about the video to the checks of its sound. They
// are examples too, but the result does not depend on them, so another decision or a
// lost check stops nothing.
func (s *Queue) decideAudio(
	ctx context.Context, id uuid.UUID, audio []moderationdb.ListSuspiciousAudioRow, decision Decision,
) error {
	for _, excerpt := range audio {
		stored, err := s.client.Decide(ctx, excerpt.ExternalID, decision)
		if errors.Is(err, errUnknownCheck) || err == nil && stored != decision {
			s.logger.WarnContext(ctx, "the decision about the sound is not saved in the moderation service",
				"check", id, "external", excerpt.ExternalID, "error", err)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// clean checks the input and adds the default reason.
func (d *Decision) clean() error {
	var fields validation.Checker
	switch d.Outcome {
	case VerdictAllow:
		if d.Reason == "" {
			d.Reason = reasonAllowed
			return nil
		}
	case VerdictReject:
	default:
		fields.Fail("outcome", "must be allow or reject")
	}
	fields.Length("reason", d.Reason, 1, maxReasonChars)
	// The page would show another text instead of these words.
	if slices.Contains(reasonCodes(), d.Reason) {
		fields.Fail("reason", "is a code of an automatic reason")
	}
	return fields.Err()
}

// setVerdict saves the result in the content that was locked for it. The author
// of an approved appeal gets an answer to it instead of the usual news.
type setVerdict func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, isAppeal bool) error

// lockedContent is the current state of the content of a check or a case.
type lockedContent struct {
	status  string
	version int32
	set     setVerdict
}

// lockWaiting locks the content and returns ErrNotInQueue unless this check
// still waits for a moderator. The worker and the authors lock the content
// before they change its checks, so the lock protects the check too.
func lockWaiting(
	ctx context.Context, q *moderationdb.Queries, id uuid.UUID, check moderationdb.GetCheckRow,
) (setVerdict, error) {
	content, err := lockContent(ctx, q, checkTarget(check), SourceCheck)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCheckNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock content: %w", err)
	}
	locked, err := q.GetCheck(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get locked check: %w", err)
	}
	if content.status != checkReview || content.version != check.ContentVersion || locked.Status != checkReview {
		return nil, ErrNotInQueue
	}
	return content.set, nil
}

func checkTarget(check moderationdb.GetCheckRow) target {
	return target{check.VideoID, check.CommentID, check.ChannelID, check.PlaylistID, check.SubtitlesID, check.PostID}
}

// lockContent locks what a check or a case is about. A report about a post needs the
// version that others see, everything else needs the newest one.
func lockContent(ctx context.Context, q *moderationdb.Queries, about target, source Source) (lockedContent, error) {
	kind, id := about.content()
	switch kind {
	case ContentComment:
		found, err := q.LockComment(ctx, id)
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, _ bool) error {
			status := comment.StatusRejected
			if verdict == VerdictAllow {
				status = comment.StatusPublished
			}
			return setCommentStatus(ctx, tx, q, id, found, status)
		}
		return lockedContent{found.Status, found.ContentVersion, set}, err
	case ContentChannel:
		found, err := q.LockChannel(ctx, id)
		event := outbox.ChannelEvent{ChannelID: id, ContentVersion: found.ContentVersion}
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, _ bool) error {
			return setChannelVerdict(ctx, tx, q, event, verdict)
		}
		return lockedContent{found.Status, found.ContentVersion, set}, err
	case ContentPlaylist:
		found, err := q.LockPlaylist(ctx, id)
		event := outbox.PlaylistEvent{PlaylistID: id, ContentVersion: found.ContentVersion}
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, _ bool) error {
			return setPlaylistVerdict(ctx, tx, q, event, verdict)
		}
		return lockedContent{found.Status, found.ContentVersion, set}, err
	case ContentPost:
		found, err := q.LockPost(ctx, id)
		status, version := found.Status, found.ContentVersion
		if source == SourceReport {
			status, version = contentHidden, 0
			if found.PublishedVersion != nil {
				status, version = contentPublished, *found.PublishedVersion
			}
		}
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, isAppeal bool) error {
			return setPostVerdict(ctx, tx, q, id, found, version, verdict, isAppeal)
		}
		return lockedContent{status, version, set}, err
	case ContentSubtitles:
		found, err := q.LockSubtitles(ctx, id)
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, _ bool) error {
			return setSubtitlesVerdict(ctx, tx, q, id, verdict)
		}
		return lockedContent{found.Status, found.ContentVersion, set}, err
	default:
		found, err := q.LockVideo(ctx, id)
		set := func(ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, verdict Verdict, isAppeal bool) error {
			status := video.StatusRejected
			if verdict == VerdictAllow {
				status = video.StatusPublished
			}
			return setVideoStatus(ctx, tx, q, id, found, status, isAppeal)
		}
		return lockedContent{found.Status, found.ContentVersion, set}, err
	}
}

func (s *Queue) apply(
	ctx context.Context, id uuid.UUID, check moderationdb.GetCheckRow, decision Decision, appliedBy uuid.UUID,
) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		set, err := lockWaiting(ctx, q, id, check)
		if err != nil {
			return err
		}
		if err := q.DecideCheck(ctx, moderationdb.DecideCheckParams{
			ID: id, Status: checkStatus(decision.Outcome), Reason: &decision.Reason, DecidedBy: decision.moderatorID(),
		}); err != nil {
			return fmt.Errorf("save the decision: %w", err)
		}
		if err := set(ctx, tx, q, decision.Outcome, false); err != nil {
			return err
		}
		reports, err := closeReports(ctx, q, checkTarget(check), check.ContentVersion, decision, decision.moderatorID())
		if err != nil {
			return err
		}
		return addAudit(ctx, q, id, check, decision, appliedBy, reports)
	})
}

// moderatorID returns nil if the reference is not ours: the decision may have come
// to the service another way.
func (d Decision) moderatorID() *uuid.UUID {
	id, err := uuid.Parse(d.ModeratorRef)
	if err != nil {
		return nil
	}
	return &id
}

// addAudit names the moderator who made the decision. Another one may have
// finished the work after a failure.
func addAudit(
	ctx context.Context, q *moderationdb.Queries, id uuid.UUID, check moderationdb.GetCheckRow,
	decision Decision, appliedBy uuid.UUID, reports int64,
) error {
	details, err := json.Marshal(struct {
		CheckID        uuid.UUID `json:"checkId"`
		ContentVersion int32     `json:"contentVersion"`
		Outcome        Verdict   `json:"outcome"`
		Reason         string    `json:"reason"`
		ModeratorRef   string    `json:"moderatorRef"`
		AppliedBy      uuid.UUID `json:"appliedBy"`
		Reports        int64     `json:"reports,omitempty"`
		IsOwnContent   bool      `json:"isOwnContent,omitempty"`
	}{
		id, check.ContentVersion, decision.Outcome, decision.Reason, decision.ModeratorRef, appliedBy, reports,
		decision.ModeratorRef == check.AuthorID.String(),
	})
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	entry := moderationdb.AddAuditEntryParams{
		ActorID: decision.moderatorID(), Action: "moderation.decide", Details: details,
	}
	kind, contentID := checkTarget(check).content()
	entry.TargetType, entry.TargetID = string(kind), contentID.String()
	if err := q.AddAuditEntry(ctx, entry); err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

// CategoryCount tells how many checks have a finding of the category.
type CategoryCount struct {
	Category string
	Checks   int64
}

// Stats describes the work of moderation since some moment. Allowed and Rejected
// are automatic verdicts, Escalated went to moderators. Confirmed and Dismissed
// are their decisions: the content was rejected or published. Reports and appeals
// are counted apart and do not change the other numbers.
type Stats struct {
	Allowed    int64
	Rejected   int64
	Escalated  int64
	Confirmed  int64
	Dismissed  int64
	Reports    ReportStats
	Appeals    AppealStats
	Categories []CategoryCount
}

// ReportStats counts reported content by the decision: Confirmed was rejected.
type ReportStats struct {
	Confirmed int64
	Dismissed int64
}

// AppealStats counts appeals by the decision: the content of Approved ones was
// published.
type AppealStats struct {
	Approved int64
	Rejected int64
}

// Stats counts the checks and decisions of the last days.
func (s *Queue) Stats(ctx context.Context, days int) (Stats, error) {
	since := time.Now().AddDate(0, 0, -days)
	row, err := s.q.CountChecks(ctx, since)
	if err != nil {
		return Stats{}, fmt.Errorf("count checks: %w", err)
	}
	cases, err := s.q.CountCases(ctx, since)
	if err != nil {
		return Stats{}, fmt.Errorf("count cases: %w", err)
	}
	categories, err := s.q.CountCategories(ctx, since)
	if err != nil {
		return Stats{}, fmt.Errorf("count categories: %w", err)
	}
	stats := Stats{
		Allowed: row.Allowed, Rejected: row.Rejected, Escalated: row.Escalated,
		Confirmed: row.Confirmed, Dismissed: row.Dismissed,
		Reports: ReportStats{Confirmed: cases.ReportsConfirmed, Dismissed: cases.ReportsDismissed},
		Appeals: AppealStats{Approved: cases.AppealsApproved, Rejected: cases.AppealsRejected},
	}
	for _, c := range categories {
		stats.Categories = append(stats.Categories, CategoryCount(c))
	}
	return stats, nil
}
