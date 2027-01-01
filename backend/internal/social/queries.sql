-- name: AddLike :execrows
INSERT INTO likes (user_id, video_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveLike :execrows
DELETE FROM likes WHERE user_id = $1 AND video_id = $2;

-- name: ChangeLikeCount :exec
UPDATE videos SET like_count = like_count + sqlc.arg(delta)::bigint WHERE id = sqlc.arg(id);

-- name: AddPostLike :execrows
INSERT INTO post_likes (user_id, post_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemovePostLike :execrows
DELETE FROM post_likes WHERE user_id = $1 AND post_id = $2;

-- name: ChangePostLikeCount :exec
UPDATE posts SET like_count = like_count + sqlc.arg(delta)::bigint WHERE id = sqlc.arg(id);

-- name: GetChannelOwner :one
SELECT owner_id FROM channels WHERE id = $1;

-- name: Subscribe :exec
-- The event is for the statistics of the author. A repeated request adds none.
WITH joined AS (
    INSERT INTO subscriptions (user_id, channel_id) VALUES ($1, $2)
    ON CONFLICT DO NOTHING
    RETURNING user_id, channel_id
)
INSERT INTO subscription_events (user_id, channel_id, has_joined)
SELECT joined.user_id, joined.channel_id, true FROM joined;

-- name: Unsubscribe :exec
WITH gone AS (
    DELETE FROM subscriptions s WHERE s.user_id = $1 AND s.channel_id = $2
    RETURNING s.user_id, s.channel_id
)
INSERT INTO subscription_events (user_id, channel_id, has_joined)
SELECT gone.user_id, gone.channel_id, false FROM gone;

-- name: ListSubscriptions :many
SELECT c.id, c.handle, c.title, s.created_at
FROM subscriptions s
JOIN channels c ON c.id = s.channel_id
WHERE s.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (s.created_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY s.created_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows);
