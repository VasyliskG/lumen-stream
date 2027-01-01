-- name: CountQueues :many
-- How much work waits in every queue. For the moderator it is what waits for a decision:
-- content after a check, reports and appeals.
SELECT 'conversion'::text AS queue, (SELECT count(*) FROM videos WHERE status = 'uploaded')
    + (SELECT count(*) FROM posts WHERE status = 'processing') AS waiting
UNION ALL
SELECT 'moderation', (SELECT count(*) FROM videos WHERE status = 'moderation')
    + (SELECT count(*) FROM comments WHERE status = 'moderation')
    + (SELECT count(*) FROM channels WHERE status = 'moderation')
    + (SELECT count(*) FROM playlists WHERE status = 'moderation')
    + (SELECT count(*) FROM posts WHERE status = 'moderation')
UNION ALL
SELECT 'subtitles', count(*) FROM subtitles WHERE status = 'moderation'
UNION ALL
SELECT 'moderator', (SELECT count(*) FROM videos WHERE status = 'review')
    + (SELECT count(*) FROM comments WHERE status = 'review')
    + (SELECT count(*) FROM channels WHERE status = 'review')
    + (SELECT count(*) FROM playlists WHERE status = 'review')
    + (SELECT count(*) FROM subtitles WHERE status = 'review')
    + (SELECT count(*) FROM posts WHERE status = 'review')
    + (SELECT count(*) FROM review_cases WHERE status = 'open')
UNION ALL
SELECT 'events', count(*) FROM outbox_events WHERE published_at IS NULL
ORDER BY queue;

-- name: CountFailedConversions :one
SELECT count(*) FROM transcode_jobs WHERE status = 'failed' AND updated_at > now() - interval '1 day';
