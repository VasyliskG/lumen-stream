package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func runRemoval(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return remove(ctx, pool, cfg.Logger())
}

// remove deletes the demo accounts and everything they have made. It needs no password,
// so it also works when the password is lost. Demo accounts are known by their addresses:
// letters to example.com reach nobody, so no real person uses one. A repeated run
// continues after a failure.
func remove(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	// The worker deletes the files after the event of this service, so the command
	// itself needs no storage.
	videos := video.NewService(pool, nil)
	var accounts, clips int
	for _, u := range demoUsers { // all of them: development also has a moderator
		var id uuid.UUID
		err := pool.QueryRow(ctx, "SELECT id FROM users WHERE lower(email) = lower($1)", u.email()).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("find %s: %w", u.email(), err)
		}
		rows, err := pool.Query(ctx, "SELECT v.id FROM videos v JOIN channels c ON c.id = v.channel_id WHERE c.owner_id = $1", id)
		if err != nil {
			return fmt.Errorf("videos of %s: %w", u.email(), err)
		}
		own, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("videos of %s: %w", u.email(), err)
		}
		for _, videoID := range own {
			if err := videos.Delete(ctx, id, videoID); err != nil && !errors.Is(err, video.ErrNotFound) {
				return fmt.Errorf("delete the video %s: %w", videoID, err)
			}
			clips++
		}
		isDeleted, err := removeAccount(ctx, pool, id)
		if err != nil {
			return fmt.Errorf("delete %s: %w", u.email(), err)
		}
		if !isDeleted {
			logger.Warn("the account stays: real users have answered its comments under other videos, "+
				"or it has got a new video; in the second case repeat the command", "email", u.email())
			continue
		}
		accounts++
	}
	logger.Info("the demo data is removed", "accounts", accounts, "videos", clips)
	return nil
}

// removeAccount deletes the user, and the database deletes all that belongs to them. An
// answer disappears together with the comment above it, so an account with answers of
// other people stays.
func removeAccount(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (isDeleted bool, err error) {
	emails := make([]string, 0, len(demoUsers))
	for _, u := range demoUsers {
		emails = append(emails, u.email())
	}
	err = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		// The number of likes is stored in the video, and deleted rows do not change it.
		if _, err := tx.Exec(ctx, `UPDATE videos SET like_count = like_count - 1
			WHERE id IN (SELECT video_id FROM likes WHERE user_id = $1)`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM users u WHERE u.id = $1
			AND NOT EXISTS (SELECT 1 FROM videos v JOIN channels c ON c.id = v.channel_id WHERE c.owner_id = u.id)
			AND NOT EXISTS (
				SELECT 1 FROM comments c JOIN comments r ON r.parent_id = c.id JOIN users a ON a.id = r.author_id
				WHERE c.author_id = u.id AND lower(a.email) <> ALL ($2))`, id, emails)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errStays
		}
		return nil
	})
	if errors.Is(err, errStays) {
		return false, nil
	}
	return err == nil, err
}

// errStays rolls back the change of the likes.
var errStays = errors.New("the account stays")
