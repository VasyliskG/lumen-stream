-- name: ListThresholds :many
SELECT category, review_at, reject_at FROM thresholds
WHERE client_id = $1
ORDER BY category;

-- name: LockClient :exec
SELECT 1 FROM clients WHERE id = $1 FOR NO KEY UPDATE;

-- name: DeleteThresholds :exec
DELETE FROM thresholds WHERE client_id = $1;

-- name: AddThresholds :copyfrom
INSERT INTO thresholds (client_id, category, review_at, reject_at)
VALUES ($1, $2, $3, $4);

-- name: ListRules :many
SELECT id, kind, value, action, is_enabled, created_at FROM rules
WHERE client_id = $1
ORDER BY created_at, id;

-- name: CountRules :one
SELECT count(*) FROM rules WHERE client_id = $1;

-- name: CreateRule :one
INSERT INTO rules (client_id, kind, value, action, is_enabled)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, kind, value, action, is_enabled, created_at;

-- name: UpdateRule :one
UPDATE rules SET kind = $3, value = $4, action = $5, is_enabled = $6
WHERE id = $1 AND client_id = $2
RETURNING id, kind, value, action, is_enabled, created_at;

-- name: DeleteRule :execrows
DELETE FROM rules WHERE id = $1 AND client_id = $2;
