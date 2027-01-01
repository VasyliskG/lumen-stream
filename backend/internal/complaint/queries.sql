-- name: LockPublishedVideo :one
-- The lock makes parallel reports find the same case. It also waits for a
-- decision that is being made.
SELECT v.content_version, h.owner_id AS author_id
FROM videos v JOIN channels h ON h.id = v.channel_id
WHERE v.id = $1 AND v.status = 'published'
FOR UPDATE OF v;

-- name: LockPublishedComment :one
SELECT c.content_version, c.author_id
FROM comments c
LEFT JOIN videos v ON v.id = c.video_id
LEFT JOIN posts b ON b.id = c.post_id
WHERE c.id = $1 AND c.status = 'published' AND (v.status = 'published' OR b.published_version IS NOT NULL)
FOR UPDATE OF c;

-- name: LockPublishedPost :one
-- The report is about what the viewer sees, not about a newer version in the check.
SELECT b.published_version::integer AS content_version, h.owner_id AS author_id
FROM posts b JOIN channels h ON h.id = b.channel_id
WHERE b.id = $1 AND b.published_version IS NOT NULL
FOR UPDATE OF b;

-- name: FindReportCase :one
-- The open case, or a decision about this version. The decision is final, so a
-- new report only joins it and does not return the content to the queue.
SELECT id FROM review_cases
WHERE (video_id = sqlc.narg(video_id)::uuid OR comment_id = sqlc.narg(comment_id)::uuid
       OR post_id = sqlc.narg(post_id)::uuid)
  AND ((status = 'open' AND kind = 'report')
       OR (status <> 'open' AND content_version = sqlc.arg(content_version)))
ORDER BY status = 'open' DESC
LIMIT 1;

-- name: OpenReportCase :one
INSERT INTO review_cases (kind, video_id, comment_id, post_id, content_version)
VALUES ('report', sqlc.narg(video_id)::uuid, sqlc.narg(comment_id)::uuid, sqlc.narg(post_id)::uuid, sqlc.arg(content_version))
RETURNING id;

-- name: AddReport :execrows
INSERT INTO reports (case_id, reporter_id, content_version, reason, details)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (case_id, reporter_id, content_version) DO NOTHING;

-- name: LockOwnVideo :one
SELECT v.status, v.content_version
FROM videos v JOIN channels h ON h.id = v.channel_id
WHERE v.id = $1 AND h.owner_id = $2
FOR UPDATE OF v;

-- name: LockOwnComment :one
SELECT status, content_version FROM comments WHERE id = $1 AND author_id = $2 FOR UPDATE;

-- name: LockOwnChannel :one
SELECT status, content_version FROM channels WHERE id = $1 AND owner_id = $2 FOR UPDATE;

-- name: LockOwnPlaylist :one
SELECT status, content_version FROM playlists WHERE id = $1 AND owner_id = $2 FOR UPDATE;

-- name: LockOwnPost :one
SELECT b.status, b.content_version
FROM posts b JOIN channels h ON h.id = b.channel_id
WHERE b.id = $1 AND h.owner_id = $2
FOR UPDATE OF b;

-- name: OpenAppeal :one
INSERT INTO review_cases (kind, video_id, comment_id, channel_id, playlist_id, post_id, content_version, body)
VALUES ('appeal', sqlc.narg(video_id)::uuid, sqlc.narg(comment_id)::uuid, sqlc.narg(channel_id)::uuid,
        sqlc.narg(playlist_id)::uuid, sqlc.narg(post_id)::uuid, sqlc.arg(content_version), sqlc.arg(body))
RETURNING id;

-- name: GetRejection :one
-- Only the owner sees it, and only while the current version is rejected.
SELECT COALESCE(k.reason, '')::text AS reason, a.body, a.status, a.reason AS answer, a.created_at, a.decided_at
FROM (
    SELECT v.content_version FROM videos v JOIN channels o ON o.id = v.channel_id
    WHERE v.id = sqlc.narg(video_id)::uuid AND o.owner_id = sqlc.arg(owner_id) AND v.status = 'rejected'
    UNION ALL
    SELECT c.content_version FROM comments c
    WHERE c.id = sqlc.narg(comment_id)::uuid AND c.author_id = sqlc.arg(owner_id) AND c.status = 'rejected'
    UNION ALL
    SELECT h.content_version FROM channels h
    WHERE h.id = sqlc.narg(channel_id)::uuid AND h.owner_id = sqlc.arg(owner_id) AND h.status = 'rejected'
    UNION ALL
    SELECT p.content_version FROM playlists p
    WHERE p.id = sqlc.narg(playlist_id)::uuid AND p.owner_id = sqlc.arg(owner_id) AND p.status = 'rejected'
    UNION ALL
    SELECT b.content_version FROM posts b JOIN channels o ON o.id = b.channel_id
    WHERE b.id = sqlc.narg(post_id)::uuid AND o.owner_id = sqlc.arg(owner_id) AND b.status = 'rejected'
) content
LEFT JOIN content_checks k ON k.content_version = content.content_version AND k.status = 'rejected'
    AND (k.video_id = sqlc.narg(video_id)::uuid OR k.comment_id = sqlc.narg(comment_id)::uuid
         OR k.channel_id = sqlc.narg(channel_id)::uuid OR k.playlist_id = sqlc.narg(playlist_id)::uuid
         OR k.post_id = sqlc.narg(post_id)::uuid)
LEFT JOIN review_cases a ON a.kind = 'appeal' AND a.content_version = content.content_version
    AND (a.video_id = sqlc.narg(video_id)::uuid OR a.comment_id = sqlc.narg(comment_id)::uuid
         OR a.channel_id = sqlc.narg(channel_id)::uuid OR a.playlist_id = sqlc.narg(playlist_id)::uuid
         OR a.post_id = sqlc.narg(post_id)::uuid);
