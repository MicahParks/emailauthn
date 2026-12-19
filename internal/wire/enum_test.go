package wire

import (
	"testing"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
)

func TestEnumText(t *testing.T) {
	if got := EnumText(emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD); got != "reset_password" {
		t.Fatalf("intent text = %q", got)
	}
	if got := EnumText(emailauthnv1.EmailPreset_EMAIL_PRESET_UNSPECIFIED); got != "" {
		t.Fatalf("unspecified text = %q", got)
	}
	if got := EnumOf[emailauthnv1.EmailPreset]("code_and_link"); got != emailauthnv1.EmailPreset_EMAIL_PRESET_CODE_AND_LINK {
		t.Fatalf("preset of code_and_link = %v", got)
	}
	if got := EnumOf[emailauthnv1.EmailPreset]("carrier_pigeon"); got != emailauthnv1.EmailPreset_EMAIL_PRESET_UNSPECIFIED {
		t.Fatalf("preset of unknown = %v", got)
	}
}

func TestSecurityNoticeKindsAreTheRenderersInOrder(t *testing.T) {
	values := dashboardv1.SecurityNoticeKind(0).Descriptor().Values()
	if values.Len() != len(emailtmpl.SecurityNotices)+1 {
		t.Fatalf("%d kinds in the enum, %d in the renderer", values.Len()-1, len(emailtmpl.SecurityNotices))
	}
	for i, kind := range emailtmpl.SecurityNotices {
		want := dashboardv1.SecurityNoticeKind(i + 1)
		if got := EnumOf[dashboardv1.SecurityNoticeKind](kind); got != want {
			t.Errorf("EnumOf(%q) = %v, want %v", kind, got, want)
		}
		if got := EnumText(want); got != kind {
			t.Errorf("EnumText(%v) = %q, want %q", want, got, kind)
		}
	}
}

func TestEventTypeText(t *testing.T) {
	values := emailauthnv1.EventType(0).Descriptor().Values()
	seen := map[string]bool{}
	for i := 1; i < values.Len(); i++ {
		eventType := emailauthnv1.EventType(values.Get(i).Number())
		text := EventTypeText(eventType)
		if text == "" || seen[text] {
			t.Fatalf("%v has text %q", eventType, text)
		}
		seen[text] = true
		if got := EventTypeOf(text); got != eventType {
			t.Fatalf("EventTypeOf(%q) = %v, want %v", text, got, eventType)
		}
	}
	tests := map[string]struct {
		eventType emailauthnv1.EventType
		want      string
	}{
		"one-word resource":            {eventType: emailauthnv1.EventType_EVENT_TYPE_CHALLENGE_VERIFIED, want: "challenge.verified"},
		"multi-word verb":              {eventType: emailauthnv1.EventType_EVENT_TYPE_USER_PRIMARY_EMAIL_CHANGED, want: "user.primary_email_changed"},
		"multi-word resource":          {eventType: emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_SUCCEEDED, want: "sign_in.succeeded"},
		"longest resource wins":        {eventType: emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_POLICY_UPDATED, want: "sign_in_policy.updated"},
		"multi-word resource and verb": {eventType: emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_SECRET_CREATED, want: "oidc_client.secret_created"},
		"prefix of a resource":         {eventType: emailauthnv1.EventType_EVENT_TYPE_OIDC_AUTHORIZE_FAILED, want: "oidc.authorize_failed"},
		"email resource":               {eventType: emailauthnv1.EventType_EVENT_TYPE_EMAIL_MESSAGE_VIEWED, want: "email_message.viewed"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := EventTypeText(tc.eventType); got != tc.want {
				t.Fatalf("EventTypeText(%v) = %q, want %q", tc.eventType, got, tc.want)
			}
		})
	}
}
