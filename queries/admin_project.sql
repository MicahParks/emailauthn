-- name: GetProjectForUpdate :one
SELECT * FROM project WHERE id = $1 AND NOT system FOR UPDATE;
