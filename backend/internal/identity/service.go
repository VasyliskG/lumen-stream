package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity/identitydb"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// SessionTTL is how long a session lives after sign-in.
const SessionTTL = 30 * 24 * time.Hour

const (
	maxEmailLength     = 254
	minNameLength      = 2
	maxNameLength      = 50
	minPasswordLength  = 10
	maxPasswordLength  = 128
	maxFavourites      = 10
	sessionTokenLength = 32
)

// Service manages accounts and sessions.
type Service struct {
	pool *pgxpool.Pool
	q    *identitydb.Queries
	// decoy is verified when the email is unknown, so the response time does
	// not tell whether an account exists.
	decoy   string
	hasMail bool
}

// NewService returns a service that stores its data in pool. Without mail nobody has
// to confirm an address, and a forgotten password cannot be reset.
func NewService(pool *pgxpool.Pool, hasMail bool) *Service {
	return &Service{pool: pool, q: identitydb.New(pool), decoy: hashPassword(rand.Text()), hasMail: hasMail}
}

// Session is a new sign-in. The token goes to the client, the database keeps
// only its hash.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Registration is the input of Register.
type Registration struct {
	Email       string
	Password    string
	DisplayName string
	Device      Device
}

// Register creates an account with the viewer role and signs it in.
func (s *Service) Register(ctx context.Context, in Registration) (User, Session, error) {
	in.Email = strings.TrimSpace(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if err := validateRegistration(in); err != nil {
		return User{}, Session{}, err
	}
	hash := hashPassword(in.Password)

	var (
		user    User
		session Session
	)
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		id, err := q.CreateUser(ctx, identitydb.CreateUserParams{
			Email: in.Email, PasswordHash: hash, DisplayName: in.DisplayName,
		})
		if database.UniqueViolation(err) != "" {
			return ErrEmailTaken
		}
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		if err := q.AddRole(ctx, identitydb.AddRoleParams{UserID: id, RoleCode: string(RoleViewer)}); err != nil {
			return fmt.Errorf("add role: %w", err)
		}
		if session, err = createSession(ctx, q, id, in.Device); err != nil {
			return err
		}
		if _, err := addKnownDevice(ctx, q, id, in.Device); err != nil {
			return err
		}
		if s.hasMail {
			if err := letter.Queue(ctx, tx, letter.Letter{UserID: &id, Kind: letter.KindConfirmEmail}); err != nil {
				return err
			}
		}
		user, err = getUser(ctx, q, id)
		return err
	})
	if err != nil {
		return User{}, Session{}, err
	}
	return user, session, nil
}

// Credentials are the input of Login.
type Credentials struct {
	Email    string
	Password string
	Device   Device
}

// Login checks the credentials and opens a session.
func (s *Service) Login(ctx context.Context, in Credentials) (User, Session, error) {
	cred, err := s.q.GetCredentials(ctx, strings.TrimSpace(in.Email))
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = verifyPassword(in.Password, s.decoy)
		return User{}, Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, Session{}, fmt.Errorf("find credentials: %w", err)
	}
	ok, err := verifyPassword(in.Password, cred.PasswordHash)
	if err != nil {
		return User{}, Session{}, fmt.Errorf("user %s: %w", cred.ID, err)
	}
	if !ok {
		return User{}, Session{}, ErrInvalidCredentials
	}
	if cred.IsBlocked {
		return User{}, Session{}, ErrBlocked
	}

	var (
		user    User
		session Session
	)
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// The password was checked outside of the transaction, because that is slow.
		// It may have been changed since then.
		now, err := q.LockCredentials(ctx, cred.ID)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && now.PasswordHash != cred.PasswordHash {
			return ErrInvalidCredentials
		}
		if err != nil {
			return fmt.Errorf("lock credentials: %w", err)
		}
		if now.IsBlocked {
			return ErrBlocked
		}
		if err := q.DeleteExpiredSessions(ctx, cred.ID); err != nil {
			return fmt.Errorf("delete expired sessions: %w", err)
		}
		if session, err = createSession(ctx, q, cred.ID, in.Device); err != nil {
			return err
		}
		isNew, err := addKnownDevice(ctx, q, cred.ID, in.Device)
		if err != nil {
			return err
		}
		// An address that nobody has confirmed may belong to a stranger.
		if isNew && s.hasMail && now.EmailConfirmedAt != nil {
			if err := letter.Queue(ctx, tx, letter.Letter{
				UserID: &cred.ID, Kind: letter.KindNewDevice, DeviceName: in.Device.name(),
			}); err != nil {
				return err
			}
		}
		user, err = getUser(ctx, q, cred.ID)
		return err
	})
	if err != nil {
		return User{}, Session{}, err
	}
	return user, session, nil
}

// Authenticate returns the user of an active session.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	hash := hashToken(token)
	session, err := s.q.GetSession(ctx, identitydb.GetSessionParams{
		TokenHash: hash, ActiveBefore: time.Now().Add(-activityStep),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("find session: %w", err)
	}
	if session.IsStale {
		if err := s.q.TouchSession(ctx, hash); err != nil {
			return User{}, fmt.Errorf("update session: %w", err)
		}
	}
	return getUser(ctx, s.q, session.ID)
}

// Logout ends the session.
func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.q.DeleteSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// SetFavouriteCategories replaces the categories used for the first feed.
func (s *Service) SetFavouriteCategories(ctx context.Context, userID uuid.UUID, ids []int16) error {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > maxFavourites {
		return validation.Field("categoryIds", fmt.Sprintf("must have at most %d items", maxFavourites))
	}
	return s.inTx(ctx, func(q *identitydb.Queries) error {
		known, err := q.CountCategories(ctx, ids)
		if err != nil {
			return fmt.Errorf("count categories: %w", err)
		}
		if known != int64(len(ids)) {
			return validation.Field("categoryIds", "contains an unknown category")
		}
		if err := q.DeleteUserCategories(ctx, userID); err != nil {
			return fmt.Errorf("clear favourite categories: %w", err)
		}
		if err := q.AddUserCategories(ctx, identitydb.AddUserCategoriesParams{UserID: userID, Ids: ids}); err != nil {
			return fmt.Errorf("save favourite categories: %w", err)
		}
		return nil
	})
}

// UserFilter selects a page of users, newest first.
type UserFilter struct {
	Search string // part of the email or name
	Before *page.Position
	Limit  int32
}

// ListUsers returns a page and the position of the next one, if there is one.
func (s *Service) ListUsers(ctx context.Context, f UserFilter) ([]User, *page.Position, error) {
	params := identitydb.ListUsersParams{MaxRows: f.Limit + 1}
	if f.Search != "" {
		params.Pattern = "%" + escapeLike(f.Search) + "%"
	}
	if f.Before != nil {
		params.BeforeID, params.BeforeTime = &f.Before.ID, &f.Before.Time
	}
	rows, err := s.q.ListUsers(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list users: %w", err)
	}
	users := make([]User, 0, len(rows))
	for _, r := range rows {
		users = append(users, toUser(identitydb.GetUserRow(r)))
	}
	users, next := page.Cut(users, f.Limit, func(u User) page.Position {
		return page.Position{Time: u.CreatedAt, ID: u.ID}
	})
	return users, next, nil
}

// UserUpdate changes only the fields that are set.
type UserUpdate struct {
	Roles     []Role
	IsBlocked *bool
}

// UpdateUser changes roles or blocks a user and writes the change to the audit
// log. A nil actor means the command line. Blocking ends all sessions.
func (s *Service) UpdateUser(ctx context.Context, actor *uuid.UUID, id uuid.UUID, in UserUpdate) (User, error) {
	for _, r := range in.Roles {
		if !r.Valid() {
			return User{}, validation.Field("roles", fmt.Sprintf("unknown role %q", r))
		}
	}
	var user User
	err := s.inTx(ctx, func(q *identitydb.Queries) error {
		// Two administrators must not remove each other at the same time.
		if err := q.LockAdminChanges(ctx); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		before, err := getUser(ctx, q, id)
		if err != nil {
			return err
		}
		if err := applyUpdate(ctx, q, id, in); err != nil {
			return err
		}
		if user, err = getUser(ctx, q, id); err != nil {
			return err
		}
		if err := checkAdminLeft(ctx, q, before, user); err != nil {
			return err
		}
		return addUserAudit(ctx, q, actor, before, user)
	})
	if err != nil {
		return User{}, err
	}
	return user, nil
}

// AddRole gives a role inside the transaction of another module.
func AddRole(ctx context.Context, tx pgx.Tx, userID uuid.UUID, role Role) error {
	err := identitydb.New(tx).AddRole(ctx, identitydb.AddRoleParams{UserID: userID, RoleCode: string(role)})
	if err != nil {
		return fmt.Errorf("add role: %w", err)
	}
	return nil
}

// GrantRole adds a role to the user with this email. It is meant for the
// command line, for example to create the first administrator.
func (s *Service) GrantRole(ctx context.Context, email string, role Role) (User, error) {
	cred, err := s.q.GetCredentials(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	user, err := getUser(ctx, s.q, cred.ID)
	if err != nil {
		return User{}, err
	}
	return s.UpdateUser(ctx, nil, user.ID, UserUpdate{Roles: append(user.Roles, role)})
}

func applyUpdate(ctx context.Context, q *identitydb.Queries, id uuid.UUID, in UserUpdate) error {
	if len(in.Roles) > 0 {
		keep := []string{string(RoleViewer)}
		for _, r := range in.Roles {
			keep = append(keep, string(r))
		}
		if err := q.DeleteRolesExcept(ctx, identitydb.DeleteRolesExceptParams{UserID: id, Keep: keep}); err != nil {
			return fmt.Errorf("remove roles: %w", err)
		}
		for _, r := range keep {
			if err := q.AddRole(ctx, identitydb.AddRoleParams{UserID: id, RoleCode: r}); err != nil {
				return fmt.Errorf("add role: %w", err)
			}
		}
	}
	if in.IsBlocked == nil {
		return nil
	}
	if err := q.SetBlocked(ctx, identitydb.SetBlockedParams{ID: id, IsBlocked: *in.IsBlocked}); err != nil {
		return fmt.Errorf("set blocked: %w", err)
	}
	if *in.IsBlocked {
		if err := q.DeleteUserSessions(ctx, id); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
	}
	return nil
}

func checkAdminLeft(ctx context.Context, q *identitydb.Queries, before, after User) error {
	wasAdmin := before.HasRole(RoleAdmin) && !before.IsBlocked
	isAdmin := after.HasRole(RoleAdmin) && !after.IsBlocked
	if !wasAdmin || isAdmin {
		return nil
	}
	left, err := q.CountActiveAdmins(ctx)
	if err != nil {
		return fmt.Errorf("count administrators: %w", err)
	}
	if left == 0 {
		return ErrLastAdmin
	}
	return nil
}

func addUserAudit(ctx context.Context, q *identitydb.Queries, actor *uuid.UUID, before, after User) error {
	type state struct {
		Roles     []Role `json:"roles"`
		IsBlocked bool   `json:"isBlocked"`
	}
	details, err := json.Marshal(map[string]state{
		"before": {before.Roles, before.IsBlocked},
		"after":  {after.Roles, after.IsBlocked},
	})
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	err = q.AddAuditEntry(ctx, identitydb.AddAuditEntryParams{
		ActorID: actor, Action: "user.update", TargetType: "user", TargetID: after.ID.String(), Details: details,
	})
	if err != nil {
		return fmt.Errorf("add audit entry: %w", err)
	}
	return nil
}

func (s *Service) inTx(ctx context.Context, fn func(*identitydb.Queries) error) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(s.q.WithTx(tx))
	})
}

func createSession(ctx context.Context, q *identitydb.Queries, userID uuid.UUID, device Device) (Session, error) {
	raw := make([]byte, sessionTokenLength)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails
	session := Session{
		Token:     base64.RawURLEncoding.EncodeToString(raw),
		ExpiresAt: time.Now().Add(SessionTTL),
	}
	err := q.CreateSession(ctx, identitydb.CreateSessionParams{
		TokenHash: hashToken(session.Token), UserID: userID, ExpiresAt: session.ExpiresAt, DeviceName: device.name(),
	})
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return session, nil
}

func getUser(ctx context.Context, q *identitydb.Queries, id uuid.UUID) (User, error) {
	row, err := q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return toUser(row), nil
}

func toUser(r identitydb.GetUserRow) User {
	roles := make([]Role, 0, len(r.Roles))
	for _, code := range r.Roles {
		roles = append(roles, Role(code))
	}
	return User{
		ID: r.ID, Email: r.Email, DisplayName: r.DisplayName, Roles: roles,
		ChannelID: r.ChannelID, IsBlocked: r.IsBlocked, CreatedAt: r.CreatedAt,
		IsEmailConfirmed: r.EmailConfirmedAt != nil,
	}
}

// hashToken uses a fast hash on purpose: the token has 256 random bits, so it
// cannot be guessed the way a password can.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func validateRegistration(in Registration) error {
	var check validation.Checker
	checkEmail(&check, in.Email)
	check.Line("displayName", in.DisplayName, minNameLength, maxNameLength)
	checkPassword(&check, "password", in.Password)
	return check.Err()
}

func checkEmail(check *validation.Checker, email string) {
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > maxEmailLength {
		check.Fail("email", "must be a valid email address")
	}
}

func checkPassword(check *validation.Checker, field, password string) {
	check.Length(field, password, minPasswordLength, maxPasswordLength)
	if isCommonPassword(password) {
		check.Fail(field, "is one of the most used passwords")
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
