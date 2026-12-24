-- name: CreateComment :one
INSERT INTO comments (video_id, author_id, body) VALUES ($1, $2, $3)
RETURNING id, content_version;

-- name: GetComment :one
SELECT c.id, c.author_id, u.display_name AS author_name, c.body, c.status, c.created_at, c.updated_at
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE c.id = $1;

-- name: LockOwnComment :one
SELECT id, video_id, body FROM comments
WHERE id = $1 AND author_id = $2
FOR UPDATE;

-- name: UpdateComment :one
UPDATE comments
SET body = $2, content_version = content_version + 1, status = 'moderation', updated_at = now()
WHERE id = $1
RETURNING content_version;

-- name: DeleteComment :exec
DELETE FROM comments WHERE id = $1;

-- name: ListComments :many
-- Everyone sees published comments; the author also sees the own ones that
-- are not published.
SELECT c.id, c.author_id, u.display_name AS author_name, c.body, c.status, c.created_at, c.updated_at
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE c.video_id = sqlc.arg(video_id)
  AND (c.status = 'published' OR c.author_id = sqlc.narg(viewer_id))
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (c.created_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows);
