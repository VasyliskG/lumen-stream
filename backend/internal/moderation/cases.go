package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// Source tells why content is in the queue.
type Source string

// Sources of the queue.
const (
	SourceCheck  Source = "check"
	SourceReport Source = "report"
	SourceAppeal Source = "appeal"
)

const (
	caseOpen = "open"
	// maxReportDetails is how many explanations of viewers a moderator sees.
	maxReportDetails = 20
)

// Statuses that all kinds of content share.
const (
	contentPublished = "published"
	contentRejected  = "rejected"
	// contentHidden is not stored: nobody sees any version of the post.
	contentHidden = "hidden"
)

// ErrInvolved means that the moderator has rejected this content or is its
// author, and somebody else can decide.
var ErrInvolved = errors.New("another moderator has to decide")

// ReasonCount tells how many people have given the reason.
type ReasonCount struct {
	Reason string
	People int64
}

// QueueReports is what viewers say about the content. Nobody learns who they are.
type QueueReports struct {
	People  int64
	Reasons []ReasonCount
	Details []string // the newest first
	// IsOutdated means that the author has changed the content after the last report.
	IsOutdated bool
}

// QueueAppeal is the disagreement of the author with a rejection.
type QueueAppeal struct {
	Text               string
	RejectionReason    string
	IsRejectedByPerson bool
}

// target names the content of a check or a case. One identifier is set.
type target struct {
	videoID, commentID, channelID, playlistID *uuid.UUID
	// subtitlesID is the video of the subtitles.
	subtitlesID *uuid.UUID
	postID      *uuid.UUID
}

func (t target) content() (ContentType, uuid.UUID) {
	return contentOf(t.videoID, t.commentID, t.channelID, t.playlistID, t.subtitlesID, t.postID)
}

// addCases adds the reports and the appeals to the items of a page and tells
// which of them the moderator may decide.
func (s *Queue) addCases(ctx context.Context, moderatorID uuid.UUID, rows []moderationdb.ListQueueRow, items []QueueItem) error {
	reports, err := s.reports(ctx, rows)
	if err != nil {
		return err
	}
	for i, r := range rows {
		item := &items[i]
		item.CanDecide = true
		if r.ReportCaseID != nil {
			item.Reports = reports[*r.ReportCaseID]
		}
		var rejectedBy *uuid.UUID
		if item.Source == SourceAppeal {
			item.Appeal = &QueueAppeal{Text: r.Appeal, IsRejectedByPerson: r.WasDecidedByPerson}
			if r.Reason != nil {
				item.Appeal.RejectionReason = *r.Reason
			}
			rejectedBy = r.DecidedBy
		}
		if err := checkInvolved(ctx, s.q, moderatorID, r.AuthorID, rejectedBy); errors.Is(err, ErrInvolved) {
			item.CanDecide = false
		} else if err != nil {
			return err
		}
	}
	return nil
}

func (s *Queue) reports(ctx context.Context, rows []moderationdb.ListQueueRow) (map[uuid.UUID]*QueueReports, error) {
	versions := map[uuid.UUID]int32{}
	var ids []uuid.UUID
	for _, r := range rows {
		if r.ReportCaseID != nil {
			ids = append(ids, *r.ReportCaseID)
			versions[*r.ReportCaseID] = r.CurrentVersion
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	people, err := s.q.CountReporters(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count reporters: %w", err)
	}
	reasons, err := s.q.CountReports(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count reports: %w", err)
	}
	details, err := s.q.ListReportDetails(ctx, moderationdb.ListReportDetailsParams{CaseIds: ids, MaxDetails: maxReportDetails})
	if err != nil {
		return nil, fmt.Errorf("list report details: %w", err)
	}
	found := make(map[uuid.UUID]*QueueReports, len(ids))
	for _, p := range people {
		found[p.CaseID] = &QueueReports{People: p.People, IsOutdated: p.LastVersion < versions[p.CaseID]}
	}
	// A report that has come between the queries can belong to a case without a count.
	for _, r := range reasons {
		if reports := found[r.CaseID]; reports != nil {
			reports.Reasons = append(reports.Reasons, ReasonCount{Reason: r.Reason, People: r.People})
		}
	}
	for _, d := range details {
		if reports := found[d.CaseID]; reports != nil {
			reports.Details = append(reports.Details, d.Details)
		}
	}
	return found, nil
}

// checkInvolved returns ErrInvolved if the moderator is the author of the content
// or has rejected it, while somebody else could decide. Without anybody else the
// work must not stop. The author is the last one to decide: the moderator who has
// rejected the content goes first.
func checkInvolved(
	ctx context.Context, q *moderationdb.Queries, moderatorID, authorID uuid.UUID, rejectedBy *uuid.UUID,
) error {
	involved := []uuid.UUID{authorID}
	if moderatorID != authorID {
		if rejectedBy == nil || *rejectedBy != moderatorID {
			return nil
		}
		involved = append(involved, moderatorID)
	}
	hasOther, err := q.HasOtherModerator(ctx, involved)
	if err != nil {
		return fmt.Errorf("find another moderator: %w", err)
	}
	if hasOther {
		return ErrInvolved
	}
	return nil
}

// decideCase finishes a report or an appeal. The moderation service takes no part:
// it keeps its first decision, so this works while the service is down.
func (s *Queue) decideCase(
	ctx context.Context, moderatorID, id uuid.UUID, found moderationdb.GetCaseRow, decision Decision, seenVersion int32,
) error {
	source := Source(found.Kind)
	if source == SourceReport && seenVersion == 0 {
		// A report follows the content, so only the client knows what was on the screen.
		return validation.Field("contentVersion", "is required for a report")
	}
	about := target{found.VideoID, found.CommentID, found.ChannelID, found.PlaylistID, nil, found.PostID}
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		content, err := lockContent(ctx, q, about, source)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCheckNotFound
		}
		if err != nil {
			return fmt.Errorf("lock content: %w", err)
		}
		// Everyone locks the content first, so the case does not change any more.
		current, err := q.GetCase(ctx, id)
		if err != nil {
			return fmt.Errorf("get locked case: %w", err)
		}
		if current.Status != caseOpen {
			isRepeated := current.Status == checkStatus(decision.Outcome) &&
				current.DecidedBy != nil && *current.DecidedBy == moderatorID
			if isRepeated {
				return nil
			}
			return ErrNotInQueue
		}
		wantedStatus, wantedVersion := contentPublished, seenVersion
		if source == SourceAppeal {
			wantedStatus, wantedVersion = contentRejected, current.ContentVersion
		}
		if content.status != wantedStatus || content.version != wantedVersion {
			return ErrNotInQueue
		}

		entry := caseEntry{
			CaseID: id, ContentVersion: content.version, Outcome: decision.Outcome, Reason: decision.Reason,
			IsOwnContent: current.AuthorID == moderatorID,
		}
		var rejectedBy *uuid.UUID
		if source == SourceAppeal {
			rejection, err := q.GetRejection(ctx, moderationdb.GetRejectionParams{
				VideoID: about.videoID, CommentID: about.commentID, ChannelID: about.channelID, PlaylistID: about.playlistID,
				PostID: about.postID, ContentVersion: content.version,
			})
			if err != nil {
				return fmt.Errorf("get rejection: %w", err)
			}
			entry.RejectedBy = "automatic"
			if rejection.IsByPerson {
				entry.RejectedBy = "moderator"
			}
			rejectedBy = rejection.DecidedBy
			entry.IsSameModerator = rejectedBy != nil && *rejectedBy == moderatorID
		}
		if err := checkInvolved(ctx, q, moderatorID, current.AuthorID, rejectedBy); err != nil {
			return err
		}
		if err := q.DecideCase(ctx, moderationdb.DecideCaseParams{
			ID: id, Status: checkStatus(decision.Outcome), Reason: decision.Reason, DecidedBy: moderatorID,
			ContentVersion: content.version,
		}); err != nil {
			return fmt.Errorf("save the decision: %w", err)
		}
		// Otherwise the content stays as it is.
		if (source == SourceReport) == (decision.Outcome == VerdictReject) {
			if err := overrule(ctx, q, about, content.version, decision, moderatorID); err != nil {
				return err
			}
			if err := content.set(ctx, tx, q, decision.Outcome, source == SourceAppeal); err != nil {
				return err
			}
		}
		if source == SourceReport {
			entry.Reports, err = countReporters(ctx, q, []uuid.UUID{id})
		} else {
			entry.Reports, err = closeReports(ctx, q, about, content.version, decision, &moderatorID)
		}
		if err != nil {
			return err
		}
		if source == SourceAppeal {
			event := outbox.AppealEvent{AppealID: id, IsApproved: decision.Outcome == VerdictAllow}
			if err := outbox.Add(ctx, tx, outbox.AppealDecided, event); err != nil {
				return err
			}
		}
		return entry.add(ctx, q, string(source)+".decide", about, moderatorID)
	})
}

// overrule makes the decision the result of this version for everyone who reads
// the check. The first result stays in the same row for the statistics.
func overrule(
	ctx context.Context, q *moderationdb.Queries, about target, version int32, decision Decision, moderatorID uuid.UUID,
) error {
	n, err := q.Overrule(ctx, moderationdb.OverruleParams{
		VideoID: about.videoID, CommentID: about.commentID, ChannelID: about.channelID, PlaylistID: about.playlistID,
		PostID: about.postID, ContentVersion: version, Status: checkStatus(decision.Outcome), Reason: decision.Reason, DecidedBy: moderatorID,
	})
	if err != nil {
		return fmt.Errorf("overrule the check: %w", err)
	}
	if n > 0 || decision.Outcome != VerdictReject {
		return nil
	}
	if err := q.AddOverruled(ctx, moderationdb.AddOverruledParams{
		VideoID: about.videoID, CommentID: about.commentID, PostID: about.postID, ContentVersion: version,
		Reason: decision.Reason, DecidedBy: moderatorID,
	}); err != nil {
		return fmt.Errorf("save the rejection: %w", err)
	}
	return nil
}

// closeReports applies a decision about a check or an appeal to the open reports,
// because the moderator has seen them in the same item. It returns the number of
// people who have reported. The reports about a post stay: they are about its published
// version and have their own item.
func closeReports(
	ctx context.Context, q *moderationdb.Queries, about target, version int32, decision Decision, moderatorID *uuid.UUID,
) (int64, error) {
	if about.videoID == nil && about.commentID == nil {
		return 0, nil
	}
	ids, err := q.CloseReports(ctx, moderationdb.CloseReportsParams{
		VideoID: about.videoID, CommentID: about.commentID, ContentVersion: version,
		Status: checkStatus(decision.Outcome), Reason: decision.Reason, DecidedBy: moderatorID,
	})
	if err != nil {
		return 0, fmt.Errorf("close reports: %w", err)
	}
	return countReporters(ctx, q, ids)
}

func countReporters(ctx context.Context, q *moderationdb.Queries, caseIDs []uuid.UUID) (int64, error) {
	if len(caseIDs) == 0 {
		return 0, nil
	}
	rows, err := q.CountReporters(ctx, caseIDs)
	if err != nil {
		return 0, fmt.Errorf("count reporters: %w", err)
	}
	var people int64
	for _, r := range rows {
		people += r.People
	}
	return people, nil
}

// caseEntry is what the audit log keeps about a decision. The names of those who
// have reported are not in it: the author can be an administrator.
type caseEntry struct {
	CaseID         uuid.UUID `json:"caseId"`
	ContentVersion int32     `json:"contentVersion"`
	Outcome        Verdict   `json:"outcome"`
	Reason         string    `json:"reason"`
	Reports        int64     `json:"reports,omitempty"`
	RejectedBy     string    `json:"rejectedBy,omitempty"`
	// These two are true only when there was no other moderator.
	IsSameModerator bool `json:"isSameModerator,omitempty"`
	IsOwnContent    bool `json:"isOwnContent,omitempty"`
}

func (e caseEntry) add(ctx context.Context, q *moderationdb.Queries, action string, about target, actorID uuid.UUID) error {
	details, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	kind, contentID := about.content()
	if err := q.AddAuditEntry(ctx, moderationdb.AddAuditEntryParams{
		ActorID: &actorID, Action: action, TargetType: string(kind), TargetID: contentID.String(), Details: details,
	}); err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

// settle corrects the result of a check with what moderators have decided on the
// platform. It runs while the content is locked.
func settle(ctx context.Context, q *moderationdb.Queries, about target, version int32, result outcome) (outcome, error) {
	status, err := q.GetOverruledStatus(ctx, moderationdb.GetOverruledStatusParams{
		VideoID: about.videoID, CommentID: about.commentID, ChannelID: about.channelID, PlaylistID: about.playlistID,
		PostID: about.postID, ContentVersion: version,
	})
	if err == nil {
		// The service answers a repeated key with its old verdict. The row with the
		// decision of the moderator is not updated.
		result.verdict = VerdictReject
		if status == checkAllowed {
			result.verdict = VerdictAllow
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return outcome{}, fmt.Errorf("get the decision: %w", err)
	}
	canBeReported := about.videoID != nil || about.commentID != nil || about.postID != nil
	if result.verdict != VerdictAllow || result.escalated || !canBeReported {
		return result, nil
	}
	reported, err := q.GetReportedVersion(ctx, moderationdb.GetReportedVersionParams{
		VideoID: about.videoID, CommentID: about.commentID, PostID: about.postID,
	})
	if err != nil {
		return outcome{}, fmt.Errorf("get the reported version: %w", err)
	}
	if reported == 0 {
		return result, nil
	}
	wasAllowed, err := q.WasAllowedAfter(ctx, moderationdb.WasAllowedAfterParams{
		VideoID: about.videoID, CommentID: about.commentID, PostID: about.postID, ContentVersion: reported,
	})
	if err != nil {
		return outcome{}, fmt.Errorf("find a later approval: %w", err)
	}
	if wasAllowed {
		return result, nil
	}
	// The automatic check has missed the violation once already. Without this any
	// small edit would publish the content again.
	note := noteReported
	result.verdict, result.reason = VerdictReview, &note
	result.escalated, result.isPlatformReview = true, true
	return result, nil
}
