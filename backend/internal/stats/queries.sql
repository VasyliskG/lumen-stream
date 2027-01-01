-- name: GetOwnChannel :one
SELECT c.id, c.created_at, c.leavers_known_since,
       COALESCE((SELECT sum(v.view_count) FROM videos v WHERE v.channel_id = c.id), 0)::bigint AS view_count
FROM channels c
WHERE c.owner_id = $1;

-- name: GetOwnVideo :one
SELECT v.id, v.channel_id, v.title, COALESCE(v.duration_ms, 0)::integer AS duration_ms, v.view_count,
       v.is_short, v.created_at, v.published_at
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.id = $1 AND c.owner_id = $2;

-- name: CountSubscribers :one
SELECT count(*) FROM subscriptions
WHERE channel_id = sqlc.arg(channel_id) AND created_at >= sqlc.arg(since) AND created_at < sqlc.arg(until);

-- name: ListSubscriptionEvents :many
SELECT user_id, has_joined, created_at FROM subscription_events
WHERE channel_id = $1
ORDER BY created_at, id;

-- name: ListEarlierViewers :many
-- Who has watched the channel before the period.
SELECT DISTINCT e.user_id
FROM watch_events e
JOIN videos v ON v.id = e.video_id
WHERE v.channel_id = sqlc.arg(channel_id) AND e.is_counted AND e.created_at < sqlc.arg(since);

-- name: CountReactions :one
SELECT (SELECT count(*) FROM likes l
        WHERE l.video_id = sqlc.arg(video_id)
          AND l.created_at >= sqlc.arg(since) AND l.created_at < sqlc.arg(until)) AS likes,
       (SELECT count(*) FROM comments k
        WHERE k.video_id = sqlc.arg(video_id) AND k.status = 'published'
          AND k.created_at >= sqlc.arg(since) AND k.created_at < sqlc.arg(until)) AS comments;

-- name: ListVideos :many
-- Every video that the audience has ever seen, with the reactions of the period.
SELECT v.id, v.title, v.is_short, v.published_at::timestamptz AS published_at,
       (SELECT count(*) FROM likes l
        WHERE l.video_id = v.id
          AND l.created_at >= sqlc.arg(since) AND l.created_at < sqlc.arg(until)) AS likes,
       (SELECT count(*) FROM comments k
        WHERE k.video_id = v.id AND k.status = 'published'
          AND k.created_at >= sqlc.arg(since) AND k.created_at < sqlc.arg(until)) AS comments
FROM videos v
WHERE v.channel_id = sqlc.arg(channel_id) AND v.published_at IS NOT NULL
ORDER BY v.published_at DESC, v.id;

-- name: CountFirstViews :many
-- The views in the first day and the first week of a video and of the videos of the same
-- kind before it. A new video has lived less than that, so the others are counted at the
-- same age. The video itself comes first.
SELECT v.id, f.day_views, f.week_views
FROM (
    SELECT o.id, o.published_at FROM videos o
    WHERE o.channel_id = sqlc.arg(channel_id) AND o.is_short = sqlc.arg(is_short)
      AND (o.published_at, o.id) <= (sqlc.arg(published_at)::timestamptz, sqlc.arg(video_id)::uuid)
    ORDER BY o.published_at DESC, o.id DESC
    LIMIT sqlc.arg(max_rows)
) v
CROSS JOIN LATERAL (
    SELECT count(*) FILTER (WHERE e.created_at < v.published_at + interval '24 hours') AS day_views,
           count(*) AS week_views
    FROM watch_events e
    WHERE e.video_id = v.id AND e.is_counted AND e.created_at >= v.published_at
      AND e.created_at < v.published_at
          + LEAST(interval '168 hours', sqlc.arg(now)::timestamptz - sqlc.arg(published_at)::timestamptz)
) f
ORDER BY v.published_at DESC, v.id DESC;

-- name: ListViews :many
-- One view is everything that a viewer did with a video while it counted only
-- once: the viewing that was counted and other viewings within a day after it,
-- for example after a reload of the page.
--
-- The time between two events of a viewing was watched when the position moved
-- forward and not faster than a player can play. The rest is a jump.
WITH counted AS (
    SELECT e.id, e.user_id, e.video_id, e.view_id, e.created_at, e.source, e.search_query, v.duration_ms, v.is_short
    FROM watch_events e
    JOIN videos v ON v.id = e.video_id
    WHERE v.channel_id = sqlc.arg(channel_id)
      AND (sqlc.narg(video_id)::uuid IS NULL OR v.id = sqlc.narg(video_id))
      AND e.is_counted AND e.created_at >= sqlc.arg(since) AND e.created_at < sqlc.arg(until)
), steps AS (
    SELECT c.id, p.kind, p.position_ms,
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
), watched AS (
    SELECT id, bool_or(kind = 'finish') AS is_finished, max(position_ms) AS reached_ms,
           COALESCE(sum(moved_ms) FILTER (
               WHERE moved_ms > 0 AND moved_ms <= sqlc.arg(max_step_ms)::integer
                 AND moved_ms <= passed_ms * 2 + 2000), 0) AS watched_ms
    FROM steps
    GROUP BY id
)
SELECT c.user_id, c.video_id, c.created_at, c.source, c.search_query, c.is_short,
       c.duration_ms::integer AS duration_ms,
       -- The end may be some milliseconds before the stored duration.
       (CASE WHEN w.is_finished THEN c.duration_ms ELSE w.reached_ms END)::integer AS reached_ms,
       w.watched_ms::bigint AS watched_ms
FROM counted c
JOIN watched w ON w.id = c.id
ORDER BY c.created_at, c.id;
