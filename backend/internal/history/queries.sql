-- name: LockProgress :exec
-- Events of one user about one video are saved one after another. The next
-- statements then see everything the previous event has written.
SELECT pg_advisory_xact_lock(hashtextextended(
    sqlc.arg(user_id)::uuid::text || sqlc.arg(video_id)::uuid::text, 0));

-- name: GetVideo :one
SELECT COALESCE(duration_ms, 0)::integer AS duration_ms, status = 'published' AS is_published
FROM videos WHERE id = $1;

-- name: AddEvent :one
-- Returns no row for a repeated event.
INSERT INTO watch_events (user_id, video_id, view_id, kind, position_ms)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: SaveProgress :exec
-- An event that comes late does not reopen a view that is already finished. A viewing
-- adds one to finish_count, however many times it says that it is finished.
INSERT INTO watch_progress AS p (user_id, video_id, position_ms, is_finished, finish_count, skipped_at)
SELECT sqlc.arg(user_id)::uuid, sqlc.arg(video_id)::uuid, sqlc.arg(position_ms)::integer,
       sqlc.arg(is_finished)::boolean, sqlc.arg(is_finished)::boolean::integer,
       CASE WHEN sqlc.arg(is_skipped)::boolean THEN now() END
WHERE sqlc.arg(is_finished)::boolean OR NOT EXISTS (
    SELECT 1 FROM watch_events e
    WHERE e.user_id = sqlc.arg(user_id) AND e.video_id = sqlc.arg(video_id)
      AND e.view_id = sqlc.arg(view_id) AND e.kind = 'finish')
ON CONFLICT (user_id, video_id) DO UPDATE
SET position_ms = excluded.position_ms, is_finished = excluded.is_finished, watched_at = excluded.watched_at,
    finish_count = p.finish_count + CASE WHEN EXISTS (
        SELECT 1 FROM watch_events e
        WHERE e.user_id = sqlc.arg(user_id) AND e.video_id = sqlc.arg(video_id)
          AND e.view_id = sqlc.arg(view_id) AND e.kind = 'finish' AND e.id <> sqlc.arg(event_id)::bigint)
        THEN 0 ELSE excluded.finish_count END,
    -- Whoever has watched to the end later has changed their mind.
    skipped_at = CASE WHEN NOT excluded.is_finished THEN COALESCE(excluded.skipped_at, p.skipped_at) END;

-- name: CountView :exec
-- The view counts when it is finished, or when both the clock and the position
-- have moved far enough from its first event: a pause or a jump is not watching.
-- Only a counted event keeps where the viewer came from: nothing else needs it.
WITH counted AS (
    UPDATE watch_events e
    SET is_counted = true, source = sqlc.narg(source), search_query = sqlc.narg(search_query)
    FROM (SELECT f.created_at, f.position_ms FROM watch_events f
          WHERE f.user_id = sqlc.arg(user_id) AND f.video_id = sqlc.arg(video_id)
            AND f.view_id = sqlc.arg(view_id)
          ORDER BY f.id LIMIT 1) first
    WHERE e.id = sqlc.arg(event_id)
      AND (e.kind = 'finish'
           OR (e.created_at >= first.created_at + make_interval(secs => sqlc.arg(min_watch_ms)::integer / 1000.0)
               AND abs(e.position_ms - first.position_ms) >= sqlc.arg(min_watch_ms)::integer))
      AND NOT EXISTS (
          SELECT 1 FROM watch_events p
          WHERE p.user_id = sqlc.arg(user_id) AND p.video_id = sqlc.arg(video_id)
            AND p.is_counted AND p.created_at > now() - interval '1 day')
    RETURNING e.video_id
)
UPDATE videos v SET view_count = v.view_count + 1 FROM counted WHERE v.id = counted.video_id;

-- name: ListHistory :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title,
       p.position_ms, p.is_finished, p.watched_at
FROM watch_progress p
JOIN videos v ON v.id = p.video_id
JOIN channels c ON c.id = v.channel_id
WHERE p.user_id = sqlc.arg(user_id)
  AND v.status = 'published'
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (p.watched_at, v.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY p.watched_at DESC, v.id DESC
LIMIT sqlc.arg(max_rows);

-- name: DeleteItem :execrows
DELETE FROM watch_progress p USING videos v
WHERE p.user_id = sqlc.arg(user_id) AND p.video_id = sqlc.arg(video_id)
  AND v.id = p.video_id AND v.status = 'published';

-- name: Clear :exec
DELETE FROM watch_progress WHERE user_id = $1;
