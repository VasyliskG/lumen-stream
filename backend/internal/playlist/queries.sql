-- name: LockOwner :exec
-- New playlists of one user are created one after another, so the next request
-- counts everything the previous one has added.
SELECT pg_advisory_xact_lock(hashtextextended('playlists' || sqlc.arg(owner_id)::uuid::text, 0));

-- name: CountPlaylists :one
SELECT count(*) FROM playlists WHERE owner_id = $1;

-- name: CreatePlaylist :one
INSERT INTO playlists (owner_id, title, is_public, status) VALUES ($1, $2, $3, $4)
RETURNING id, content_version;

-- name: ListPlaylists :many
SELECT p.id, p.owner_id, p.title, p.is_public, p.status,
       COALESCE(CASE WHEN p.status = 'rejected' THEN (
           SELECT k.reason FROM content_checks k
           WHERE k.playlist_id = p.id AND k.content_version = p.content_version) END, '')::text AS reason,
       (SELECT count(*) FROM playlist_items i JOIN videos v ON v.id = i.video_id
        WHERE i.playlist_id = p.id AND v.status = 'published')::integer AS item_count,
       EXISTS (SELECT 1 FROM playlist_items i
               WHERE i.playlist_id = p.id AND i.video_id = sqlc.narg(video_id)::uuid) AS contains_video
FROM playlists p
WHERE p.owner_id = sqlc.arg(owner_id)
ORDER BY p.created_at DESC, p.id DESC;

-- name: GetVisible :one
-- A private playlist and one with a title that is not approved exist only for
-- their owner.
SELECT p.id, p.owner_id, p.title, p.is_public, p.status,
       COALESCE(CASE WHEN p.status = 'rejected' THEN (
           SELECT k.reason FROM content_checks k
           WHERE k.playlist_id = p.id AND k.content_version = p.content_version) END, '')::text AS reason
FROM playlists p
WHERE p.id = sqlc.arg(id)
  AND ((p.is_public AND p.status = 'published') OR p.owner_id = sqlc.narg(viewer_id)::uuid);

-- name: ListVideos :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM playlist_items i
JOIN videos v ON v.id = i.video_id
JOIN channels c ON c.id = v.channel_id
WHERE i.playlist_id = $1 AND v.status = 'published'
ORDER BY i.position;

-- name: UpdatePlaylist :exec
UPDATE playlists
SET title = $2, is_public = $3, status = $4, content_version = $5
WHERE id = $1;

-- name: DeletePlaylist :execrows
DELETE FROM playlists WHERE id = $1 AND owner_id = $2;

-- name: LockOwn :one
-- Changes of one playlist go one after another.
SELECT title, status, content_version FROM playlists WHERE id = $1 AND owner_id = $2 FOR UPDATE;

-- name: GetFill :one
-- Hidden videos take places too.
SELECT count(*) AS total, (COALESCE(max(position), -1) + 1)::integer AS next_position,
       COALESCE(bool_or(video_id = sqlc.arg(video_id)), false)::boolean AS contains_video
FROM playlist_items WHERE playlist_id = sqlc.arg(playlist_id);

-- name: AddItem :exec
INSERT INTO playlist_items (playlist_id, video_id, position) VALUES ($1, $2, $3);

-- name: RemoveItem :exec
DELETE FROM playlist_items WHERE playlist_id = $1 AND video_id = $2;

-- name: ListPlaces :many
SELECT i.video_id, i.position
FROM playlist_items i
JOIN videos v ON v.id = i.video_id
WHERE i.playlist_id = $1 AND v.status = 'published'
ORDER BY i.position;

-- name: SetPlaces :exec
UPDATE playlist_items i SET position = n.position
FROM (SELECT unnest(sqlc.arg(video_ids)::uuid[]) AS video_id,
             unnest(sqlc.arg(positions)::integer[]) AS position) n
WHERE i.playlist_id = sqlc.arg(playlist_id) AND i.video_id = n.video_id;
