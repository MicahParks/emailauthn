package janitor

import (
	"context"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
)

const securityEventBatch = 10_000

func (j *Janitor) pruneSecurityEvents(ctx context.Context, now time.Time) (int64, error) {
	days := j.SecurityEventRetentionDays
	if days <= 0 {
		days = LogKeepDays
	}
	before := now.AddDate(0, 0, -days)
	var total int64
	for {
		removed, err := j.DB.DeleteSecurityEventsBefore(ctx, sqlc.DeleteSecurityEventsBeforeParams{Before: before, RowLimit: securityEventBatch})
		total += removed
		if err != nil || removed < securityEventBatch {
			return total, err
		}
	}
}
