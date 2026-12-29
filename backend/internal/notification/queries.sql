-- name: AddVideoNotification :exec
-- Tells the author about the result. A deleted video gives no row.
INSERT INTO notifications (user_id, kind, payload, dedup_key)
SELECT h.owner_id, sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(dedup_key)
FROM videos v
JOIN channels h ON h.id = v.channel_id
WHERE v.id = sqlc.arg(video_id)
ON CONFLICT (dedup_key) DO NOTHING;

-- name: AddNewVideoNotifications :exec
-- Those who subscribed later have found the video on the channel themselves.
INSERT INTO notifications (user_id, kind, payload, dedup_key)
SELECT s.user_id, 'new_video', sqlc.arg(payload), 'new_video:' || v.id || ':' || s.user_id
FROM videos v
JOIN subscriptions s ON s.channel_id = v.channel_id
WHERE v.id = sqlc.arg(video_id) AND s.created_at <= v.published_at
ON CONFLICT (dedup_key) DO NOTHING;

-- name: ListNewVideoRecipients :many
SELECT s.user_id
FROM videos v
JOIN subscriptions s ON s.channel_id = v.channel_id
WHERE v.id = sqlc.arg(video_id) AND s.created_at <= v.published_at;

-- name: GetVideoOwner :one
SELECT h.owner_id FROM videos v JOIN channels h ON h.id = v.channel_id WHERE v.id = $1;

-- name: GetCommentUsers :one
-- Nobody gets news about an answer to a comment that is deleted.
SELECT c.video_id, c.author_id, h.owner_id AS video_owner_id, t.author_id AS answered_user_id
FROM comments c
JOIN videos v ON v.id = c.video_id
JOIN channels h ON h.id = v.channel_id
LEFT JOIN comments t ON t.id = c.reply_to_id AND t.status <> 'deleted'
WHERE c.id = $1 AND c.status <> 'deleted';

-- name: AddNotification :exec
-- The user may be deleted after the event.
INSERT INTO notifications (user_id, kind, payload, dedup_key)
SELECT u.id, sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(dedup_key)
FROM users u
WHERE u.id = sqlc.arg(user_id)
ON CONFLICT (dedup_key) DO NOTHING;

-- name: GetChannelOwner :one
SELECT owner_id FROM channels WHERE id = $1;

-- name: GetPlaylistOwner :one
SELECT owner_id FROM playlists WHERE id = $1;

-- name: GetAppeal :one
-- A comment comes with its video, because the notification leads there.
SELECT v.id AS video_id, r.comment_id, r.channel_id, r.playlist_id, r.content_version,
       COALESCE(c.author_id, p.owner_id, h.owner_id)::uuid AS author_id
FROM review_cases r
LEFT JOIN comments c ON c.id = r.comment_id
LEFT JOIN playlists p ON p.id = r.playlist_id
LEFT JOIN videos v ON v.id = COALESCE(r.video_id, c.video_id)
LEFT JOIN channels h ON h.id = COALESCE(r.channel_id, v.channel_id)
WHERE r.id = $1 AND r.kind = 'appeal';

-- name: ListNotifications :many
-- The payload has only identifiers. The texts are read now and only if the user
-- may see them now, so a deleted video and a hidden one look the same.
SELECT n.id, n.kind, n.read_at, n.created_at,
       v.id AS video_id, v.title AS video_title, h.title AS channel_title,
       u.display_name AS comment_author, c.id AS comment_id, c.parent_id AS thread_id,
       COALESCE(CASE WHEN n.kind IN ('new_comment', 'comment_reply') OR c.content_version = (n.payload->>'contentVersion')::integer
            THEN left(c.body, sqlc.arg(excerpt_length)::integer) END, '')::text AS comment_body,
       COALESCE(CASE n.kind
           WHEN 'appeal_approved' THEN (SELECT r.reason FROM review_cases r WHERE r.id = (n.payload->>'appealId')::uuid)
           WHEN 'appeal_rejected' THEN (SELECT r.reason FROM review_cases r WHERE r.id = (n.payload->>'appealId')::uuid)
           WHEN 'video_failed' THEN CASE WHEN v.id IS NOT NULL THEN n.payload->>'failureCode' END
           WHEN 'video_rejected' THEN (
               SELECT k.reason FROM content_checks k
               WHERE k.video_id = v.id AND k.status = 'rejected'
                 AND k.content_version = (n.payload->>'contentVersion')::integer)
           WHEN 'comment_rejected' THEN (
               SELECT k.reason FROM content_checks k
               WHERE k.comment_id = c.id AND k.status = 'rejected'
                 AND k.content_version = (n.payload->>'contentVersion')::integer)
           ELSE (
               SELECT k.reason FROM content_checks k
               WHERE (k.channel_id = (n.payload->>'channelId')::uuid OR k.playlist_id = p.id) AND k.status = 'rejected'
                 AND k.content_version = (n.payload->>'contentVersion')::integer)
       END, '')::text AS reason,
       COALESCE(CASE WHEN p.content_version = (n.payload->>'contentVersion')::integer
            THEN p.title END, '')::text AS playlist_title,
       COALESCE(CASE WHEN n.payload->>'appealId' IS NULL THEN NULL
                     WHEN n.payload->>'commentId' IS NOT NULL THEN 'comment'
                     WHEN n.payload->>'channelId' IS NOT NULL THEN 'channel'
                     WHEN n.payload->>'playlistId' IS NOT NULL THEN 'playlist'
                     ELSE 'video' END, '')::text AS appeal_about
FROM notifications n
LEFT JOIN videos v ON v.id = (n.payload->>'videoId')::uuid
    AND (v.status = 'published'
         OR EXISTS (SELECT 1 FROM channels o WHERE o.id = v.channel_id AND o.owner_id = n.user_id))
LEFT JOIN channels h ON h.id = v.channel_id
LEFT JOIN comments c ON c.id = (n.payload->>'commentId')::uuid
    AND (c.status = 'published' OR (c.author_id = n.user_id AND c.status <> 'deleted'))
LEFT JOIN users u ON u.id = c.author_id
LEFT JOIN playlists p ON p.id = (n.payload->>'playlistId')::uuid AND p.owner_id = n.user_id
WHERE n.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (n.created_at, n.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountUnread :one
-- The header shows "99+", so there is no need to count further.
SELECT count(*) FROM (
    SELECT 1 FROM notifications
    WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL
    LIMIT sqlc.arg(max_count)
) unread;

-- name: MarkRead :execrows
UPDATE notifications SET read_at = now()
WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL AND created_at <= sqlc.arg(until);

-- name: DeleteOldNotifications :execrows
DELETE FROM notifications WHERE created_at < sqlc.arg(before);
