//go:build integration

package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func TestDeleteUserRedactsQueuedWebhookEvents(t *testing.T) {
	const (
		address   = "queued@example.com"
		endUserIP = "203.0.113.44"
		agent     = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	)
	h := newHarness(t, nil)
	w := h.workspace()
	if _, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent:          proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String("https://hooks.example.com/redact")}.Build(),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	req := returnedFlowRequest(address)
	req.SetEndUserIpAddress(endUserIP)
	req.SetEndUserAgent(agent)
	created, err := backend.flows.CreateFlow(h.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	advanced, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, created.GetCode()))
	if err != nil || !advanced.HasResult() {
		t.Fatalf("sign-in = %v (%v)", advanced, err)
	}
	user := advanced.GetResult().GetUser()

	payloads := func() []string {
		t.Helper()
		rows, err := postgres.Strings(h.ctx, h.db, `
SELECT w.payload::TEXT FROM webhook_event AS w JOIN security_event AS e ON e.id = w.security_event_id
WHERE e.project_id = $1 AND e.user_id = $2 ORDER BY w.id`, mustID(t, w.project), mustID(t, user.GetName()))
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := strings.Join(payloads(), "\n")
	for _, want := range []string{address, endUserIP, agent, `"user"`} {
		if !strings.Contains(before, want) {
			t.Fatalf("the queued payloads never held %q, so their redaction goes unproven:\n%s", want, before)
		}
	}

	if _, err := backend.users.DeleteUser(h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(user.GetName()), RedactEvents: proto.Bool(true)}.Build()); err != nil {
		t.Fatal(err)
	}

	after := payloads()
	if len(after) == 0 {
		t.Fatal("no queued webhook event is left to check")
	}
	for _, raw := range after {
		for _, gone := range []string{address, endUserIP, agent} {
			if strings.Contains(raw, gone) {
				t.Fatalf("a queued webhook event still holds %q: %s", gone, raw)
			}
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			t.Fatal(err)
		}
		if _, ok := event["user"]; ok {
			t.Fatalf("a queued webhook event kept the user's record: %s", raw)
		}
		if _, ok := event["session"]; ok {
			t.Fatalf("a queued webhook event kept the session: %s", raw)
		}
		if detail, _ := event["detail"].(map[string]any); len(detail) != 0 {
			t.Fatalf("a queued webhook event kept its detail: %s", raw)
		}
		if event["email"] != redactedLabel && event["email"] != "" {
			t.Fatalf("a queued webhook event's email is %v", event["email"])
		}
	}
}
