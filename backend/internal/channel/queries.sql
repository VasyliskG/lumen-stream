-- name: CreateChannel :one
-- Nobody has checked the texts yet, so others see only the handle.
INSERT INTO channels (owner_id, handle, title, draft_title, draft_description, status, was_approved)
VALUES (sqlc.arg(owner_id), sqlc.arg(handle), '@' || sqlc.arg(handle)::text, sqlc.arg(title)::text,
        sqlc.arg(description)::text, 'moderation', false)
RETURNING id, content_version;

-- name: LockOwnChannel :one
SELECT title, description, COALESCE(draft_title, title)::text AS own_title,
       COALESCE(draft_description, description)::text AS own_description, was_approved
FROM channels
WHERE id = $1 AND owner_id = $2
FOR UPDATE;

-- name: SetHandle :exec
UPDATE channels
SET handle = sqlc.arg(handle), title = CASE WHEN was_approved THEN title ELSE '@' || sqlc.arg(handle)::text END
WHERE id = sqlc.arg(id);

-- name: SubmitTexts :one
UPDATE channels
SET draft_title = sqlc.arg(title)::text, draft_description = sqlc.arg(description)::text,
    content_version = content_version + 1, status = 'moderation'
WHERE id = sqlc.arg(id)
RETURNING content_version;

-- name: DropDraft :exec
-- The new version makes a check that is still running outdated.
UPDATE channels
SET draft_title = NULL, draft_description = NULL, content_version = content_version + 1, status = 'published'
WHERE id = $1;

-- name: GetChannel :one
-- Only the owner sees the draft and knows that there is one.
SELECT c.id, c.handle,
       (CASE WHEN o.is_owner THEN COALESCE(c.draft_title, c.title) ELSE c.title END)::text AS title,
       (CASE WHEN o.is_owner THEN COALESCE(c.draft_description, c.description) ELSE c.description END)::text AS description,
       (SELECT count(*) FROM subscriptions s WHERE s.channel_id = c.id) AS subscriber_count,
       EXISTS (SELECT 1 FROM subscriptions s
               WHERE s.channel_id = c.id AND s.user_id = sqlc.narg(viewer_id)) AS is_subscribed,
       o.is_owner, c.status,
       COALESCE(CASE WHEN o.is_owner AND c.status = 'rejected' THEN (
           SELECT k.reason FROM content_checks k
           WHERE k.channel_id = c.id AND k.content_version = c.content_version) END, '')::text AS reason
FROM channels c
CROSS JOIN LATERAL (SELECT COALESCE(c.owner_id = sqlc.narg(viewer_id)::uuid, false)::boolean AS is_owner) o
WHERE c.id = sqlc.arg(id);
