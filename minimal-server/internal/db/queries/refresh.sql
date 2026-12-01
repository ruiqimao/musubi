-- name: GetLibraryRefresh :one
SELECT * FROM library_refresh WHERE id = 1;

-- name: SetLibraryRefresh :exec
UPDATE library_refresh SET running = ?, processed = ?, total = ?, seq = ? WHERE id = 1;

-- name: ListLibrarySeriesIDs :many
SELECT series_id FROM library_entries ORDER BY series_id;

-- name: SetRefreshStarted :exec
UPDATE library_refresh SET started = ? WHERE id = 1;
