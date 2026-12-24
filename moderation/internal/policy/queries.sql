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
