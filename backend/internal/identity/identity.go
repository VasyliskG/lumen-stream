// Package identity owns accounts, roles and sessions.
package identity

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Role is a set of permissions given to a user.
type Role string

// The roles of the platform. Every user is a viewer.
const (
	RoleViewer    Role = "viewer"
	RoleAuthor    Role = "author"
	RoleModerator Role = "moderator"
	RoleAdmin     Role = "admin"
)

// Valid reports whether the role exists.
func (r Role) Valid() bool {
	switch r {
	case RoleViewer, RoleAuthor, RoleModerator, RoleAdmin:
		return true
	}
	return false
}

// User is an account without its credentials.
type User struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
	Roles       []Role
	ChannelID   *uuid.UUID
	IsBlocked   bool
	CreatedAt   time.Time
	// IsEmailConfirmed says that the user has opened a link from a letter.
	IsEmailConfirmed bool
}

// HasRole reports whether the user has at least one of the roles.
func (u User) HasRole(roles ...Role) bool {
	for _, have := range u.Roles {
		for _, want := range roles {
			if have == want {
				return true
			}
		}
	}
	return false
}

// Errors that callers are expected to handle.
var (
	ErrEmailTaken         = errors.New("email is already registered")
	ErrInvalidCredentials = errors.New("wrong email or password")
	ErrBlocked            = errors.New("account is blocked")
	ErrNoSession          = errors.New("session is missing or expired")
	ErrUserNotFound       = errors.New("user not found")
	ErrSessionNotFound    = errors.New("session not found")
	ErrEmailNotConfirmed  = errors.New("the email is not confirmed")
	ErrNoMail             = errors.New("the platform sends no letters")
	ErrLastAdmin          = errors.New("the platform needs at least one active administrator")
)
