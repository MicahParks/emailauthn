//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminListEventTypes(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	list := func(c *connect.Client) (*adminv1.ListEventTypesResponse, error) {
		return adminv1connect.NewSecurityEventServiceClient(c).ListEventTypes(h.ctx, &adminv1.ListEventTypesRequest{})
	}

	for _, c := range callers.all {
		t.Run(c.label, func(t *testing.T) {
			_, err := list(c.client)
			if c.invalid {
				wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
				return
			}
			if err != nil {
				t.Fatalf("%s was refused: %v", c.label, err)
			}
		})
	}

	got, err := list(callers.bootstrap)
	if err != nil {
		t.Fatal(err)
	}
	values := emailauthnv1.EventType_EVENT_TYPE_UNSPECIFIED.Descriptor().Values()
	if len(got.GetEventTypes()) != values.Len()-1 {
		t.Fatalf("%d event types, want every value but UNSPECIFIED (%d)", len(got.GetEventTypes()), values.Len()-1)
	}
	names := map[emailauthnv1.EventType]string{}
	seen := map[string]bool{}
	for _, e := range got.GetEventTypes() {
		if seen[e.GetDottedName()] {
			t.Fatalf("%s is listed twice", e.GetDottedName())
		}
		seen[e.GetDottedName()] = true
		names[e.GetType()] = e.GetDottedName()
	}
	for eventType, want := range map[emailauthnv1.EventType]string{
		emailauthnv1.EventType_EVENT_TYPE_USER_CREATED:               "user.created",
		emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_POLICY_UPDATED:     "sign_in_policy.updated",
		emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_SUCCEEDED:          "sign_in.succeeded",
		emailauthnv1.EventType_EVENT_TYPE_API_KEY_UPDATED:            "api_key.updated",
		emailauthnv1.EventType_EVENT_TYPE_MEMBER_ADDED:               "member.added",
		emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_SECRET_CREATED: "oidc_client.secret_created",
	} {
		if names[eventType] != want {
			t.Errorf("%s is named %q, want %q", eventType, names[eventType], want)
		}
	}
}
