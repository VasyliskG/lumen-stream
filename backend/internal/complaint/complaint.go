// Package complaint takes the reports of viewers about published content and the
// appeals of authors against rejections. Both only open a case: the content stays
// as it is until a moderator decides in the queue of the moderation module.
package complaint

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/complaint/complaintdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const (
	maxDetails = 500
	maxAppeal  = 1000
)

// statusRejected is the same word for all kinds of content.
const statusRejected = "rejected"

// Errors that callers are expected to handle.
var (
	// ErrNotFound means that the content does not exist or the user may not know
	// about it.
	ErrNotFound     = errors.New("content not found")
	ErrOwnContent   = errors.New("you cannot report your own content")
	ErrNotRejected  = errors.New("the current version is not rejected")
	ErrAppealExists = errors.New("this version already has an appeal")
)

// Reason is why a viewer reports content.
type Reason string

// Reasons of reports.
const (
	ReasonSpam      Reason = "spam"
	ReasonInsult    Reason = "insult"
	ReasonViolence  Reason = "violence"
	ReasonSexual    Reason = "sexual"
	ReasonDangerous Reason = "dangerous"
	ReasonCopyright Reason = "copyright"
	ReasonOther     Reason = "other"
)

func (r Reason) valid() bool {
	switch r {
	case ReasonSpam, ReasonInsult, ReasonViolence, ReasonSexual, ReasonDangerous, ReasonCopyright, ReasonOther:
		return true
	}
	return false
}

// Target is the content that a report or an appeal is about.
type Target struct {
	Type moderation.ContentType
	ID   uuid.UUID
}

// ids returns one identifier that is set and four that are nil.
func (t Target) ids() (videoID, commentID, channelID, playlistID, postID *uuid.UUID) {
	switch t.Type {
	case moderation.ContentVideo:
		videoID = &t.ID
	case moderation.ContentComment:
		commentID = &t.ID
	case moderation.ContentChannel:
		channelID = &t.ID
	case moderation.ContentPlaylist:
		playlistID = &t.ID
	case moderation.ContentPost:
		postID = &t.ID
	}
	return videoID, commentID, channelID, playlistID, postID
}

// Appeal is what the author has written and what the moderator has answered.
type Appeal struct {
	Text      string
	Status    string // open, allowed or rejected
	Answer    *string
	CreatedAt time.Time
	DecidedAt *time.Time
}

// Rejection explains to the author why the current version is rejected.
type Rejection struct {
	Reason string
	Appeal *Appeal // nil if there is none yet
}

// Service stores reports and appeals.
type Service struct {
	pool *pgxpool.Pool
	q    *complaintdb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: complaintdb.New(pool)}
}

// Report stores a report about a published video, comment or post. The answer is false
// if this user has already reported this version; the first report stays.
func (s *Service) Report(ctx context.Context, reporterID uuid.UUID, target Target, reason Reason, details string) (bool, error) {
	details = strings.TrimSpace(details)
	var check validation.Checker
	if !reason.valid() {
		check.Fail("reason", "is unknown")
	}
	check.Length("details", details, 0, maxDetails)
	if err := check.Err(); err != nil {
		return false, err
	}
	isNew := false
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		authorID, version, err := lockPublished(ctx, q, target)
		if err != nil {
			return err
		}
		if authorID == reporterID {
			return ErrOwnContent
		}
		videoID, commentID, _, _, postID := target.ids()
		caseID, err := q.FindReportCase(ctx, complaintdb.FindReportCaseParams{
			VideoID: videoID, CommentID: commentID, PostID: postID, ContentVersion: version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			caseID, err = q.OpenReportCase(ctx, complaintdb.OpenReportCaseParams{
				VideoID: videoID, CommentID: commentID, PostID: postID, ContentVersion: version,
			})
		}
		if err != nil {
			return fmt.Errorf("open a case: %w", err)
		}
		n, err := q.AddReport(ctx, complaintdb.AddReportParams{
			CaseID: caseID, ReporterID: reporterID, ContentVersion: version, Reason: string(reason), Details: details,
		})
		if err != nil {
			return fmt.Errorf("add report: %w", err)
		}
		isNew = n > 0
		return nil
	})
	return isNew, err
}

func lockPublished(ctx context.Context, q *complaintdb.Queries, target Target) (authorID uuid.UUID, version int32, err error) {
	switch target.Type {
	case moderation.ContentVideo:
		row, lockErr := q.LockPublishedVideo(ctx, target.ID)
		authorID, version, err = row.AuthorID, row.ContentVersion, lockErr
	case moderation.ContentComment:
		row, lockErr := q.LockPublishedComment(ctx, target.ID)
		authorID, version, err = row.AuthorID, row.ContentVersion, lockErr
	case moderation.ContentPost:
		row, lockErr := q.LockPublishedPost(ctx, target.ID)
		authorID, version, err = row.AuthorID, row.ContentVersion, lockErr
	default:
		return uuid.Nil, 0, ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, 0, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, 0, fmt.Errorf("lock content: %w", err)
	}
	return authorID, version, nil
}

// Rejection returns the reason and the appeal of the user's own content whose
// current version is rejected.
func (s *Service) Rejection(ctx context.Context, ownerID uuid.UUID, target Target) (Rejection, error) {
	params := complaintdb.GetRejectionParams{OwnerID: ownerID}
	params.VideoID, params.CommentID, params.ChannelID, params.PlaylistID, params.PostID = target.ids()
	row, err := s.q.GetRejection(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rejection{}, ErrNotFound
	}
	if err != nil {
		return Rejection{}, fmt.Errorf("get rejection: %w", err)
	}
	found := Rejection{Reason: row.Reason}
	if row.Body != nil && row.Status != nil && row.CreatedAt != nil {
		found.Appeal = &Appeal{
			Text: *row.Body, Status: *row.Status, Answer: row.Answer, CreatedAt: *row.CreatedAt, DecidedAt: row.DecidedAt,
		}
	}
	return found, nil
}

// Appeal asks a moderator to look at the rejected content of the user again.
func (s *Service) Appeal(ctx context.Context, ownerID uuid.UUID, target Target, text string) (Rejection, error) {
	text = strings.TrimSpace(text)
	var check validation.Checker
	check.Length("text", text, 1, maxAppeal)
	if err := check.Err(); err != nil {
		return Rejection{}, err
	}
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		status, version, err := lockOwn(ctx, q, ownerID, target)
		if err != nil {
			return err
		}
		if status != statusRejected {
			return ErrNotRejected
		}
		params := complaintdb.OpenAppealParams{ContentVersion: version, Body: text}
		params.VideoID, params.CommentID, params.ChannelID, params.PlaylistID, params.PostID = target.ids()
		if _, err := q.OpenAppeal(ctx, params); database.UniqueViolation(err) != "" {
			return ErrAppealExists
		} else if err != nil {
			return fmt.Errorf("open appeal: %w", err)
		}
		return audit.Add(ctx, tx, audit.Change{
			ActorID: ownerID, Action: "appeal.create", TargetType: string(target.Type), TargetID: target.ID.String(),
			After: map[string]string{"appeal": text},
		})
	})
	if err != nil {
		return Rejection{}, err
	}
	return s.Rejection(ctx, ownerID, target)
}

func lockOwn(ctx context.Context, q *complaintdb.Queries, ownerID uuid.UUID, target Target) (status string, version int32, err error) {
	switch target.Type {
	case moderation.ContentVideo:
		row, lockErr := q.LockOwnVideo(ctx, complaintdb.LockOwnVideoParams{ID: target.ID, OwnerID: ownerID})
		status, version, err = row.Status, row.ContentVersion, lockErr
	case moderation.ContentComment:
		row, lockErr := q.LockOwnComment(ctx, complaintdb.LockOwnCommentParams{ID: target.ID, AuthorID: ownerID})
		status, version, err = row.Status, row.ContentVersion, lockErr
	case moderation.ContentChannel:
		row, lockErr := q.LockOwnChannel(ctx, complaintdb.LockOwnChannelParams{ID: target.ID, OwnerID: ownerID})
		status, version, err = row.Status, row.ContentVersion, lockErr
	case moderation.ContentPlaylist:
		row, lockErr := q.LockOwnPlaylist(ctx, complaintdb.LockOwnPlaylistParams{ID: target.ID, OwnerID: ownerID})
		status, version, err = row.Status, row.ContentVersion, lockErr
	case moderation.ContentPost:
		row, lockErr := q.LockOwnPost(ctx, complaintdb.LockOwnPostParams{ID: target.ID, OwnerID: ownerID})
		status, version, err = row.Status, row.ContentVersion, lockErr
	default:
		return "", 0, ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	if err != nil {
		return "", 0, fmt.Errorf("lock content: %w", err)
	}
	return status, version, nil
}
