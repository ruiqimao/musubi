-- name: LookupLocalID :one
SELECT local_id FROM id_map WHERE source_id = ? AND kind = ? AND upstream_id = ?;

-- name: InsertIDMap :exec
INSERT INTO id_map (source_id, kind, upstream_id, local_id) VALUES (?, ?, ?, ?);

-- name: LookupUpstreamID :one
SELECT source_id, kind, upstream_id FROM id_map WHERE local_id = ?;

-- name: ListSourceCatalogs :many
SELECT * FROM catalogs WHERE source_id = ? ORDER BY title, id;

-- name: GetCatalog :one
SELECT * FROM catalogs WHERE id = ?;

-- name: IsCatalogExposed :one
SELECT EXISTS (SELECT 1 FROM catalogs WHERE source_id = ? AND upstream_id = ?);

-- name: ListAllCatalogs :many
SELECT * FROM catalogs ORDER BY title, id;

-- name: UpsertCatalog :exec
INSERT INTO catalogs (id, source_id, upstream_id, title, data, seq) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (source_id, upstream_id) DO UPDATE SET title = excluded.title, data = excluded.data, seq = excluded.seq;

-- name: DeleteCatalog :exec
DELETE FROM catalogs WHERE id = ?;
