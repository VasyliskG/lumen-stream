-- name: FindByKey :one
SELECT id FROM checks WHERE client_id = $1 AND idempotency_key = $2;

-- name: CreateCheck :execrows
INSERT INTO checks (id, client_id, idempotency_key, reference, verdict)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (client_id, idempotency_key) DO NOTHING;

-- name: AddItems :copyfrom
INSERT INTO check_items (check_id, position, label, kind, body, image_key, words)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: LockRules :many
-- A client may delete a rule while its content is analysed.
SELECT id FROM rules WHERE id = ANY(@ids::uuid[]) FOR KEY SHARE;

-- name: AddFindings :copyfrom
INSERT INTO findings (check_id, item_position, analyzer, category, confidence, explanation, rule_id,
                      phrase, start_ms, end_ms, is_exact)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: CheckExists :one
SELECT EXISTS (SELECT 1 FROM checks WHERE id = $1);

-- name: GetCheck :one
SELECT id, reference, verdict, created_at FROM checks
WHERE id = $1 AND client_id = $2;

-- name: ListChecks :many
SELECT id, reference, verdict, created_at FROM checks c
WHERE c.client_id = @client_id
  AND (sqlc.narg(ids)::uuid[] IS NULL OR c.id = ANY(sqlc.narg(ids)::uuid[]))
  AND (@category::text = '' OR EXISTS (
        SELECT 1 FROM findings f WHERE f.check_id = c.id AND f.category = @category))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
        OR (c.created_at, c.id) < (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at DESC, c.id DESC
LIMIT @max_rows;

-- name: ListQueue :many
SELECT id, reference, verdict, created_at FROM checks c
WHERE c.client_id = @client_id
  AND c.verdict = 'review'
  AND (sqlc.narg(ids)::uuid[] IS NULL OR c.id = ANY(sqlc.narg(ids)::uuid[]))
  AND NOT EXISTS (SELECT 1 FROM decisions d WHERE d.check_id = c.id)
  AND (@category::text = '' OR EXISTS (
        SELECT 1 FROM findings f WHERE f.check_id = c.id AND f.category = @category))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
        OR (c.created_at, c.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at, c.id
LIMIT @max_rows;

-- name: ListItems :many
SELECT check_id, position, label, kind, body, image_key FROM check_items
WHERE check_id = ANY(@check_ids::uuid[])
ORDER BY check_id, position;

-- name: GetWords :one
-- A check has at most one sound.
SELECT words FROM check_items WHERE check_id = $1 AND words IS NOT NULL;

-- name: ListFindings :many
SELECT check_id, item_position, analyzer, category, confidence, explanation, rule_id,
       phrase, start_ms, end_ms, is_exact
FROM findings
WHERE check_id = ANY(@check_ids::uuid[])
ORDER BY check_id, item_position, id;

-- name: ListDecisions :many
SELECT check_id, outcome, reason, moderator_ref, created_at FROM decisions
WHERE check_id = ANY(@check_ids::uuid[]);

-- name: CreateDecision :execrows
INSERT INTO decisions (check_id, outcome, reason, moderator_ref)
VALUES ($1, $2, $3, $4)
ON CONFLICT (check_id) DO NOTHING;
