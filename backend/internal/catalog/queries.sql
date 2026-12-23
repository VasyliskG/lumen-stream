-- name: ListCategories :many
SELECT id, slug, name FROM categories ORDER BY id;
