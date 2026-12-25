package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// minPrefix is the shortest prefix that can tell keys apart. All keys start with
// the same letters, so a shorter one would fit any of them.
const minPrefix = 8

// ownMinimum is the lowest limit that the client of the platform can get here.
// The panel works with the same key, so with a limit of a few requests nobody
// could raise it again. New clients of the service have the same number.
const ownMinimum = 60

// Errors that callers are expected to handle. The first three tell an
// administrator why the service cannot be managed.
var (
	ErrNotConnected   = errors.New("the platform is not connected to the moderation service")
	ErrWrongKey       = errors.New("the moderation service does not accept the key of the platform")
	ErrNoAdminScope   = errors.New("the key of the platform has no admin scope")
	ErrClientNotFound = errors.New("client not found")
	ErrKeyNotFound    = errors.New("API key not found")
	ErrNameTaken      = errors.New("this client name is taken")
	ErrOwnKey         = errors.New("the platform itself uses this key or client, so moderation would stop")
	ErrOwnLimit       = fmt.Errorf("the platform needs at least %d requests per minute", ownMinimum)
)

// Scope is a permission of an API key. The service knows the possible values.
type Scope string

// ServiceClientInput is what an administrator can change.
type ServiceClientInput struct {
	Name              string `json:"name"`
	RequestsPerMinute int32  `json:"requestsPerMinute"`
	IsActive          bool   `json:"isActive"`
}

// ServiceClient is an application that uses the moderation service.
type ServiceClient struct {
	ServiceClientInput
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
}

// Key describes an API key without its secret part.
type Key struct {
	ID        uuid.UUID  `json:"id"`
	Prefix    string     `json:"prefix"`
	Scopes    []Scope    `json:"scopes"`
	CreatedAt time.Time  `json:"createdAt"`
	RevokedAt *time.Time `json:"revokedAt"`
	// IsOwn marks the key that the platform uses.
	IsOwn bool `json:"-"`
}

// Clients manages the clients of the moderation service and their keys. The
// platform writes down who has changed what, but never the keys themselves.
type Clients struct {
	auditor
	client *Client
}

// NewClients returns the clients of the service. Without a client every call
// answers ErrNotConnected.
func NewClients(pool *pgxpool.Pool, client *Client, logger *slog.Logger) *Clients {
	return &Clients{auditor: newAuditor(pool, logger), client: client}
}

// List returns all clients, the oldest first.
func (s *Clients) List(ctx context.Context) ([]ServiceClient, error) {
	if s.client == nil {
		return nil, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	clients, err := s.client.serviceClients(ctx)
	if err != nil {
		return nil, s.serviceError(ctx, err)
	}
	return clients, nil
}

// Create registers a client.
func (s *Clients) Create(ctx context.Context, actorID uuid.UUID, in ServiceClientInput) (ServiceClient, error) {
	var created ServiceClient
	err := s.change(ctx, actorID, func(ctx context.Context) (*change, error) {
		var err error
		if created, err = s.client.saveServiceClient(ctx, http.MethodPost, s.client.clientsURL, in); err != nil {
			return nil, err
		}
		return clientChange("create", created.ID, nil, &created.ServiceClientInput), nil
	})
	return created, err
}

// Update changes the limit of a client, renames or disables it. The client of the
// platform cannot be disabled or get a limit that is too low to work.
func (s *Clients) Update(ctx context.Context, actorID, id uuid.UUID, in ServiceClientInput) (ServiceClient, error) {
	var updated ServiceClient
	err := s.change(ctx, actorID, func(ctx context.Context) (*change, error) {
		before, err := s.client.serviceClient(ctx, id)
		if err != nil {
			return nil, err
		}
		isLow := in.RequestsPerMinute < min(ownMinimum, before.RequestsPerMinute)
		if !in.IsActive || isLow {
			keys, err := s.client.keys(ctx, id)
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(keys, func(k Key) bool { return k.IsOwn }) {
				if !in.IsActive {
					return nil, ErrOwnKey
				}
				return nil, ErrOwnLimit
			}
		}
		updated, err = s.client.saveServiceClient(ctx, http.MethodPut, s.client.clientsURL+"/"+id.String(), in)
		if err != nil {
			return nil, gone(err, ErrClientNotFound)
		}
		if updated.ServiceClientInput == before.ServiceClientInput {
			return nil, nil
		}
		return clientChange("update", id, &before.ServiceClientInput, &updated.ServiceClientInput), nil
	})
	return updated, err
}

// Keys returns the keys of a client, the oldest first, revoked ones too.
func (s *Clients) Keys(ctx context.Context, clientID uuid.UUID) ([]Key, error) {
	if s.client == nil {
		return nil, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	keys, err := s.client.keys(ctx, clientID)
	if err != nil {
		return nil, s.serviceError(ctx, err)
	}
	return keys, nil
}

// CreateKey issues a key. The full key is returned only here and is not stored.
func (s *Clients) CreateKey(ctx context.Context, actorID, clientID uuid.UUID, scopes []Scope) (Key, string, error) {
	var created Key
	var secret string
	err := s.change(ctx, actorID, func(ctx context.Context) (*change, error) {
		owner, err := s.client.serviceClient(ctx, clientID)
		if err != nil {
			return nil, err
		}
		if created, secret, err = s.client.createKey(ctx, clientID, scopes); err != nil {
			return nil, gone(err, ErrClientNotFound)
		}
		return keyChange("create", created.ID, nil, newKeyState(owner, created)), nil
	})
	if err != nil {
		return Key{}, "", err
	}
	return created, secret, nil
}

// RevokeKey makes a key useless. Revoking it again changes nothing. The key of
// the platform cannot be revoked.
func (s *Clients) RevokeKey(ctx context.Context, actorID, clientID, keyID uuid.UUID) error {
	return s.change(ctx, actorID, func(ctx context.Context) (*change, error) {
		owner, err := s.client.serviceClient(ctx, clientID)
		if err != nil {
			return nil, err
		}
		keys, err := s.client.keys(ctx, clientID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(keys, func(k Key) bool { return k.ID == keyID })
		switch {
		case i < 0:
			return nil, ErrKeyNotFound
		case keys[i].RevokedAt != nil:
			return nil, nil
		case keys[i].IsOwn:
			return nil, ErrOwnKey
		}
		address := s.client.keysURL(clientID) + "/" + keyID.String()
		if err := s.client.call(ctx, http.MethodDelete, address, nil, nil, maxResponseSize, nil); err != nil {
			return nil, gone(err, ErrKeyNotFound)
		}
		return keyChange("revoke", keyID, newKeyState(owner, keys[i]), nil), nil
	})
}

func (s *Clients) change(ctx context.Context, actorID uuid.UUID, call func(context.Context) (*change, error)) error {
	if s.client == nil {
		return ErrNotConnected
	}
	return s.auditor.change(ctx, actorID, call, s.serviceError)
}

func clientChange(verb string, id uuid.UUID, before, after *ServiceClientInput) *change {
	return &change{
		action: "moderation.client." + verb, targetType: "moderation_client", targetID: id.String(),
		before: before, after: after,
	}
}

// keyState is what the audit log keeps about a key.
type keyState struct {
	Client string  `json:"client"`
	Prefix string  `json:"prefix"`
	Scopes []Scope `json:"scopes"`
}

func newKeyState(owner ServiceClient, key Key) *keyState {
	return &keyState{Client: owner.Name, Prefix: key.Prefix, Scopes: key.Scopes}
}

func keyChange(verb string, id uuid.UUID, before, after *keyState) *change {
	return &change{
		action: "moderation.key." + verb, targetType: "moderation_key", targetID: id.String(),
		before: before, after: after,
	}
}

// serviceError passes on the errors that an administrator can correct and hides
// the others.
func (s *Clients) serviceError(ctx context.Context, err error) error {
	for _, known := range []error{ErrClientNotFound, ErrKeyNotFound, ErrOwnKey, ErrOwnLimit} {
		if errors.Is(err, known) {
			return known
		}
	}
	var answer *statusError
	if errors.As(err, &answer) {
		switch {
		case answer.status == http.StatusBadRequest && len(answer.fields) > 0:
			return &validation.Error{Fields: answer.fields}
		case answer.status == http.StatusConflict:
			return ErrNameTaken
		case answer.status == http.StatusUnauthorized:
			return ErrWrongKey
		case answer.status == http.StatusForbidden:
			return ErrNoAdminScope
		}
	}
	return unavailable(ctx, s.logger, err)
}

// gone turns 404 into notFound. It is for requests after a successful one, when
// 404 does not mean a wrong address.
func gone(err, notFound error) error {
	var answer *statusError
	if errors.As(err, &answer) && answer.status == http.StatusNotFound {
		return notFound
	}
	return err
}

func (c *Client) keysURL(clientID uuid.UUID) string {
	return c.clientsURL + "/" + clientID.String() + "/keys"
}

func (c *Client) serviceClients(ctx context.Context) ([]ServiceClient, error) {
	var clients []ServiceClient
	if err := c.call(ctx, http.MethodGet, c.clientsURL, nil, nil, maxListSize, &clients); err != nil {
		return nil, err
	}
	return clients, nil
}

// serviceClient finds one client in the list: the service has no operation for it.
func (c *Client) serviceClient(ctx context.Context, id uuid.UUID) (ServiceClient, error) {
	clients, err := c.serviceClients(ctx)
	if err != nil {
		return ServiceClient{}, err
	}
	i := slices.IndexFunc(clients, func(other ServiceClient) bool { return other.ID == id })
	if i < 0 {
		return ServiceClient{}, ErrClientNotFound
	}
	return clients[i], nil
}

func (c *Client) saveServiceClient(ctx context.Context, method, address string, in ServiceClientInput) (ServiceClient, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return ServiceClient{}, fmt.Errorf("encode client: %w", err)
	}
	var saved ServiceClient
	header := http.Header{"Content-Type": {"application/json"}}
	if err := c.call(ctx, method, address, header, body, maxResponseSize, &saved); err != nil {
		return ServiceClient{}, err
	}
	if saved.ID == uuid.Nil {
		return ServiceClient{}, errors.New("moderation answer: no client ID")
	}
	return saved, nil
}

func (c *Client) keys(ctx context.Context, clientID uuid.UUID) ([]Key, error) {
	var keys []Key
	if err := c.call(ctx, http.MethodGet, c.keysURL(clientID), nil, nil, maxListSize, &keys); err != nil {
		return nil, gone(err, ErrClientNotFound)
	}
	for i, k := range keys {
		keys[i].IsOwn = len(k.Prefix) >= minPrefix && strings.HasPrefix(c.key, k.Prefix)
	}
	return keys, nil
}

func (c *Client) createKey(ctx context.Context, clientID uuid.UUID, scopes []Scope) (Key, string, error) {
	body, err := json.Marshal(struct {
		Scopes []Scope `json:"scopes"`
	}{scopes})
	if err != nil {
		return Key{}, "", fmt.Errorf("encode key: %w", err)
	}
	var created struct {
		Key
		Secret string `json:"key"`
	}
	header := http.Header{"Content-Type": {"application/json"}}
	if err := c.call(ctx, http.MethodPost, c.keysURL(clientID), header, body, maxResponseSize, &created); err != nil {
		return Key{}, "", err
	}
	if created.ID == uuid.Nil || created.Secret == "" {
		return Key{}, "", errors.New("moderation answer: no API key")
	}
	return created.Key, created.Secret, nil
}
