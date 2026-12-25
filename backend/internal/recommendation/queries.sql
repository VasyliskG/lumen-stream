-- name: TryLockUpdate :one
-- Only one worker counts at a time. The lock is free when the transaction ends.
SELECT pg_try_advisory_xact_lock(hashtext('recommendation.similarities'));

-- name: ListPublishedVideos :many
SELECT v.id, v.category_id,
       ARRAY(SELECT vt.tag_id FROM video_tags vt WHERE vt.video_id = v.id ORDER BY vt.tag_id)::bigint[] AS tag_ids
FROM videos v WHERE v.status = 'published' ORDER BY v.id;

-- name: ListVotes :many
-- A like, a place in a playlist or a view of more than half is one vote, and all
-- of them together are still one. A history that the user has cleared gives none.
SELECT p.user_id, p.video_id, EXTRACT(epoch FROM max(p.at))::bigint AS at
FROM (
    SELECT l.user_id, l.video_id, l.created_at AS at FROM likes l
    UNION ALL
    SELECT o.owner_id, i.video_id, o.created_at FROM playlist_items i JOIN playlists o ON o.id = i.playlist_id
    UNION ALL
    SELECT w.user_id, w.video_id, w.watched_at FROM watch_progress w JOIN videos d ON d.id = w.video_id
    WHERE w.is_finished OR w.position_ms::bigint * 2 > d.duration_ms
) p
JOIN videos v ON v.id = p.video_id AND v.status = 'published'
JOIN users u ON u.id = p.user_id AND NOT u.is_blocked
GROUP BY p.user_id, p.video_id
ORDER BY p.user_id, p.video_id;

-- name: KeepVideos :many
-- Returns the videos that still exist and does not let anyone delete them before
-- the end of the transaction. Without it a deletion could make the new rows
-- fail, or wait for the old rows while this transaction waits for the video.
SELECT id FROM videos WHERE id = ANY (sqlc.arg(ids)::uuid[]) ORDER BY id FOR KEY SHARE;

-- name: ClearSimilarities :exec
DELETE FROM video_similarities;

-- name: AddSimilarities :copyfrom
INSERT INTO video_similarities (video_id, similar_id, score) VALUES ($1, $2, $3);

-- name: ListSimilar :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM video_similarities s
JOIN videos v ON v.id = s.similar_id
JOIN channels c ON c.id = v.channel_id
WHERE s.video_id = sqlc.arg(video_id) AND v.status = 'published'
ORDER BY s.score DESC, v.view_count DESC, v.id
LIMIT sqlc.arg(max_rows);

-- name: ListAlike :many
-- Videos with the most common tags, then of the same category, then the popular
-- ones. They fill the places that similar videos leave empty.
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM videos v
JOIN channels c ON c.id = v.channel_id
JOIN videos own ON own.id = sqlc.arg(video_id)
LEFT JOIN (
    SELECT other.video_id, count(*) AS common
    FROM video_tags mine JOIN video_tags other ON other.tag_id = mine.tag_id
    WHERE mine.video_id = sqlc.arg(video_id)
    GROUP BY other.video_id
) t ON t.video_id = v.id
WHERE v.status = 'published' AND v.id <> own.id AND v.id <> ALL (sqlc.arg(picked)::uuid[])
ORDER BY COALESCE(t.common, 0) DESC, v.category_id = own.category_id DESC,
         v.view_count DESC, v.published_at DESC, v.id
LIMIT sqlc.arg(max_rows);
