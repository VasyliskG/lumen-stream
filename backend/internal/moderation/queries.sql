-- name: LockVideo :one
SELECT status, content_version, title, description, published_at FROM videos WHERE id = $1 FOR UPDATE;

-- name: GetContext :one
-- Runs after LockVideo as a separate statement: a query that waits for the lock
-- would still see the tags from before the wait.
SELECT ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = sqlc.arg(video_id)::uuid ORDER BY t.name)::text[] AS tags,
       EXISTS (SELECT 1 FROM content_checks k
               WHERE k.video_id = sqlc.arg(video_id)::uuid AND k.status = 'allowed'
                 AND k.content_version > sqlc.arg(reported_version)::integer) AS was_allowed;

-- name: GetReportedVersion :one
-- The last version that a moderator has rejected because of reports, or 0. An
-- approved appeal cancels the rejection.
SELECT COALESCE(max(r.content_version), 0)::integer
FROM review_cases r
WHERE (r.video_id = sqlc.narg(video_id)::uuid OR r.comment_id = sqlc.narg(comment_id)::uuid
       OR r.post_id = sqlc.narg(post_id)::uuid)
  AND r.kind = 'report' AND r.status = 'rejected'
  AND NOT EXISTS (
      SELECT 1 FROM review_cases a
      WHERE (a.video_id = r.video_id OR a.comment_id = r.comment_id OR a.post_id = r.post_id)
        AND a.kind = 'appeal' AND a.status = 'allowed' AND a.content_version = r.content_version);

-- name: WasAllowedAfter :one
SELECT EXISTS (SELECT 1 FROM content_checks k
               WHERE (k.video_id = sqlc.narg(video_id)::uuid OR k.comment_id = sqlc.narg(comment_id)::uuid
                      OR k.post_id = sqlc.narg(post_id)::uuid)
                 AND k.status = 'allowed' AND k.content_version > sqlc.arg(content_version));

-- name: GetOverruledStatus :one
-- What a moderator has decided about this version against its check.
SELECT status FROM content_checks
WHERE (video_id = sqlc.narg(video_id)::uuid OR comment_id = sqlc.narg(comment_id)::uuid
       OR channel_id = sqlc.narg(channel_id)::uuid OR playlist_id = sqlc.narg(playlist_id)::uuid
       OR post_id = sqlc.narg(post_id)::uuid)
  AND content_version = sqlc.arg(content_version) AND overruled_status IS NOT NULL;

-- name: DropOutdatedChecks :exec
-- Nobody will finish the check of a text that has been replaced.
DELETE FROM content_checks
WHERE video_id = sqlc.arg(video_id)::uuid AND content_version < sqlc.arg(content_version) AND status = 'pending';

-- name: StartCheck :exec
INSERT INTO content_checks (video_id, content_version)
VALUES (sqlc.arg(video_id)::uuid, sqlc.arg(content_version))
ON CONFLICT (video_id, content_version) WHERE video_id IS NOT NULL DO NOTHING;

-- name: FinishCheck :exec
UPDATE content_checks
SET status = sqlc.arg(status), external_id = sqlc.narg(external_id), reason = sqlc.narg(reason),
    categories = sqlc.arg(categories)::text[], is_escalated = sqlc.arg(is_escalated),
    is_platform_review = sqlc.arg(is_platform_review),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE video_id = sqlc.arg(video_id)::uuid AND content_version = sqlc.arg(content_version) AND overruled_status IS NULL;

-- name: SetVideoStatus :exec
UPDATE videos
SET status = sqlc.arg(status),
    published_at = CASE WHEN sqlc.arg(status) = 'published' THEN COALESCE(published_at, now()) ELSE published_at END
WHERE id = sqlc.arg(id);

-- name: ListAudioChecks :many
SELECT a.start_ms, a.external_id, a.verdict, a.categories, a.words
FROM audio_checks a JOIN content_checks k ON k.id = a.check_id
WHERE k.video_id = sqlc.arg(video_id)::uuid AND k.content_version = sqlc.arg(content_version)
ORDER BY a.start_ms;

-- name: SaveAudioCheck :exec
INSERT INTO audio_checks (check_id, start_ms, external_id, verdict, categories, words)
SELECT k.id, sqlc.arg(start_ms), sqlc.narg(external_id), sqlc.arg(verdict), sqlc.arg(categories)::text[], sqlc.narg(words)
FROM content_checks k
WHERE k.video_id = sqlc.arg(video_id)::uuid AND k.content_version = sqlc.arg(content_version)
ON CONFLICT DO NOTHING;

-- name: ListSuspiciousAudio :many
-- The excerpts that a moderator has to hear.
SELECT check_id, start_ms, external_id::uuid AS external_id FROM audio_checks
WHERE check_id = ANY (sqlc.arg(check_ids)::uuid[]) AND verdict = 'review' AND external_id IS NOT NULL
ORDER BY check_id, start_ms;

-- name: LockComment :one
SELECT status, content_version, body FROM comments WHERE id = $1 FOR UPDATE;

-- name: DropOutdatedCommentChecks :exec
DELETE FROM content_checks
WHERE comment_id = sqlc.arg(comment_id)::uuid AND content_version < sqlc.arg(content_version) AND status = 'pending';

-- name: StartCommentCheck :exec
INSERT INTO content_checks (comment_id, content_version)
VALUES (sqlc.arg(comment_id)::uuid, sqlc.arg(content_version))
ON CONFLICT (comment_id, content_version) WHERE comment_id IS NOT NULL DO NOTHING;

-- name: FinishCommentCheck :exec
UPDATE content_checks
SET status = sqlc.arg(status), external_id = sqlc.narg(external_id), reason = sqlc.narg(reason),
    categories = sqlc.arg(categories)::text[], is_escalated = sqlc.arg(is_escalated),
    is_platform_review = sqlc.arg(is_platform_review),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE comment_id = sqlc.arg(comment_id)::uuid AND content_version = sqlc.arg(content_version) AND overruled_status IS NULL;

-- name: SetCommentStatus :exec
-- updated_at stays: it is the time when the author changed the text.
UPDATE comments SET status = $2 WHERE id = $1;

-- name: LockChannel :one
SELECT status, content_version, COALESCE(draft_title, '')::text AS draft_title,
       COALESCE(draft_description, '')::text AS draft_description
FROM channels WHERE id = $1 FOR UPDATE;

-- name: LockPlaylist :one
SELECT status, content_version, title FROM playlists WHERE id = $1 FOR UPDATE;

-- name: LockSubtitles :one
SELECT status, content_version FROM subtitles WHERE video_id = $1 FOR UPDATE;

-- name: ListDraftLines :many
SELECT draft_text::text AS draft_text FROM subtitle_lines
WHERE video_id = $1 AND draft_text <> ''
ORDER BY start_ms;

-- name: SetSubtitlesStatus :exec
UPDATE subtitles SET status = $2 WHERE video_id = $1;

-- name: ListUnheardVideos :many
-- Processed videos without subtitles. The ones in moderation get theirs from it. The
-- smallest rendition has the same sound as the others.
SELECT DISTINCT ON (v.id) v.id, r.playlist_key
FROM videos v
JOIN video_renditions r ON r.video_id = v.id
WHERE v.status IN ('review', 'published', 'rejected')
  AND NOT EXISTS (SELECT 1 FROM subtitles s WHERE s.video_id = v.id)
ORDER BY v.id, r.height;

-- name: HasSubtitles :one
SELECT EXISTS (SELECT 1 FROM subtitles WHERE video_id = $1);

-- name: DropOutdatedNameChecks :exec
-- One of the identifiers is set here and in the next two queries.
DELETE FROM content_checks
WHERE (channel_id = sqlc.narg(channel_id)::uuid OR playlist_id = sqlc.narg(playlist_id)::uuid
       OR subtitles_id = sqlc.narg(subtitles_id)::uuid OR post_id = sqlc.narg(post_id)::uuid)
  AND content_version < sqlc.arg(content_version) AND status = 'pending';

-- name: StartNameCheck :exec
INSERT INTO content_checks (channel_id, playlist_id, subtitles_id, post_id, content_version)
VALUES (sqlc.narg(channel_id)::uuid, sqlc.narg(playlist_id)::uuid, sqlc.narg(subtitles_id)::uuid, sqlc.narg(post_id)::uuid,
        sqlc.arg(content_version))
ON CONFLICT DO NOTHING;

-- name: FinishNameCheck :exec
UPDATE content_checks
SET status = sqlc.arg(status), external_id = sqlc.narg(external_id), reason = sqlc.narg(reason),
    categories = sqlc.arg(categories)::text[], is_escalated = sqlc.arg(is_escalated),
    is_platform_review = sqlc.arg(is_platform_review),
    decided_at = CASE WHEN sqlc.arg(status) = 'review' THEN NULL ELSE now() END
WHERE (channel_id = sqlc.narg(channel_id)::uuid OR playlist_id = sqlc.narg(playlist_id)::uuid
       OR subtitles_id = sqlc.narg(subtitles_id)::uuid OR post_id = sqlc.narg(post_id)::uuid)
  AND content_version = sqlc.arg(content_version) AND overruled_status IS NULL;

-- name: ApproveChannel :exec
UPDATE channels
SET title = draft_title, description = draft_description, draft_title = NULL, draft_description = NULL,
    status = 'published', was_approved = true
WHERE id = $1;

-- name: SetChannelStatus :exec
UPDATE channels SET status = $2 WHERE id = $1;

-- name: SetPlaylistStatus :exec
UPDATE playlists SET status = $2 WHERE id = $1;

-- name: LockPost :one
SELECT status, content_version, published_version, published_at FROM posts WHERE id = $1 FOR UPDATE;

-- name: GetPostVersion :one
SELECT body, image_ids, options FROM post_versions WHERE post_id = $1 AND version = $2;

-- name: ApprovePost :exec
-- Everyone sees the newest version from now on. An appeal can return a version that was
-- published before, and that is not an edit.
UPDATE posts
SET status = 'published', published_version = content_version, published_at = COALESCE(published_at, now()),
    edited_at = CASE WHEN published_at IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM content_checks k
            WHERE k.post_id = posts.id AND k.content_version = posts.content_version
              AND k.overruled_status = 'allowed') THEN now()
                     ELSE edited_at END
WHERE posts.id = $1;

-- name: RejectPost :exec
-- The published version stays when the newer one is rejected. When reports are right, it
-- disappears, and a newer version goes on with its check.
UPDATE posts
SET status = CASE WHEN content_version = sqlc.arg(version)::integer THEN 'rejected' ELSE status END,
    published_version = NULLIF(published_version, sqlc.arg(version)::integer)
WHERE id = sqlc.arg(id);

-- name: SetPostStatus :exec
UPDATE posts SET status = $2 WHERE id = $1;

-- name: ListWaitingVideos :many
SELECT id, content_version FROM videos WHERE status = 'moderation' ORDER BY created_at, id;

-- name: ListWaitingComments :many
SELECT id, content_version FROM comments WHERE status = 'moderation' ORDER BY updated_at, id;

-- name: ListWaitingChannels :many
SELECT id, content_version FROM channels WHERE status = 'moderation' ORDER BY created_at, id;

-- name: ListWaitingPlaylists :many
SELECT id, content_version FROM playlists WHERE status = 'moderation' ORDER BY created_at, id;

-- name: ListWaitingSubtitles :many
SELECT video_id, content_version FROM subtitles WHERE status = 'moderation' ORDER BY created_at, video_id;

-- name: ListWaitingPosts :many
SELECT id, content_version FROM posts WHERE status = 'moderation' ORDER BY created_at, id;

-- name: ListQueue :many
-- Checks and appeals of old versions stay open, so the versions are compared. A
-- report follows the content and waits while a new version is checked. Content is
-- in the queue once, because each source needs another status of it. An edited post is
-- the exception: its published version can have reports while the new one is checked.
WITH entries AS (
    SELECT k.id, 'check'::text AS source, k.created_at, k.content_version, ''::text AS appeal,
           k.video_id, k.comment_id, k.channel_id, k.playlist_id, k.subtitles_id, k.post_id
    FROM content_checks k WHERE k.status = 'review'
    UNION ALL
    SELECT r.id, r.kind, r.created_at, r.content_version, r.body,
           r.video_id, r.comment_id, r.channel_id, r.playlist_id, NULL::uuid, r.post_id
    FROM review_cases r WHERE r.status = 'open'
), waiting AS (
    SELECT e.id, e.source, e.created_at, e.content_version, e.appeal,
           e.video_id, e.comment_id, e.channel_id, e.playlist_id, e.subtitles_id, e.post_id,
           COALESCE(c.status, h.status, p.status, s.status, v.status,
                    CASE WHEN e.source <> 'report' THEN b.status
                         WHEN b.published_version IS NOT NULL THEN 'published' END)::text AS content_status,
           COALESCE(c.content_version, h.content_version, p.content_version, s.content_version,
                    v.content_version,
                    CASE WHEN e.source <> 'report' THEN b.content_version ELSE b.published_version END)::integer AS current_version
    FROM entries e
    LEFT JOIN comments c ON c.id = e.comment_id
    LEFT JOIN videos v ON v.id = e.video_id
    LEFT JOIN channels h ON h.id = e.channel_id
    LEFT JOIN playlists p ON p.id = e.playlist_id
    LEFT JOIN subtitles s ON s.video_id = e.subtitles_id
    LEFT JOIN posts b ON b.id = e.post_id
)
SELECT w.id, w.source::text AS source, w.created_at::timestamptz AS created_at, w.current_version, w.appeal::text AS appeal,
       c.id AS comment_id, ch.id AS channel_id, p.id AS playlist_id, w.subtitles_id, v.id AS video_id,
       w.post_id, c.post_id AS comment_post_id,
       k.id AS check_id, k.external_id, k.reason, k.decided_by,
       COALESCE(k.is_escalated OR k.overruled_status IS NOT NULL, false)::boolean AS was_decided_by_person,
       u.id AS author_id, u.display_name AS author_name,
       COALESCE(v.title, ch.draft_title, p.title, '')::text AS title,
       COALESCE(v.description, ch.draft_description, '')::text AS description,
       COALESCE(c.body, bv.body, (SELECT string_agg(l.draft_text, E'\n' ORDER BY l.start_ms) FROM subtitle_lines l
                         WHERE l.video_id = w.subtitles_id AND l.draft_text <> ''), '')::text AS body,
       ARRAY(SELECT t.name FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
             WHERE vt.video_id = v.id ORDER BY t.name)::text[] AS tags,
       COALESCE(bv.options, '{}')::text[] AS options, COALESCE(bv.image_ids, '{}')::uuid[] AS image_ids,
       o.id AS report_case_id
FROM waiting w
LEFT JOIN comments c ON c.id = w.comment_id
LEFT JOIN videos v ON v.id = COALESCE(w.video_id, c.video_id, w.subtitles_id)
LEFT JOIN channels ch ON ch.id = w.channel_id
LEFT JOIN posts b ON b.id = w.post_id
LEFT JOIN post_versions bv ON bv.post_id = w.post_id AND bv.version = w.current_version
LEFT JOIN channels h ON h.id = COALESCE(w.channel_id, v.channel_id, b.channel_id)
LEFT JOIN playlists p ON p.id = w.playlist_id
LEFT JOIN content_checks k ON k.content_version = w.current_version
    AND (k.video_id = w.video_id OR k.comment_id = w.comment_id
         OR k.channel_id = w.channel_id OR k.playlist_id = w.playlist_id OR k.subtitles_id = w.subtitles_id
         OR k.post_id = w.post_id)
LEFT JOIN review_cases o ON o.kind = 'report' AND o.status = 'open'
    AND (o.video_id = w.video_id OR o.comment_id = w.comment_id OR (o.post_id = w.post_id AND w.source = 'report'))
JOIN users u ON u.id = COALESCE(c.author_id, p.owner_id, h.owner_id)
WHERE CASE w.source WHEN 'check' THEN w.content_status = 'review' AND w.content_version = w.current_version
                    WHEN 'appeal' THEN w.content_status = 'rejected' AND w.content_version = w.current_version
                    ELSE w.content_status = 'published' END
  AND (sqlc.arg(source)::text = '' OR w.source = sqlc.arg(source))
  AND (sqlc.arg(category)::text = '' OR sqlc.arg(category) = ANY (k.categories))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (w.created_at, w.id) > (sqlc.narg(after_time)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY w.created_at, w.id
LIMIT sqlc.arg(max_rows);

-- name: CountReports :many
-- A person who has reported two versions counts once.
SELECT case_id, reason, count(DISTINCT reporter_id) AS people
FROM reports WHERE case_id = ANY (sqlc.arg(case_ids)::uuid[])
GROUP BY case_id, reason
ORDER BY people DESC, reason;

-- name: CountReporters :many
SELECT case_id, count(DISTINCT reporter_id) AS people, max(content_version)::integer AS last_version
FROM reports WHERE case_id = ANY (sqlc.arg(case_ids)::uuid[])
GROUP BY case_id;

-- name: ListReportDetails :many
-- Only the newest ones: a popular video can get thousands.
SELECT d.case_id, d.details
FROM (SELECT r.case_id, r.details, r.created_at,
             row_number() OVER (PARTITION BY r.case_id ORDER BY r.created_at DESC, r.reporter_id) AS place
      FROM reports r
      WHERE r.case_id = ANY (sqlc.arg(case_ids)::uuid[]) AND r.details <> '') d
WHERE d.place <= sqlc.arg(max_details)::integer
ORDER BY d.case_id, d.place;

-- name: GetCheck :one
SELECT k.video_id, k.comment_id, k.channel_id, k.playlist_id, k.subtitles_id, k.post_id, k.content_version, k.external_id, k.status,
       k.is_platform_review, COALESCE(c.author_id, p.owner_id, h.owner_id)::uuid AS author_id
FROM content_checks k
LEFT JOIN comments c ON c.id = k.comment_id
LEFT JOIN playlists p ON p.id = k.playlist_id
LEFT JOIN videos v ON v.id = COALESCE(k.video_id, k.subtitles_id)
LEFT JOIN posts b ON b.id = k.post_id
LEFT JOIN channels h ON h.id = COALESCE(k.channel_id, v.channel_id, b.channel_id)
WHERE k.id = $1;

-- name: DecideCheck :exec
-- The moderator may be deleted between the decision and this change.
UPDATE content_checks k
SET status = sqlc.arg(status), reason = sqlc.arg(reason), decided_at = now(),
    decided_by = (SELECT u.id FROM users u WHERE u.id = sqlc.narg(decided_by)::uuid)
WHERE k.id = sqlc.arg(id);

-- name: GetCase :one
SELECT r.kind, r.video_id, r.comment_id, r.channel_id, r.playlist_id, r.post_id, r.content_version, r.status, r.decided_by,
       COALESCE(c.author_id, p.owner_id, h.owner_id)::uuid AS author_id
FROM review_cases r
LEFT JOIN comments c ON c.id = r.comment_id
LEFT JOIN playlists p ON p.id = r.playlist_id
LEFT JOIN videos v ON v.id = r.video_id
LEFT JOIN posts b ON b.id = r.post_id
LEFT JOIN channels h ON h.id = COALESCE(r.channel_id, v.channel_id, b.channel_id)
WHERE r.id = $1;

-- name: DecideCase :exec
UPDATE review_cases
SET status = sqlc.arg(status), reason = sqlc.arg(reason)::text, decided_by = sqlc.arg(decided_by)::uuid,
    content_version = sqlc.arg(content_version), decided_at = now()
WHERE id = sqlc.arg(id);

-- name: CloseReports :many
-- The moderator has seen the reports together with the check or the appeal.
UPDATE review_cases r
SET status = sqlc.arg(status), reason = sqlc.arg(reason)::text, content_version = sqlc.arg(content_version),
    decided_by = (SELECT u.id FROM users u WHERE u.id = sqlc.narg(decided_by)::uuid), decided_at = now()
WHERE (r.video_id = sqlc.narg(video_id)::uuid OR r.comment_id = sqlc.narg(comment_id)::uuid)
  AND r.kind = 'report' AND r.status = 'open'
RETURNING r.id;

-- name: GetRejection :one
-- Who has rejected this version: a person, or the automatic check.
SELECT decided_by, (is_escalated OR overruled_status IS NOT NULL)::boolean AS is_by_person
FROM content_checks
WHERE (video_id = sqlc.narg(video_id)::uuid OR comment_id = sqlc.narg(comment_id)::uuid
       OR channel_id = sqlc.narg(channel_id)::uuid OR playlist_id = sqlc.narg(playlist_id)::uuid
       OR post_id = sqlc.narg(post_id)::uuid)
  AND content_version = sqlc.arg(content_version);

-- name: Overrule :execrows
-- The first result stays for the statistics, together with its time.
UPDATE content_checks
SET overruled_status = COALESCE(overruled_status, status), status = sqlc.arg(status),
    reason = sqlc.arg(reason)::text, decided_by = sqlc.arg(decided_by)::uuid
WHERE (video_id = sqlc.narg(video_id)::uuid OR comment_id = sqlc.narg(comment_id)::uuid
       OR channel_id = sqlc.narg(channel_id)::uuid OR playlist_id = sqlc.narg(playlist_id)::uuid
       OR post_id = sqlc.narg(post_id)::uuid)
  AND content_version = sqlc.arg(content_version);

-- name: AddOverruled :exec
-- Content that was published without a check has no row yet.
INSERT INTO content_checks (video_id, comment_id, post_id, content_version, status, overruled_status, reason, decided_by, decided_at)
VALUES (sqlc.narg(video_id)::uuid, sqlc.narg(comment_id)::uuid, sqlc.narg(post_id)::uuid, sqlc.arg(content_version), 'rejected', 'allowed',
        sqlc.arg(reason)::text, sqlc.arg(decided_by)::uuid, now());

-- name: HasOtherModerator :one
SELECT EXISTS (SELECT 1 FROM users u
               JOIN user_roles r ON r.user_id = u.id AND r.role_code IN ('moderator', 'admin')
               WHERE NOT u.is_blocked AND u.id <> ALL (sqlc.arg(involved)::uuid[]));

-- name: AddAuditEntry :exec
-- The moderator may be deleted between the decision and this entry.
INSERT INTO audit_log (actor_id, action, target_type, target_id, details)
VALUES ((SELECT id FROM users WHERE id = sqlc.narg(actor_id)::uuid), sqlc.arg(action),
        sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(details));

-- name: LockSettings :exec
SELECT pg_advisory_xact_lock(hashtext('moderation.settings'));

-- name: CountChecks :one
-- A decision about a report or an appeal does not change what the check has found.
SELECT count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND result = 'allowed' AND NOT is_escalated) AS allowed,
       count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND result = 'rejected' AND NOT is_escalated) AS rejected,
       count(*) FILTER (WHERE created_at >= sqlc.arg(since) AND is_escalated) AS escalated,
       count(*) FILTER (WHERE decided_at >= sqlc.arg(since) AND result = 'rejected' AND is_escalated) AS confirmed,
       count(*) FILTER (WHERE decided_at >= sqlc.arg(since) AND result = 'allowed' AND is_escalated) AS dismissed
FROM (SELECT created_at, decided_at, is_escalated, COALESCE(overruled_status, status) AS result FROM content_checks) k;

-- name: CountCases :one
SELECT count(*) FILTER (WHERE kind = 'report' AND status = 'rejected') AS reports_confirmed,
       count(*) FILTER (WHERE kind = 'report' AND status = 'allowed') AS reports_dismissed,
       count(*) FILTER (WHERE kind = 'appeal' AND status = 'allowed') AS appeals_approved,
       count(*) FILTER (WHERE kind = 'appeal' AND status = 'rejected') AS appeals_rejected
FROM review_cases WHERE decided_at >= sqlc.arg(since)::timestamptz;

-- name: CountCategories :many
SELECT category::text AS category, count(*) AS checks
FROM content_checks, unnest(categories) AS category
WHERE created_at >= sqlc.arg(since)
GROUP BY category
ORDER BY checks DESC, category;
