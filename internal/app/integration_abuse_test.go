//go:build integration

package app_test

import (
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func retryDelay(t *testing.T, err error) time.Duration {
	t.Helper()
	wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("%v is not a Connect error", err)
	}
	for _, detail := range connectErr.Details() {
		message, detailErr := connectproto.UnmarshalErrorDetail(detail)
		if detailErr != nil {
			continue
		}
		if info, ok := message.(*errdetails.RetryInfo); ok && info.GetRetryDelay() != nil {
			return info.GetRetryDelay().AsDuration()
		}
	}
	t.Fatalf("%v carries no RetryInfo", err)
	return 0
}

func TestAbuseWindowRetryInfo(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")

	for i := range 5 {
		if _, err := backend.flows.CreateFlow(h.ctx, returnedFlowRequest("hourly@example.com")); err != nil {
			t.Fatalf("flow %d: %v", i+1, err)
		}
	}
	_, err := backend.flows.CreateFlow(h.ctx, returnedFlowRequest("hourly@example.com"))
	now := h.clock.Now()
	nextHour := now.UTC().Truncate(time.Hour).Add(time.Hour)
	if got := retryDelay(t, err); got != nextHour.Sub(now) {
		t.Fatalf("abuse window retry delay = %v, want the %v until the next clock hour", got, nextHour.Sub(now))
	}
}
