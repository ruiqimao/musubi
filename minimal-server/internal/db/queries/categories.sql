-- name: ListCategories :many
SELECT * FROM categories ORDER BY sort_order, id;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = ?;

-- name: NextCategorySortOrder :one
SELECT CAST(COALESCE(MAX(sort_order) + 1, 0) AS INTEGER) FROM categories;

-- name: InsertCategory :exec
INSERT INTO categories (id, name, sort_order, seq) VALUES (?, ?, ?, ?);

-- name: RenameCategory :exec
UPDATE categories SET name = ?, seq = ? WHERE id = ?;

-- name: SetCategorySortOrder :exec
UPDATE categories SET sort_order = ?, seq = ? WHERE id = ?;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE id = ?;

-- name: ListCategorySeries :many
SELECT series_id FROM library_entry_categories WHERE category_id = ?;

-- name: AddEntryCategory :execrows
INSERT INTO library_entry_categories (series_id, category_id) VALUES (?, ?)
ON CONFLICT DO NOTHING;

-- name: RemoveEntryCategory :execrows
DELETE FROM library_entry_categories WHERE series_id = ? AND category_id = ?;

-- name: ListEntryCategoryIDs :many
SELECT category_id FROM library_entry_categories WHERE series_id = ? ORDER BY category_id;
