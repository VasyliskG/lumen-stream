-- name: ListClients :many
SELECT * FROM clients ORDER BY created_at, id;

-- name: CreateClient :one
INSERT INTO clients (name, requests_per_minute, is_active)
VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateClient :one
UPDATE clients SET name = $2, requests_per_minute = $3, is_active = $4
WHERE id = $1
RETURNING *;

-- name: ClientExists :one
SELECT EXISTS (SELECT 1 FROM clients WHERE id = $1);

-- name: ListKeys :many
SELECT id, prefix, scopes, created_at, revoked_at FROM api_keys
WHERE client_id = $1
ORDER BY created_at, id;

-- name: CreateKey :one
INSERT INTO api_keys (client_id, key_hash, prefix, scopes)
VALUES ($1, $2, $3, $4)
RETURNING id, prefix, scopes, created_at, revoked_at;

-- name: RevokeKey :execrows
UPDATE api_keys SET revoked_at = coalesce(revoked_at, now())
WHERE id = $1 AND client_id = $2;

-- name: Authenticate :one
SELECT c.id, c.requests_per_minute, k.scopes
FROM api_keys k
JOIN clients c ON c.id = k.client_id
WHERE k.key_hash = $1 AND k.revoked_at IS NULL AND c.is_active;
