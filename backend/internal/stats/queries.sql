-- name: GetOwnChannel :one
SELECT c.id, COALESCE((SELECT sum(v.view_count) FROM videos v WHERE v.channel_id = c.id), 0)::bigint AS view_count
FROM channels c
WHERE c.owner_id = $1;

-- name: GetOwnVideo :one
SELECT v.id, v.channel_id, v.title, COALESCE(v.duration_ms, 0)::integer AS duration_ms, v.view_count
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.id = $1 AND c.owner_id = $2;

-- name: CountByDay :many
-- Days are numbered from 1 by their first moments. Empty days are missing.
SELECT width_bucket(e.created_at, sqlc.arg(days)::timestamptz[])::integer AS day, count(*) AS views
FROM watch_events e
JOIN videos v ON v.id = e.video_id
WHERE v.channel_id = sqlc.arg(channel_id)
  AND (sqlc.narg(video_id)::uuid IS NULL OR v.id = sqlc.narg(video_id))
  AND e.is_counted AND e.created_at >= sqlc.arg(since) AND e.created_at < sqlc.arg(until)
GROUP BY 1
ORDER BY 1;

-- name: ListTopVideos :many
SELECT v.id, v.title, count(*) AS views
FROM watch_events e
JOIN videos v ON v.id = e.video_id
WHERE v.channel_id = sqlc.arg(channel_id)
  AND e.is_counted AND e.created_at >= sqlc.arg(since) AND e.created_at < sqlc.arg(until)
GROUP BY v.id
ORDER BY views DESC, v.published_at DESC, v.id
LIMIT sqlc.arg(max_rows);

-- name: CountSubscribers :one
SELECT count(*) FROM subscriptions
WHERE channel_id = sqlc.arg(channel_id) AND created_at >= sqlc.arg(since) AND created_at < sqlc.arg(until);

-- name: CountReactions :one
SELECT (SELECT count(*) FROM likes l
        WHERE l.video_id = sqlc.arg(video_id)
          AND l.created_at >= sqlc.arg(since) AND l.created_at < sqlc.arg(until)) AS likes,
       (SELECT count(*) FROM comments k
        WHERE k.video_id = sqlc.arg(video_id) AND k.status = 'published'
          AND k.created_at >= sqlc.arg(since) AND k.created_at < sqlc.arg(until)) AS comments;

-- name: SumViews :one
-- One view is everything that a viewer did with a video while it counted only
-- once: the viewing that was counted and other viewings within a day after it,
-- for example after a reload of the page.
--
-- The time between two events of a viewing was watched when the position moved
-- forward and not faster than a player can play. The rest is a jump.
WITH counted AS (
    SELECT e.id, e.user_id, e.video_id, e.view_id, e.created_at, v.duration_ms
    FROM watch_events e
    JOIN videos v ON v.id = e.video_id
    WHERE v.channel_id = sqlc.arg(channel_id)
      AND (sqlc.narg(video_id)::uuid IS NULL OR v.id = sqlc.narg(video_id))
      AND e.is_counted AND e.created_at >= sqlc.arg(since) AND e.created_at < sqlc.arg(until)
), steps AS (
    SELECT c.id, c.duration_ms, p.kind, p.position_ms,
           p.position_ms - lag(p.position_ms) OVER viewing AS moved_ms,
           EXTRACT(EPOCH FROM p.created_at - lag(p.created_at) OVER viewing) * 1000 AS passed_ms
    FROM counted c
    JOIN watch_events p ON p.user_id = c.user_id AND p.video_id = c.video_id
     AND p.created_at > c.created_at - interval '1 day' AND p.created_at < c.created_at + interval '1 day'
     AND (p.view_id = c.view_id
          OR (p.created_at >= c.created_at AND NOT EXISTS (
              SELECT 1 FROM watch_events o
              WHERE o.user_id = p.user_id AND o.video_id = p.video_id AND o.view_id = p.view_id
                AND o.is_counted)))
    WINDOW viewing AS (PARTITION BY c.id, p.view_id ORDER BY p.id)
), views AS (
    SELECT id, duration_ms,
           -- The end may be some milliseconds before the stored duration.
           CASE WHEN bool_or(kind = 'finish') THEN duration_ms ELSE max(position_ms) END AS reached_ms,
           COALESCE(sum(moved_ms) FILTER (
               WHERE moved_ms > 0 AND moved_ms <= sqlc.arg(max_step_ms)::integer
                 AND moved_ms <= passed_ms * 2 + 2000), 0) AS watched_ms
    FROM steps
    GROUP BY id, duration_ms
)
SELECT a.views, a.viewers, a.other_viewers, w.watched_ms, w.average_share,
       -- How many views stopped between a mark and the next one.
       ARRAY(SELECT count(r.id)
             FROM generate_series(1, cardinality(sqlc.arg(marks)::integer[])) AS mark
             LEFT JOIN views r ON width_bucket(r.reached_ms, sqlc.arg(marks)::integer[]) = mark
             GROUP BY mark ORDER BY mark)::bigint[] AS stopped
FROM (SELECT count(*) AS views, count(DISTINCT c.user_id) AS viewers,
             -- The author knows what they watched, so they hide nobody.
             count(DISTINCT c.user_id) FILTER (WHERE c.user_id <> sqlc.arg(owner_id)::uuid) AS other_viewers
      FROM counted c) a
CROSS JOIN (SELECT COALESCE(sum(s.watched_ms), 0)::bigint AS watched_ms,
                   COALESCE(avg(LEAST(s.watched_ms::float8 / s.duration_ms, 1)), 0)::float8 AS average_share
            FROM views s) w;
