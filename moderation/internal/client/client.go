// Package client manages the applications that use the service and their API keys.
package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/moderation/internal/client/clientdb"
	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound    = errors.New("client not found")
	ErrKeyNotFound = errors.New("API key not found")
	ErrNameTaken   = errors.New("this client name is taken")
	ErrInvalidKey  = errors.New("missing or invalid API key")
)

// Scope is a permission of an API key.
type Scope string

// Scopes that a key can have.
const (
	ScopeCheck     Scope = "check"
	ScopeReview    Scope = "review"
	ScopeConfigure Scope = "configure"
	ScopeAdmin     Scope = "admin"
)

var allScopes = []Scope{ScopeCheck, ScopeReview, ScopeConfigure, ScopeAdmin}

// Client is an application that uses the service.
type Client struct {
	ID                uuid.UUID
	Name              string
	RequestsPerMinute int32
	IsActive          bool
	CreatedAt         time.Time
}

// Input is what an administrator can change.
type Input struct {
	Name              string
	RequestsPerMinute int32
	IsActive          bool
}

// Key describes an API key without its secret part.
type Key struct {
	ID        uuid.UUID
	Prefix    string
	Scopes    []Scope
	CreatedAt time.Time
	RevokedAt *time.Time
}

// Caller is the client that sent a request, with the permissions of its key.
type Caller struct {
	ClientID          uuid.UUID
	RequestsPerMinute int32
	Scopes            []Scope
}

// Can reports whether the key has the scope.
func (c Caller) Can(scope Scope) bool {
	return slices.Contains(c.Scopes, scope)
}

// Service manages clients and keys.
type Service struct {
	pool *pgxpool.Pool
	q    *clientdb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: clientdb.New(pool)}
}

// List returns all clients, the oldest first.
func (s *Service) List(ctx context.Context) ([]Client, error) {
	rows, err := s.q.ListClients(ctx)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	clients := make([]Client, 0, len(rows))
	for _, row := range rows {
		clients = append(clients, Client(row))
	}
	return clients, nil
}

// Create registers a client.
func (s *Service) Create(ctx context.Context, in Input) (Client, error) {
	return create(ctx, s.q, in)
}

// CreateWithKey registers a client together with its first key, so a failure
// cannot leave a client without a key. It returns the full key.
func (s *Service) CreateWithKey(ctx context.Context, in Input, scopes []Scope) (Client, string, error) {
	var client Client
	var secret string
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if client, err = create(ctx, q, in); err != nil {
			return err
		}
		_, secret, err = createKey(ctx, q, client.ID, scopes)
		return err
	})
	if err != nil {
		return Client{}, "", err
	}
	return client, secret, nil
}

// Update changes the limits of a client, renames or disables it.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Input) (Client, error) {
	in, err := clean(in)
	if err != nil {
		return Client{}, err
	}
	row, err := s.q.UpdateClient(ctx, clientdb.UpdateClientParams{
		ID: id, Name: in.Name, RequestsPerMinute: in.RequestsPerMinute, IsActive: in.IsActive,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Client{}, ErrNotFound
	}
	if err != nil {
		return Client{}, saveError(err)
	}
	return Client(row), nil
}

// Keys returns the keys of a client, revoked ones too.
func (s *Service) Keys(ctx context.Context, clientID uuid.UUID) ([]Key, error) {
	exists, err := s.q.ClientExists(ctx, clientID)
	if err != nil {
		return nil, fmt.Errorf("find client: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}
	rows, err := s.q.ListKeys(ctx, clientID)
	if err != nil {
		return nil, fmt.Errorf("list keys: %w", err)
	}
	keys := make([]Key, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, newKey(clientdb.CreateKeyRow(row)))
	}
	return keys, nil
}

// CreateKey issues a key. The full key is returned only here.
func (s *Service) CreateKey(ctx context.Context, clientID uuid.UUID, scopes []Scope) (Key, string, error) {
	return createKey(ctx, s.q, clientID, scopes)
}

// RevokeKey makes a key useless. Revoking it again changes nothing.
func (s *Service) RevokeKey(ctx context.Context, clientID, keyID uuid.UUID) error {
	n, err := s.q.RevokeKey(ctx, clientdb.RevokeKeyParams{ID: keyID, ClientID: clientID})
	if err != nil {
		return fmt.Errorf("revoke key: %w", err)
	}
	if n == 0 {
		return ErrKeyNotFound
	}
	return nil
}

// Authenticate finds the owner of a key. It reads the database every time, so
// a revoked key or a disabled client stops working at once.
func (s *Service) Authenticate(ctx context.Context, secret string) (Caller, error) {
	row, err := s.q.Authenticate(ctx, hashSecret(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return Caller{}, ErrInvalidKey
	}
	if err != nil {
		return Caller{}, fmt.Errorf("find API key: %w", err)
	}
	return Caller{ClientID: row.ID, RequestsPerMinute: row.RequestsPerMinute, Scopes: toScopes(row.Scopes)}, nil
}

func create(ctx context.Context, q *clientdb.Queries, in Input) (Client, error) {
	in, err := clean(in)
	if err != nil {
		return Client{}, err
	}
	row, err := q.CreateClient(ctx, clientdb.CreateClientParams(in))
	if err != nil {
		return Client{}, saveError(err)
	}
	return Client(row), nil
}

func createKey(ctx context.Context, q *clientdb.Queries, clientID uuid.UUID, scopes []Scope) (Key, string, error) {
	if err := checkScopes(scopes); err != nil {
		return Key{}, "", err
	}
	names := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		names = append(names, string(scope))
	}
	secret := newSecret()
	row, err := q.CreateKey(ctx, clientdb.CreateKeyParams{
		ClientID: clientID, KeyHash: hashSecret(secret), Prefix: secret[:prefixLength], Scopes: names,
	})
	if database.ForeignKeyViolation(err) {
		return Key{}, "", ErrNotFound
	}
	if err != nil {
		return Key{}, "", fmt.Errorf("create key: %w", err)
	}
	return newKey(row), secret, nil
}

func newKey(row clientdb.CreateKeyRow) Key {
	return Key{
		ID: row.ID, Prefix: row.Prefix, Scopes: toScopes(row.Scopes), CreatedAt: row.CreatedAt, RevokedAt: row.RevokedAt,
	}
}

func toScopes(names []string) []Scope {
	scopes := make([]Scope, 0, len(names))
	for _, name := range names {
		scopes = append(scopes, Scope(name))
	}
	return scopes
}

func checkScopes(scopes []Scope) error {
	if len(scopes) == 0 {
		return validation.Field("scopes", "must not be empty")
	}
	for i, scope := range scopes {
		if !slices.Contains(allScopes, scope) {
			return validation.Field("scopes", "must contain only check, review, configure and admin")
		}
		if slices.Contains(scopes[:i], scope) {
			return validation.Field("scopes", "must not repeat")
		}
	}
	return nil
}

func clean(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	var check validation.Checker
	check.Line("name", in.Name, 1, 100)
	if in.RequestsPerMinute < 1 || in.RequestsPerMinute > 10000 {
		check.Fail("requestsPerMinute", "must be between 1 and 10000")
	}
	return in, check.Err()
}

func saveError(err error) error {
	if database.UniqueViolation(err) {
		return ErrNameTaken
	}
	return fmt.Errorf("save client: %w", err)
}
