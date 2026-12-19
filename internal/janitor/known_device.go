package janitor

import (
	"context"
	"time"
)

const knownDeviceKeep = 180 * 24 * time.Hour

func (j *Janitor) pruneKnownDevices(ctx context.Context, now time.Time) (int64, error) {
	return j.DB.DeleteKnownDevicesBefore(ctx, now.Add(-knownDeviceKeep))
}
