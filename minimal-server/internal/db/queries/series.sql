-- name: GetSeries :one
SELECT * FROM series WHERE id = ?;

-- name: UpsertSeries :exec
INSERT INTO series (id, source_id, catalog_upstream_id, data, seq) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET catalog_upstream_id = excluded.catalog_upstream_id, data = excluded.data, seq = excluded.seq;

-- name: ListChapters :many
SELECT * FROM chapters WHERE series_id = ? ORDER BY sort_key, id;

-- name: GetChapter :one
SELECT * FROM chapters WHERE id = ?;

-- name: UpsertChapter :exec
INSERT INTO chapters (id, series_id, sort_key, added_at, data, seq) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET series_id = excluded.series_id, sort_key = excluded.sort_key, data = excluded.data, seq = excluded.seq;

-- name: DeleteChapter :exec
DELETE FROM chapters WHERE id = ?;
