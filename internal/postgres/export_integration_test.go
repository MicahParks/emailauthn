//go:build integration

package postgres

import "time"

func UseAcquireTimeout(d time.Duration) func() {
	old := acquireTimeout
	acquireTimeout = d
	return func() { acquireTimeout = old }
}
