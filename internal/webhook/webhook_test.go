package webhook

import (
	"testing"
	"time"
)

func TestSignVerify(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"name":"events/1","type":"EVENT_TYPE_USER_CREATED"}`)
	header := Sign("whsec_abc", now, body)
	tests := map[string]struct {
		secret string
		header string
		body   []byte
		now    time.Time
		want   bool
	}{
		"valid":             {secret: "whsec_abc", header: header, body: body, now: now.Add(30 * time.Second), want: true},
		"reordered parts":   {secret: "whsec_abc", header: "v1=" + header[len("t=1800000000,v1="):] + ", t=1800000000", body: body, now: now, want: true},
		"wrong secret":      {secret: "whsec_other", header: header, body: body, now: now},
		"edited body":       {secret: "whsec_abc", header: header, body: append([]byte(" "), body...), now: now},
		"stale":             {secret: "whsec_abc", header: header, body: body, now: now.Add(6 * time.Minute)},
		"from the future":   {secret: "whsec_abc", header: header, body: body, now: now.Add(-6 * time.Minute)},
		"edited timestamp":  {secret: "whsec_abc", header: "t=1800000001," + header[len("t=1800000000,"):], body: body, now: now},
		"no signature":      {secret: "whsec_abc", header: "t=1800000000", body: body, now: now},
		"empty header":      {secret: "whsec_abc", header: "", body: body, now: now},
		"garbage timestamp": {secret: "whsec_abc", header: "t=soon,v1=00", body: body, now: now},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Verify(tc.secret, tc.header, tc.body, tc.now, 5*time.Minute); got != tc.want {
				t.Fatalf("Verify = %v, want %v", got, tc.want)
			}
		})
	}
}
