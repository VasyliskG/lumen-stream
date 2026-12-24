-- name: CreateChannel :one
INSERT INTO channels (owner_id, handle, title, description)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UpdateChannel :execrows
UPDATE channels SET handle = $3, title = $4, description = $5
WHERE id = $1 AND owner_id = $2;

-- name: GetChannel :one
SELECT c.id, c.handle, c.title, c.description,
       (SELECT count(*) FROM subscriptions s WHERE s.channel_id = c.id) AS subscriber_count,
       EXISTS (SELECT 1 FROM subscriptions s
               WHERE s.channel_id = c.id AND s.user_id = sqlc.narg(viewer_id)) AS is_subscribed
FROM channels c
WHERE c.id = sqlc.arg(id);
