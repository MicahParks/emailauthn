package identity

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const knownDeviceWindow = 90 * 24 * time.Hour

func deviceHash(c Caller) []byte {
	h := sha256.New()
	h.Write(c.Project.ID[:])
	h.Write([]byte(c.Origin.UserAgent))
	return h.Sum(nil)
}

func (s *Service) SeeDevice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, now time.Time) (known bool, err error) {
	hash := deviceHash(c)
	last, err := q.GetKnownDeviceLastSeen(ctx, sqlc.GetKnownDeviceLastSeenParams{UserID: user.ID, DeviceHash: hash})
	switch {
	case err == nil:
		known = now.Sub(last) <= knownDeviceWindow
	case !postgres.IsNotFound(err):
		return false, fmt.Errorf("look up known device: %w", err)
	}
	if err := q.UpsertKnownDevice(ctx, sqlc.UpsertKnownDeviceParams{UserID: user.ID, DeviceHash: hash, Now: now}); err != nil {
		return false, fmt.Errorf("record known device: %w", err)
	}
	return known, nil
}
