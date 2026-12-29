-- name: TryLockUpdate :one
-- Only one worker counts at a time. The lock is free when the transaction ends.
SELECT pg_try_advisory_xact_lock(hashtext('recommendation.similarities'));

-- name: ListPublishedVideos :many
SELECT v.id, v.category_id,
       ARRAY(SELECT vt.tag_id FROM video_tags vt WHERE vt.video_id = v.id ORDER BY vt.tag_id)::bigint[] AS tag_ids
FROM videos v WHERE v.status = 'published' ORDER BY v.id;

-- name: ListVotes :many
-- A like, a place in a playlist or a view of more than half is one vote, and all
-- of them together are still one. A half of a short video is only some seconds, so it
-- must be watched to the end; is_repeated means that it was, more than once. A
-- history that the user has cleared gives none. Without a user it returns the votes
-- of everyone. For one user only the votes after the last reset count. finish_count
-- does not know when a video was finished, so after a reset the events are counted.
WITH reset AS (
    SELECT COALESCE((SELECT f.reset_at FROM feed_resets f WHERE f.user_id = sqlc.narg(user_id)::uuid),
                    '-infinity'::timestamptz) AS at
)
SELECT p.user_id, p.video_id, EXTRACT(epoch FROM max(p.at))::bigint AS at, bool_or(p.is_repeated)::boolean AS is_repeated
FROM (
    SELECT l.user_id, l.video_id, l.created_at AS at, false AS is_repeated FROM likes l
    UNION ALL
    SELECT o.owner_id, i.video_id, o.created_at, false FROM playlist_items i JOIN playlists o ON o.id = i.playlist_id
    UNION ALL
    SELECT w.user_id, w.video_id, w.watched_at, d.is_short AND n.finished > 1
    FROM watch_progress w
    JOIN videos d ON d.id = w.video_id
    CROSS JOIN reset
    CROSS JOIN LATERAL (
        SELECT CASE WHEN reset.at = '-infinity' OR NOT d.is_short THEN w.finish_count
                    ELSE LEAST(w.finish_count, (
                        SELECT count(DISTINCT e.view_id) FROM watch_events e
                        WHERE e.user_id = w.user_id AND e.video_id = w.video_id
                          AND e.kind = 'finish' AND e.created_at > reset.at)) END AS finished
    ) n
    WHERE CASE WHEN d.is_short THEN n.finished > 0
               ELSE w.is_finished OR w.position_ms::bigint * 2 > d.duration_ms END
) p
CROSS JOIN reset
JOIN videos v ON v.id = p.video_id AND v.status = 'published'
JOIN users u ON u.id = p.user_id AND NOT u.is_blocked
WHERE (sqlc.narg(user_id)::uuid IS NULL OR p.user_id = sqlc.narg(user_id)) AND p.at > reset.at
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
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM video_similarities s
JOIN videos v ON v.id = s.similar_id
JOIN channels c ON c.id = v.channel_id
WHERE s.video_id = sqlc.arg(video_id) AND v.status = 'published'
  AND NOT EXISTS (SELECT 1 FROM hidden_videos h WHERE h.user_id = sqlc.narg(viewer_id) AND h.video_id = v.id)
  AND NOT EXISTS (SELECT 1 FROM hidden_channels h WHERE h.user_id = sqlc.narg(viewer_id) AND h.channel_id = v.channel_id)
ORDER BY s.score DESC, v.view_count DESC, v.id
LIMIT sqlc.arg(max_rows);

-- name: ListAlike :many
-- Videos with the most common tags, then of the same category, then the popular
-- ones. They fill the places that similar videos leave empty.
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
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
  AND NOT EXISTS (SELECT 1 FROM hidden_videos h WHERE h.user_id = sqlc.narg(viewer_id) AND h.video_id = v.id)
  AND NOT EXISTS (SELECT 1 FROM hidden_channels h WHERE h.user_id = sqlc.narg(viewer_id) AND h.channel_id = v.channel_id)
ORDER BY COALESCE(t.common, 0) DESC, v.category_id = own.category_id DESC,
         v.view_count DESC, v.published_at DESC, v.id
LIMIT sqlc.arg(max_rows);

-- name: ListFeedVideos :many
-- Votes are the same as in ListVotes. An approval counts only for the version
-- that viewers see now: of the check, of an appeal or of reports without a violation.
SELECT v.id, v.channel_id, c.owner_id, v.category_id, v.is_short, v.view_count, v.published_at::timestamptz AS published_at,
       ARRAY(SELECT vt.tag_id FROM video_tags vt WHERE vt.video_id = v.id ORDER BY vt.tag_id)::bigint[] AS tag_ids,
       COALESCE(n.votes, 0)::bigint AS votes, COALESCE(n.recent_votes, 0)::bigint AS recent_votes,
       (EXISTS (SELECT 1 FROM content_checks k
                WHERE k.video_id = v.id AND k.content_version = v.content_version
                  AND k.status = 'allowed' AND k.is_escalated)
        OR EXISTS (SELECT 1 FROM review_cases r
                   WHERE r.video_id = v.id AND r.content_version = v.content_version
                     AND r.status = 'allowed'))::boolean AS is_approved_by_moderator
FROM videos v
JOIN channels c ON c.id = v.channel_id
LEFT JOIN (
    SELECT g.video_id, count(*) AS votes, count(*) FILTER (WHERE g.voted_at >= sqlc.arg(recent_since)::timestamptz) AS recent_votes
    FROM (
        SELECT p.user_id, p.video_id, max(p.voted_at) AS voted_at
        FROM (
            SELECT l.user_id, l.video_id, l.created_at AS voted_at FROM likes l
            UNION ALL
            SELECT o.owner_id, i.video_id, o.created_at FROM playlist_items i JOIN playlists o ON o.id = i.playlist_id
            UNION ALL
            SELECT w.user_id, w.video_id, w.watched_at FROM watch_progress w JOIN videos d ON d.id = w.video_id
            WHERE CASE WHEN d.is_short THEN w.finish_count > 0
                       ELSE w.is_finished OR w.position_ms::bigint * 2 > d.duration_ms END
        ) p
        JOIN users u ON u.id = p.user_id AND NOT u.is_blocked
        GROUP BY p.user_id, p.video_id
    ) g
    GROUP BY g.video_id
) n ON n.video_id = v.id
WHERE v.status = 'published'
ORDER BY v.id;

-- name: ListRejections :many
-- Only the last decision about a video counts, so an author who has corrected a
-- video is not lowered for it. Channels without rejections are left out.
SELECT d.channel_id, count(*) AS decided, count(*) FILTER (WHERE d.status = 'rejected') AS rejected
FROM (
    SELECT DISTINCT ON (k.video_id) v.channel_id, k.status
    FROM content_checks k JOIN videos v ON v.id = k.video_id
    WHERE k.status IN ('allowed', 'rejected')
      -- A later decision about reports or an appeal does not change the time of the check.
      AND GREATEST(k.decided_at, (SELECT max(r.decided_at) FROM review_cases r
                                  WHERE r.video_id = k.video_id AND r.content_version = k.content_version))
          >= sqlc.arg(since)::timestamptz
    ORDER BY k.video_id, k.content_version DESC
) d
GROUP BY d.channel_id
HAVING count(*) FILTER (WHERE d.status = 'rejected') > 0;

-- name: ListFavouriteCategories :many
SELECT category_id FROM user_categories WHERE user_id = $1;

-- name: ListNeighbours :many
SELECT video_id, similar_id, score FROM video_similarities
WHERE video_id = ANY (sqlc.arg(video_ids)::uuid[])
ORDER BY video_id, score DESC, similar_id;

-- name: ListPlaced :many
-- The next videos of a saved feed. A video that was hidden after the feed was
-- made, by a moderator or by the viewer, is skipped, and the places of the others stay.
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title,
       array_position(sqlc.arg(ids)::uuid[], v.id)::integer AS place,
       EXISTS (SELECT 1 FROM subscriptions s
               WHERE s.channel_id = v.channel_id AND s.user_id = sqlc.narg(viewer_id)) AS is_subscribed
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.id = ANY (sqlc.arg(ids)::uuid[]) AND v.status = 'published'
  AND NOT EXISTS (SELECT 1 FROM hidden_videos h WHERE h.user_id = sqlc.narg(viewer_id) AND h.video_id = v.id)
  AND NOT EXISTS (SELECT 1 FROM hidden_channels h WHERE h.user_id = sqlc.narg(viewer_id) AND h.channel_id = v.channel_id)
ORDER BY place
LIMIT sqlc.arg(max_rows);

-- name: ListSkipped :many
-- Short videos that the viewer left at once after the last reset, the latest first.
SELECT p.video_id
FROM watch_progress p JOIN videos v ON v.id = p.video_id
WHERE p.user_id = $1 AND p.skipped_at IS NOT NULL AND v.is_short AND v.status = 'published'
  AND p.skipped_at > COALESCE((SELECT f.reset_at FROM feed_resets f WHERE f.user_id = $1), '-infinity'::timestamptz)
ORDER BY p.skipped_at DESC, p.video_id;

-- name: GetShortChannel :one
-- No row means that the viewers have no such short video.
SELECT channel_id FROM videos WHERE id = $1 AND status = 'published' AND is_short;

-- name: ListPlacedShorts :many
-- The same as ListPlaced with everything that the feed of short videos shows. The
-- page is chosen first, so the counts are only for its videos. A video opened by its
-- address is shown even when the viewer has hidden it.
SELECT v.id, v.title, v.description, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.view_count, v.like_count,
       v.width::integer AS width, v.height::integer AS height, v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title, v.place,
       (SELECT count(*) FROM comments k WHERE k.video_id = v.id AND k.status = 'published') AS comment_count,
       EXISTS (SELECT 1 FROM likes l
               WHERE l.video_id = v.id AND l.user_id = sqlc.narg(viewer_id)) AS is_liked,
       EXISTS (SELECT 1 FROM subscriptions s
               WHERE s.channel_id = v.channel_id AND s.user_id = sqlc.narg(viewer_id)) AS is_subscribed
FROM (
    SELECT o.*, array_position(sqlc.arg(ids)::uuid[], o.id)::integer AS place
    FROM videos o
    WHERE o.id = ANY (sqlc.arg(ids)::uuid[]) AND o.status = 'published'
      AND (o.id = sqlc.arg(opened)::uuid
           OR NOT EXISTS (SELECT 1 FROM hidden_videos h WHERE h.user_id = sqlc.narg(viewer_id) AND h.video_id = o.id)
           AND NOT EXISTS (SELECT 1 FROM hidden_channels h WHERE h.user_id = sqlc.narg(viewer_id) AND h.channel_id = o.channel_id))
    ORDER BY place
    LIMIT sqlc.arg(max_rows)
) v
JOIN channels c ON c.id = v.channel_id
ORDER BY v.place;

-- name: ListWatchedTitles :many
-- Of the given videos only those that are still in the history of the viewer.
SELECT v.id, v.title
FROM watch_progress p JOIN videos v ON v.id = p.video_id
WHERE p.user_id = sqlc.arg(user_id) AND v.id = ANY (sqlc.arg(ids)::uuid[]) AND v.status = 'published';

-- name: ListHiddenVideoIDs :many
SELECT video_id FROM hidden_videos WHERE user_id = $1 ORDER BY created_at DESC, video_id;

-- name: ListHiddenChannelIDs :many
SELECT channel_id FROM hidden_channels WHERE user_id = $1;

-- name: HideVideo :exec
INSERT INTO hidden_videos (user_id, video_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ShowVideo :exec
DELETE FROM hidden_videos WHERE user_id = $1 AND video_id = $2;

-- name: HideChannel :exec
INSERT INTO hidden_channels (user_id, channel_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ShowChannel :exec
DELETE FROM hidden_channels WHERE user_id = $1 AND channel_id = $2;

-- name: ListHiddenVideos :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title, h.created_at AS hidden_at
FROM hidden_videos h
JOIN videos v ON v.id = h.video_id
JOIN channels c ON c.id = v.channel_id
WHERE h.user_id = sqlc.arg(user_id) AND v.status = 'published'
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (h.created_at, v.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY h.created_at DESC, v.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListHiddenChannels :many
SELECT c.id, c.handle, c.title, h.created_at AS hidden_at
FROM hidden_channels h
JOIN channels c ON c.id = h.channel_id
WHERE h.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (h.created_at, c.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY h.created_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ResetFeed :exec
INSERT INTO feed_resets (user_id, reset_at) VALUES ($1, now())
ON CONFLICT (user_id) DO UPDATE SET reset_at = excluded.reset_at;
