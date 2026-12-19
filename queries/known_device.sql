-- name: GetKnownDeviceLastSeen :one
SELECT last_seen_at FROM known_device WHERE user_id = $1 AND device_hash = $2;

-- name: UpsertKnownDevice :exec
INSERT INTO known_device (user_id, device_hash, first_seen_at, last_seen_at)
VALUES (sqlc.arg('user_id'), sqlc.arg('device_hash'), sqlc.arg('now'), sqlc.arg('now'))
ON CONFLICT (user_id, device_hash) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at;

-- name: DeleteKnownDevicesBefore :execrows
DELETE FROM known_device WHERE last_seen_at < $1;
