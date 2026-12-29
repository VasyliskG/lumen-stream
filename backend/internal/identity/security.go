package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity/identitydb"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const (
	// maxListedSessions is far above what a person has. The rest can still be ended
	// all at once.
	maxListedSessions = 100
	// activityStep is how exact the time of the last activity is. Without it every
	// request would write to the database.
	activityStep = 5 * time.Minute
)

// HasMail reports whether the platform can send letters.
func (s *Service) HasMail() bool {
	return s.hasMail
}

// MustConfirmEmail reports whether the user has to open the link from a letter
// before writing comments and uploading videos.
func (s *Service) MustConfirmEmail(user User) bool {
	return s.hasMail && !user.IsEmailConfirmed
}

// SendConfirmation sends a new link to confirm the address and cancels the old one.
func (s *Service) SendConfirmation(ctx context.Context, user User) error {
	if !s.hasMail {
		return ErrNoMail
	}
	if user.IsEmailConfirmed {
		return nil
	}
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return letter.Queue(ctx, tx, letter.Letter{UserID: &user.ID, Kind: letter.KindConfirmEmail})
	})
}

// ConfirmEmail uses a link from a letter. It needs no session: the letter may be
// opened on another device.
func (s *Service) ConfirmEmail(ctx context.Context, key string) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := letter.UseLink(ctx, tx, letter.KindConfirmEmail, key)
		if err != nil {
			return err
		}
		if err := s.q.WithTx(tx).ConfirmEmail(ctx, id); err != nil {
			return fmt.Errorf("confirm email: %w", err)
		}
		return nil
	})
}

// ConfirmWithoutLetter is for accounts that a command creates and nobody reads the
// mail of.
func (s *Service) ConfirmWithoutLetter(ctx context.Context, email string) error {
	id, err := s.q.FindResetUser(ctx, email)
	if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	if err := s.q.ConfirmEmail(ctx, id); err != nil {
		return fmt.Errorf("confirm email: %w", err)
	}
	return nil
}

// RequestPasswordReset sends a link to the owner of the address. An unknown address
// gives the same result after the same queries, so neither the answer nor its time
// tells whether there is an account.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	if !s.hasMail {
		return ErrNoMail
	}
	email = strings.TrimSpace(email)
	var check validation.Checker
	checkEmail(&check, email)
	if err := check.Err(); err != nil {
		return err
	}
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var userID *uuid.UUID
		id, err := s.q.WithTx(tx).FindResetUser(ctx, email)
		switch {
		case err == nil:
			userID = &id
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("find user: %w", err)
		}
		return letter.Queue(ctx, tx, letter.Letter{UserID: userID, Kind: letter.KindResetPassword})
	})
}

// ResetPassword uses a link from a letter and ends all sessions of the user.
func (s *Service) ResetPassword(ctx context.Context, key, password string, device Device) error {
	var check validation.Checker
	checkPassword(&check, "password", password)
	if err := check.Err(); err != nil {
		return err // the link still works
	}
	if err := letter.CheckLink(ctx, s.pool, letter.KindResetPassword, key); err != nil {
		return err
	}
	hash := hashPassword(password)
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		id, err := letter.UseLink(ctx, tx, letter.KindResetPassword, key)
		if err != nil {
			return err
		}
		// Before the sessions: a parallel sign-in with the old password holds this row,
		// see LockCredentials.
		if err := q.ResetPassword(ctx, identitydb.ResetPasswordParams{ID: id, PasswordHash: hash}); err != nil {
			return fmt.Errorf("reset password: %w", err)
		}
		if err := q.DeleteUserSessions(ctx, id); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
		if err := letter.Cancel(ctx, tx, id, letter.KindConfirmEmail); err != nil {
			return err
		}
		return s.afterPasswordChange(ctx, tx, id, device, true)
	})
}

// ChangePassword replaces the password and ends all sessions except the one with
// this token.
func (s *Service) ChangePassword(ctx context.Context, user User, token, current, password string, device Device) error {
	var check validation.Checker
	checkPassword(&check, "newPassword", password)
	if err := check.Err(); err != nil {
		return err
	}
	old, err := s.q.GetPasswordHash(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get password: %w", err)
	}
	ok, err := verifyPassword(current, old)
	if err != nil {
		return fmt.Errorf("user %s: %w", user.ID, err)
	}
	if !ok {
		return errWrongCurrent
	}
	hash := hashPassword(password)
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		replaced, err := q.ReplacePassword(ctx, identitydb.ReplacePasswordParams{ID: user.ID, OldHash: old, NewHash: hash})
		if err != nil {
			return fmt.Errorf("replace password: %w", err)
		}
		if replaced == 0 {
			return errWrongCurrent // changed by a parallel request
		}
		err = q.EndOtherSessions(ctx, identitydb.EndOtherSessionsParams{UserID: user.ID, CurrentHash: hashToken(token)})
		if err != nil {
			return fmt.Errorf("end other sessions: %w", err)
		}
		return s.afterPasswordChange(ctx, tx, user.ID, device, user.IsEmailConfirmed)
	})
}

var errWrongCurrent = validation.Field("currentPassword", "is wrong")

// afterPasswordChange forgets everything that the old password has opened: the links
// to reset it and the devices of a possible thief.
func (s *Service) afterPasswordChange(ctx context.Context, tx pgx.Tx, id uuid.UUID, device Device, isConfirmed bool) error {
	q := s.q.WithTx(tx)
	if err := letter.Cancel(ctx, tx, id, letter.KindResetPassword); err != nil {
		return err
	}
	if err := q.DeleteKnownDevices(ctx, id); err != nil {
		return fmt.Errorf("forget devices: %w", err)
	}
	if _, err := addKnownDevice(ctx, q, id, device); err != nil {
		return err
	}
	if !s.hasMail || !isConfirmed {
		return nil
	}
	return letter.Queue(ctx, tx, letter.Letter{UserID: &id, Kind: letter.KindPasswordChanged})
}

func addKnownDevice(ctx context.Context, q *identitydb.Queries, id uuid.UUID, device Device) (isNew bool, err error) {
	added, err := q.AddKnownDevice(ctx, identitydb.AddKnownDeviceParams{UserID: id, KeyHash: hashToken(device.Key)})
	if err != nil {
		return false, fmt.Errorf("remember device: %w", err)
	}
	return added > 0, nil
}

// ActiveSession is a session as its owner sees it.
type ActiveSession struct {
	ID           uuid.UUID
	DeviceName   *string
	CreatedAt    time.Time
	LastActiveAt time.Time
	IsCurrent    bool
}

// ListSessions returns the active sessions: the one with this token first, then the
// ones that were used last.
func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID, token string) ([]ActiveSession, error) {
	rows, err := s.q.ListSessions(ctx, identitydb.ListSessionsParams{
		UserID: userID, CurrentHash: hashToken(token), MaxRows: maxListedSessions,
	})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	sessions := make([]ActiveSession, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, ActiveSession(row))
	}
	return sessions, nil
}

// EndSession ends one session of the user.
func (s *Service) EndSession(ctx context.Context, userID, id uuid.UUID) error {
	ended, err := s.q.EndSession(ctx, identitydb.EndSessionParams{ID: id, UserID: userID})
	if err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	if ended == 0 {
		return ErrSessionNotFound
	}
	return nil
}

// EndOtherSessions ends all sessions of the user except the one with this token.
func (s *Service) EndOtherSessions(ctx context.Context, userID uuid.UUID, token string) error {
	err := s.q.EndOtherSessions(ctx, identitydb.EndOtherSessionsParams{UserID: userID, CurrentHash: hashToken(token)})
	if err != nil {
		return fmt.Errorf("end other sessions: %w", err)
	}
	return nil
}
