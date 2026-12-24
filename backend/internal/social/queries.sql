-- name: AddLike :execrows
INSERT INTO likes (user_id, video_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveLike :execrows
DELETE FROM likes WHERE user_id = $1 AND video_id = $2;

-- name: ChangeLikeCount :exec
UPDATE videos SET like_count = like_count + sqlc.arg(delta)::bigint WHERE id = sqlc.arg(id);

-- name: GetChannelOwner :one
SELECT owner_id FROM channels WHERE id = $1;

-- name: Subscribe :exec
INSERT INTO subscriptions (user_id, channel_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: Unsubscribe :exec
DELETE FROM subscriptions WHERE user_id = $1 AND channel_id = $2;

-- name: ListSubscriptions :many
SELECT c.id, c.handle, c.title, s.created_at
FROM subscriptions s
JOIN channels c ON c.id = s.channel_id
WHERE s.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (s.created_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY s.created_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows);
