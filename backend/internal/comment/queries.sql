-- name: CreateComment :one
INSERT INTO comments (video_id, post_id, author_id, body, parent_id, reply_to_id)
VALUES (sqlc.narg(video_id), sqlc.narg(post_id), sqlc.arg(author_id), sqlc.arg(body), sqlc.narg(parent_id), sqlc.narg(reply_to_id))
RETURNING id, content_version;

-- name: LockReplyTarget :one
-- The lock keeps the comment published until the reply is stored.
SELECT COALESCE(parent_id, id)::uuid AS thread_id FROM comments
WHERE id = sqlc.arg(id) AND COALESCE(video_id, post_id) = sqlc.arg(target_id)::uuid AND status = 'published'
FOR SHARE;

-- name: LockOwnComment :one
SELECT id, video_id, post_id, parent_id FROM comments
WHERE id = $1 AND author_id = $2 AND status <> 'deleted'
FOR UPDATE;

-- name: UpdateComment :one
UPDATE comments
SET body = $2, content_version = content_version + 1, status = 'moderation', updated_at = now()
WHERE id = $1
RETURNING content_version;

-- name: LockThreadOf :exec
-- Everyone who adds or deletes replies locks the thread before the reply, so
-- parallel changes cannot wait for each other. A thread itself gives no row.
SELECT t.id FROM comments t
WHERE t.id = (SELECT c.parent_id FROM comments c WHERE c.id = $1)
FOR UPDATE;

-- name: DeleteComment :execrows
-- A comment with replies stays, see EmptyComment.
DELETE FROM comments c
WHERE c.id = $1 AND NOT EXISTS (SELECT 1 FROM comments r WHERE r.parent_id = c.id);

-- name: EmptyComment :exec
UPDATE comments
SET body = '', content_version = content_version + 1, status = 'deleted', updated_at = now()
WHERE id = $1;

-- name: DeleteEmptyThread :exec
DELETE FROM comments c
WHERE c.id = $1 AND c.status = 'deleted' AND NOT EXISTS (SELECT 1 FROM comments r WHERE r.parent_id = c.id);

-- name: GetComment :one
-- The answered name is shown only for a reply to a reply, and only while the
-- viewer may see that reply.
SELECT c.id, c.author_id, u.display_name AS author_name, c.body, c.status, c.parent_id, c.created_at, c.updated_at,
       tu.display_name AS reply_to_name,
       (SELECT count(*) FROM comments r WHERE r.parent_id = c.id AND r.status = 'published') AS reply_count,
       EXISTS (SELECT 1 FROM comments r
               WHERE r.parent_id = c.id AND r.status <> 'published' AND r.author_id = c.author_id) AS has_own_hidden_replies
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN comments t ON t.id = c.reply_to_id AND t.parent_id IS NOT NULL
    AND (t.status = 'published' OR t.author_id = c.author_id)
LEFT JOIN users tu ON tu.id = t.author_id
WHERE c.id = $1;

-- name: ListThreads :many
-- Everyone sees published comments; the author also sees the own ones that are
-- not published. Any other comment is listed only to hold the replies that the
-- viewer may see, and the service removes its text and author.
SELECT c.id, c.author_id, u.display_name AS author_name, c.body, c.status, c.parent_id, c.created_at, c.updated_at,
       NULL::text AS reply_to_name,
       (SELECT count(*) FROM comments r WHERE r.parent_id = c.id AND r.status = 'published') AS reply_count,
       EXISTS (SELECT 1 FROM comments r
               WHERE r.parent_id = c.id AND r.status <> 'published'
                 AND r.author_id = sqlc.narg(viewer_id)) AS has_own_hidden_replies
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE COALESCE(c.video_id, c.post_id) = sqlc.arg(target_id)::uuid AND c.parent_id IS NULL
  AND (sqlc.narg(id)::uuid IS NULL OR c.id = sqlc.narg(id)::uuid)
  AND (c.status = 'published'
       OR (c.author_id = sqlc.narg(viewer_id) AND c.status <> 'deleted')
       OR EXISTS (SELECT 1 FROM comments r
                  WHERE r.parent_id = c.id AND (r.status = 'published' OR r.author_id = sqlc.narg(viewer_id))))
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (c.created_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListReplies :many
-- Oldest first, so a conversation is read from the top.
SELECT c.id, c.author_id, u.display_name AS author_name, c.body, c.status, c.parent_id, c.created_at, c.updated_at,
       tu.display_name AS reply_to_name, 0::bigint AS reply_count, false AS has_own_hidden_replies
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN comments t ON t.id = c.reply_to_id AND t.parent_id IS NOT NULL
    AND (t.status = 'published' OR t.author_id = sqlc.narg(viewer_id))
LEFT JOIN users tu ON tu.id = t.author_id
WHERE c.parent_id = sqlc.arg(thread_id)::uuid
  AND (c.status = 'published' OR c.author_id = sqlc.narg(viewer_id))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (c.created_at, c.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at, c.id
LIMIT sqlc.arg(max_rows);
