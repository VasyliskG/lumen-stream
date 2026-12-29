-- name: ListCategories :many
SELECT id, slug, name, name_en FROM categories ORDER BY id;

-- name: CreateCategory :one
INSERT INTO categories (slug, name, name_en) VALUES ($1, $2, $3)
RETURNING id, slug, name, name_en;

-- name: LockCategory :one
SELECT id, slug, name, name_en FROM categories WHERE id = $1 FOR UPDATE;

-- name: RenameCategory :exec
UPDATE categories SET name = $2, name_en = $3 WHERE id = $1;

-- name: ListNewest :many
SELECT v.id, v.title, v.thumbnail_key, v.duration_ms::integer AS duration_ms, v.is_short, v.view_count,
       v.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title
FROM videos v
JOIN channels c ON c.id = v.channel_id
WHERE v.status = 'published'
  AND (sqlc.narg(is_short)::boolean IS NULL OR v.is_short = sqlc.narg(is_short))
  AND (sqlc.narg(channel_id)::uuid IS NULL OR v.channel_id = sqlc.narg(channel_id))
  AND (sqlc.narg(category_id)::smallint IS NULL OR v.category_id = sqlc.narg(category_id))
  AND (sqlc.narg(tag)::text IS NULL OR EXISTS (
       SELECT 1 FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
       WHERE vt.video_id = v.id AND t.name = sqlc.narg(tag)))
  AND (sqlc.narg(query)::text IS NULL OR v.id IN (
       SELECT t.id FROM videos t WHERE t.search @@ sqlc.narg(query)::text::tsquery
       UNION
       SELECT l.video_id FROM subtitle_lines l JOIN subtitles s ON s.video_id = l.video_id
       WHERE s.is_enabled AND l.search @@ sqlc.narg(query)::text::tsquery))
  AND (sqlc.narg(before_id)::uuid IS NULL
       OR (v.published_at, v.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY v.published_at DESC, v.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListRanked :many
-- The score is the number of views, or how well the text fits the query. Titles
-- weigh more than descriptions, and what is only said in the video always comes after
-- both.
WITH said AS MATERIALIZED (
    SELECT l.video_id, max(ts_rank(l.search, sqlc.narg(query)::text::tsquery)) AS rank
    FROM subtitle_lines l JOIN subtitles s ON s.video_id = l.video_id
    WHERE s.is_enabled AND l.search @@ sqlc.narg(query)::text::tsquery
    GROUP BY l.video_id
)
SELECT r.id, r.title, r.thumbnail_key, r.duration_ms::integer AS duration_ms, r.is_short, r.view_count,
       r.published_at::timestamptz AS published_at,
       c.id AS channel_id, c.handle AS channel_handle, c.title AS channel_title, r.score
FROM (
    SELECT v.*, (CASE WHEN sqlc.arg(by_relevance)::boolean
                 THEN CASE WHEN v.search @@ sqlc.narg(query)::text::tsquery
                      THEN 1000000 + ts_rank(v.search, sqlc.narg(query)::text::tsquery) * 1000000
                      ELSE said.rank * 1000000 END
                 ELSE v.view_count END)::bigint AS score
    FROM videos v
    LEFT JOIN said ON said.video_id = v.id
    WHERE v.status = 'published'
      AND (sqlc.narg(is_short)::boolean IS NULL OR v.is_short = sqlc.narg(is_short))
      AND (sqlc.narg(category_id)::smallint IS NULL OR v.category_id = sqlc.narg(category_id))
      AND (sqlc.narg(tag)::text IS NULL OR EXISTS (
           SELECT 1 FROM video_tags vt JOIN tags t ON t.id = vt.tag_id
           WHERE vt.video_id = v.id AND t.name = sqlc.narg(tag)))
      AND (sqlc.narg(query)::text IS NULL OR v.id IN (
       SELECT t.id FROM videos t WHERE t.search @@ sqlc.narg(query)::text::tsquery
       UNION
       SELECT said.video_id FROM said))
) r
JOIN channels c ON c.id = r.channel_id
WHERE sqlc.narg(before_id)::uuid IS NULL
   OR (r.score, r.published_at, r.id)
      < (sqlc.narg(before_score)::bigint, sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid)
ORDER BY r.score DESC, r.published_at DESC, r.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListMoments :many
-- The first place of every video where the words are said. A line also has the words of
-- the next one in its index, so a line that has all of them itself is better.
SELECT f.video_id, f.start_ms,
       (CASE WHEN f.is_whole THEN f.text ELSE concat_ws(' ', f.text, (
           SELECT n.text FROM subtitle_lines n
           WHERE n.video_id = f.video_id AND n.start_ms > f.start_ms AND n.text <> ''
           ORDER BY n.start_ms LIMIT 1)) END)::text AS phrase
FROM (
    SELECT DISTINCT ON (m.video_id) m.video_id, m.start_ms, m.text, m.is_whole
    FROM (
        SELECT l.video_id, l.start_ms, l.text, to_tsvector('simple', l.text) @@ sqlc.arg(query)::text::tsquery AS is_whole
        FROM subtitle_lines l JOIN subtitles s ON s.video_id = l.video_id
        WHERE l.video_id = ANY (sqlc.arg(video_ids)::uuid[]) AND s.is_enabled
          AND l.search @@ sqlc.arg(query)::text::tsquery
    ) m
    ORDER BY m.video_id, m.is_whole DESC, m.start_ms
) f;
