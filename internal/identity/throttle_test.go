package identity

import (
	"testing"
	"time"
)

func TestThrottleDelay(t *testing.T) {
	tests := map[string]struct {
		failures int32
		want     time.Duration
	}{
		"first":        {1, 0},
		"fifth (free)": {5, 0},
		"sixth":        {6, 30 * time.Second},
		"seventh":      {7, time.Minute},
		"eighth":       {8, 2 * time.Minute},
		"ninth":        {9, 4 * time.Minute},
		"tenth":        {10, 8 * time.Minute},
		"eleventh":     {11, 15 * time.Minute},
		"twelfth":      {12, 15 * time.Minute},
		"fiftieth":     {50, 15 * time.Minute},
		"hard limit":   {ThrottleHardLimit, 15 * time.Minute},
		"past it":      {1 << 30, 15 * time.Minute},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := ThrottleDelay(tc.failures); got != tc.want {
				t.Fatalf("ThrottleDelay(%d) = %s, want %s", tc.failures, got, tc.want)
			}
		})
	}
}
