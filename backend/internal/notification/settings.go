package notification

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/notification/notificationdb"
)

// Settings tell what the user wants to know about.
type Settings struct {
	// NewPosts is about the posts of the channels that the user follows.
	NewPosts bool
}

// Settings returns the choice of the user, by default everything.
func (s *Service) Settings(ctx context.Context, userID uuid.UUID) (Settings, error) {
	newPosts, err := s.q.GetSettings(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{NewPosts: true}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get notification settings: %w", err)
	}
	return Settings{NewPosts: newPosts}, nil
}

// SaveSettings replaces the choice of the user. Notifications that are already in the
// list stay there.
func (s *Service) SaveSettings(ctx context.Context, userID uuid.UUID, settings Settings) error {
	err := s.q.SaveSettings(ctx, notificationdb.SaveSettingsParams{UserID: userID, NewPosts: settings.NewPosts})
	if err != nil {
		return fmt.Errorf("save notification settings: %w", err)
	}
	return nil
}
