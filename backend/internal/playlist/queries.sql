-- name: LockOwner :exec
-- New playlists of one user are created one after another, so the next request
-- counts everything the previous one has added.
SELECT pg_advisory_xact_lock(hashtextextended('playlists' || sqlc.arg(owner_id)::uuid::text, 0));

-- name: CountPlaylists :one
SELECT count(*) FROM playlists WHERE owner_id = $1;

-- name: CreatePlaylist :one
INSERT INTO playlists (owner_id, title, is_public) VALUES ($1, $2, $3)
RETURNING id;

-- name: ListPlaylists :many
SELECT p.id, p.owner_id, p.title, p.is_public,
       (SELECT count(*) FROM playlist_items i JOIN videos v ON v.id = i.video_id
        WHERE i.playlist_id = p.id AND v.status = 'published')::integer AS item_count,
       EXISTS (SELECT 1 FROM playlist_items i
               WHERE i.playlist_id = p.id AND i.video_id = sqlc.narg(video_id)::uuid) AS contains_video
FROM playlists p
WHERE p.owner_id = sqlc.arg(owner_id)
ORDER BY p.created_at DESC, p.id DESC;

-- name: GetVisible :one
-- A private playlist exists only for its owner.
SELECT id, owner_id, title, is_public FROM playlists
WHERE id = sqlc.arg(id) AND (is_public OR owner_id = sqlc.narg(viewer_id)::uuid);

-- name: ListVideos :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM playlist_items i
JOIN videos v ON v.id = i.video_id
JOIN channels c ON c.id = v.channel_id
WHERE i.playlist_id = $1 AND v.status = 'published'
ORDER BY i.position;

-- name: UpdatePlaylist :one
UPDATE playlists p SET title = sqlc.arg(title), is_public = sqlc.arg(is_public)
WHERE p.id = sqlc.arg(id) AND p.owner_id = sqlc.arg(owner_id)
RETURNING (SELECT count(*) FROM playlist_items i JOIN videos v ON v.id = i.video_id
           WHERE i.playlist_id = p.id AND v.status = 'published')::integer AS item_count;

-- name: DeletePlaylist :execrows
DELETE FROM playlists WHERE id = $1 AND owner_id = $2;

-- name: LockOwn :one
-- Changes of the videos of one playlist go one after another.
SELECT id FROM playlists WHERE id = $1 AND owner_id = $2 FOR UPDATE;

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
