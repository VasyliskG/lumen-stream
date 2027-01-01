-- name: GetOwnChannel :one
SELECT id FROM channels WHERE owner_id = $1;

-- name: LockOwnChannel :one
SELECT id FROM channels WHERE owner_id = $1 FOR UPDATE;

-- name: CreatePost :one
INSERT INTO posts (channel_id) VALUES ($1) RETURNING id, content_version;

-- name: AddVersion :exec
INSERT INTO post_versions (post_id, version, body, video_id, image_ids, options)
VALUES (sqlc.arg(post_id), sqlc.arg(version), sqlc.arg(body), sqlc.narg(video_id), sqlc.arg(image_ids)::uuid[],
        sqlc.arg(options)::text[]);

-- name: LockOwnPost :one
SELECT p.channel_id, p.content_version, p.published_version, p.published_at
FROM posts p JOIN channels h ON h.id = p.channel_id
WHERE p.id = $1 AND h.owner_id = $2
FOR UPDATE OF p;

-- name: GetOptions :one
SELECT options FROM post_versions WHERE post_id = $1 AND version = $2;

-- name: SubmitVersion :one
UPDATE posts SET content_version = content_version + 1, status = 'processing'
WHERE id = $1
RETURNING content_version;

-- name: IsOwnVideo :one
SELECT EXISTS (SELECT 1 FROM videos WHERE id = $1 AND channel_id = $2);

-- name: DeletePost :exec
DELETE FROM posts WHERE id = $1;

-- name: AddImage :one
INSERT INTO post_images (channel_id) VALUES ($1) RETURNING id;

-- name: DeleteUnusedImages :many
DELETE FROM post_images
WHERE channel_id = sqlc.arg(channel_id) AND post_id IS NULL AND created_at < sqlc.arg(before)
RETURNING id;

-- name: ListNewImages :many
-- The files of these images are not converted yet.
SELECT i.id FROM post_images i JOIN channels h ON h.id = i.channel_id
WHERE i.id = ANY (sqlc.arg(ids)::uuid[]) AND h.owner_id = sqlc.arg(owner_id) AND i.width IS NULL;

-- name: AttachImages :execrows
-- An image belongs to one post, so its file can be deleted together with the post.
UPDATE post_images SET post_id = sqlc.arg(post_id)::uuid
WHERE id = ANY (sqlc.arg(ids)::uuid[]) AND channel_id = sqlc.arg(channel_id)
  AND (post_id IS NULL OR post_id = sqlc.arg(post_id)::uuid);

-- name: ListImagesOfPost :many
SELECT id FROM post_images WHERE post_id = sqlc.arg(post_id)::uuid ORDER BY id;

-- name: Unpin :exec
UPDATE posts SET is_pinned = false WHERE channel_id = $1 AND is_pinned;

-- name: SetPinned :exec
UPDATE posts SET is_pinned = $2 WHERE id = $1;

-- name: GetVisible :one
-- Everyone sees published posts; the owner and moderators see all of them.
SELECT p.id FROM posts p JOIN channels h ON h.id = p.channel_id
WHERE p.id = sqlc.arg(id)
  AND (p.published_version IS NOT NULL OR h.owner_id = sqlc.narg(viewer_id)::uuid OR sqlc.arg(is_moderator)::boolean);

-- name: ListPosts :many
-- The owner gets the newest version, others get the published one. Only a moderator can
-- get a version that is not published, when there is no other.
SELECT p.id, p.channel_id, h.handle AS channel_handle, h.title AS channel_title, c.body, c.image_ids, c.options,
       p.like_count, p.is_pinned, p.edited_at, p.published_at, p.created_at, o.is_owner, p.status,
       (p.published_version IS NOT NULL)::boolean AS is_visible,
       COALESCE(p.published_at, p.created_at)::timestamptz AS listed_at,
       COALESCE(CASE WHEN o.is_owner AND p.status = 'rejected' THEN (
           SELECT k.reason FROM content_checks k
           WHERE k.post_id = p.id AND k.content_version = p.content_version) END, '')::text AS reason,
       v.id AS video_id, v.title AS video_title, v.thumbnail_key, v.duration_ms,
       EXISTS (SELECT 1 FROM post_likes l WHERE l.post_id = p.id AND l.user_id = sqlc.narg(viewer_id)::uuid) AS is_liked,
       (SELECT count(*) FROM comments m WHERE m.post_id = p.id AND m.status = 'published') AS comment_count,
       COALESCE((SELECT b.option FROM post_votes b
                 WHERE b.post_id = p.id AND b.user_id = sqlc.narg(viewer_id)::uuid), -1)::smallint AS own_option
FROM posts p
JOIN channels h ON h.id = p.channel_id
CROSS JOIN LATERAL (SELECT COALESCE(h.owner_id = sqlc.narg(viewer_id)::uuid, false)::boolean AS is_owner) o
JOIN post_versions c ON c.post_id = p.id
    AND c.version = CASE WHEN o.is_owner THEN p.content_version ELSE COALESCE(p.published_version, p.content_version) END
LEFT JOIN videos v ON v.id = c.video_id AND (v.status = 'published' OR o.is_owner)
WHERE (p.published_version IS NOT NULL OR o.is_owner OR sqlc.arg(is_moderator)::boolean)
  AND (sqlc.narg(id)::uuid IS NULL OR p.id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(channel_id)::uuid IS NULL OR p.channel_id = sqlc.narg(channel_id)::uuid)
  AND (sqlc.narg(subscriber_id)::uuid IS NULL OR p.channel_id IN (
       SELECT s.channel_id FROM subscriptions s WHERE s.user_id = sqlc.narg(subscriber_id)::uuid))
  AND (sqlc.narg(is_pinned)::boolean IS NULL OR p.is_pinned = sqlc.narg(is_pinned)::boolean)
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (COALESCE(p.published_at, p.created_at), p.id)
          < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY COALESCE(p.published_at, p.created_at) DESC, p.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ChannelExists :one
SELECT EXISTS (SELECT 1 FROM channels WHERE id = $1);

-- name: ListImages :many
SELECT id, width, height FROM post_images WHERE id = ANY (sqlc.arg(ids)::uuid[]);

-- name: CountVotes :many
SELECT post_id, option, count(*) AS votes FROM post_votes
WHERE post_id = ANY (sqlc.arg(post_ids)::uuid[])
GROUP BY post_id, option;

-- name: LockPoll :one
-- The lock keeps the poll published until the vote is stored.
SELECT cardinality(c.options)::integer AS options
FROM posts p JOIN post_versions c ON c.post_id = p.id AND c.version = p.published_version
WHERE p.id = $1
FOR SHARE OF p;

-- name: AddVote :exec
INSERT INTO post_votes (post_id, user_id, option) VALUES ($1, $2, $3)
ON CONFLICT (post_id, user_id) DO NOTHING;

-- name: GetVote :one
SELECT option FROM post_votes WHERE post_id = $1 AND user_id = $2;

-- name: GetForProcessing :one
SELECT p.status, p.content_version, c.image_ids
FROM posts p JOIN post_versions c ON c.post_id = p.id AND c.version = p.content_version
WHERE p.id = $1;

-- name: LockPost :one
SELECT status, content_version, published_version FROM posts WHERE id = $1 FOR UPDATE;

-- name: SetStatus :exec
UPDATE posts SET status = $2 WHERE id = $1;

-- name: GetImageSize :one
SELECT width, height FROM post_images WHERE id = $1;

-- name: SaveImage :execrows
UPDATE post_images SET width = sqlc.arg(width)::integer, height = sqlc.arg(height)::integer WHERE id = sqlc.arg(id);

-- name: DeleteOldVersions :exec
DELETE FROM post_versions c USING posts p
WHERE p.id = sqlc.arg(post_id) AND c.post_id = p.id AND c.version <> p.content_version
  AND c.version IS DISTINCT FROM p.published_version;

-- name: ListDroppedImages :many
SELECT i.id FROM post_images i
WHERE i.post_id = sqlc.arg(post_id)::uuid
  AND NOT EXISTS (SELECT 1 FROM post_versions c WHERE c.post_id = i.post_id AND i.id = ANY (c.image_ids));

-- name: DeleteImages :exec
DELETE FROM post_images WHERE id = ANY (sqlc.arg(ids)::uuid[]);

-- name: ListUnprocessed :many
SELECT id, content_version FROM posts WHERE status = 'processing' ORDER BY created_at, id;
