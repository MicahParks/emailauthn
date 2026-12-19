package delivery

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/mail"
)

func fixture(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", path))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type edit struct {
	old, new string
}

func edited(t *testing.T, raw []byte, edits ...edit) []byte {
	t.Helper()
	for _, e := range edits {
		if !bytes.Contains(raw, []byte(e.old)) {
			t.Fatalf("the fixture has no %q to edit", e.old)
		}
		raw = bytes.Replace(raw, []byte(e.old), []byte(e.new), 1)
	}
	return raw
}

func updates(t *testing.T, result Result, err error, want []Update) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.Updates, want) {
		t.Fatalf("updates = %+v\n         want %+v", result.Updates, want)
	}
}

func TestResendDocumentedEvents(t *testing.T) {
	const id, to = "56761188-7520-42d8-8898-ff6fc54ce618", "delivered@resend.dev"
	bounce := "The recipient's email address is on the suppression list because it has a recent history of producing hard bounces."
	tests := map[string]struct {
		file  string
		edits []edit
		want  []Update
	}{
		"delivered":             {file: "email.delivered.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Delivered}}},
		"bounced":               {file: "email.bounced.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: bounce}}},
		"bounced, transient":    {file: "email.bounced.json", edits: []edit{{`"type": "Permanent"`, `"type": "Transient"`}}, want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Detail: bounce}}},
		"bounced, undetermined": {file: "email.bounced.json", edits: []edit{{`"type": "Permanent"`, `"type": "Undetermined"`}}, want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Detail: bounce}}},
		"complained":            {file: "email.complained.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Complained, Permanent: true}}},
		"suppressed": {file: "email.suppressed.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true,
			Detail: "Resend has suppressed sending to this address because it is on the account-level suppression list. This does not count toward your bounce rate metric"}}},
		"delivery delayed": {file: "email.delivery_delayed.json"},
		"failed":           {file: "email.failed.json"},
		"sent":             {file: "email.sent.json"},
		"our tag": {file: "email.delivered.json", edits: []edit{{`"category": "confirm_email"`, `"message_ref": "ours-1"`}},
			want: []Update{{MessageID: "ours-1", ProviderMessageID: id, Recipient: to, Status: Delivered}}},
		"tags as a list": {file: "email.delivered.json", edits: []edit{{"{\n      \"category\": \"confirm_email\"\n    }", `[{"name": "message_ref", "value": "ours-1"}]`}},
			want: []Update{{ProviderMessageID: id, Recipient: to, Status: Delivered}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			body := edited(t, fixture(t, "resend/"+tc.file), tc.edits...)
			result, err := Parse(resendConfig, signResend(body, now), body, now, nil)
			updates(t, result, err, tc.want)
		})
	}
}

func TestResendSvixVector(t *testing.T) {
	cfg := mail.Config{Kind: mail.Resend, Resend: mail.ResendConfig{WebhookSecret: "whsec_plJ3nmyCDGBKInavdOK15jsl"}}
	body := []byte(`{"event_type":"ping","data":{"success":true}}`)
	signedAt := time.Unix(1731705121, 0)
	header := func(signature string) http.Header {
		h := http.Header{}
		h.Set("svix-id", "msg_loFOjxBNrRLzqYUf")
		h.Set("svix-timestamp", "1731705121")
		h.Set("svix-signature", signature)
		return h
	}
	tests := map[string]struct {
		header  http.Header
		at      time.Time
		wantErr error
	}{
		"published signature":      {header: header("v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt},
		"among rotated signatures": {header: header("v1,Zm9yZ2VkLXNpZ25hdHVyZS1mb3ItYS1yb3RhdGVkLWtleQ== v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt},
		"four minutes late":        {header: header("v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt.Add(4 * time.Minute)},
		"six minutes late":         {header: header("v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt.Add(6 * time.Minute), wantErr: ErrUnauthenticated},
		"six minutes early":        {header: header("v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt.Add(-6 * time.Minute), wantErr: ErrUnauthenticated},
		"another version":          {header: header("v1a,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0="), at: signedAt, wantErr: ErrUnauthenticated},
		"no signature":             {header: http.Header{}, at: signedAt, wantErr: ErrUnauthenticated},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(cfg, tc.header, body, tc.at, nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if len(result.Updates) != 0 {
				t.Fatalf("a ping produced %d updates", len(result.Updates))
			}
		})
	}
}

func TestPostmarkDocumentedEvents(t *testing.T) {
	const id, to = "883953f4-6105-42a2-a16a-77a8eac79483", "margareth@nasa.com"
	tests := map[string]struct {
		file  string
		edits []edit
		want  []Update
	}{
		"hard bounce": {file: "bounce-hardbounce.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: "Test bounce details"}}},
		"soft bounce, still active": {file: "bounce-hardbounce.json", edits: []edit{{`"Type": "HardBounce"`, `"Type": "SoftBounce"`}, {`"Inactive": true`, `"Inactive": false`}},
			want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Detail: "Test bounce details"}}},
		"soft bounce, deactivated": {file: "bounce-hardbounce.json", edits: []edit{{`"Type": "HardBounce"`, `"Type": "SoftBounce"`}},
			want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: "Test bounce details"}}},
		"auto-responder": {file: "bounce-hardbounce.json", edits: []edit{{`"Type": "HardBounce"`, `"Type": "AutoResponder"`}, {`"Inactive": true`, `"Inactive": false`}}},
		"unsubscribe, deactivated": {file: "bounce-hardbounce.json", edits: []edit{{`"Type": "HardBounce"`, `"Type": "Unsubscribe"`}},
			want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: "Test bounce details"}}},
		"no details": {file: "bounce-hardbounce.json", edits: []edit{{`"Details": "Test bounce details"`, `"Details": ""`}},
			want: []Update{{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: "The server was unable to deliver your message (ex: unknown user, mailbox not found)."}}},
		"delivery":       {file: "delivery.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Delivered}}},
		"spam complaint": {file: "spamcomplaint.json", want: []Update{{ProviderMessageID: id, Recipient: to, Status: Complained, Permanent: true}}},
		"our metadata": {file: "delivery.json", edits: []edit{{`"PropA": "some value"`, `"message_ref": "ours-1"`}},
			want: []Update{{MessageID: "ours-1", ProviderMessageID: id, Recipient: to, Status: Delivered}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			body := edited(t, fixture(t, "postmark/"+tc.file), tc.edits...)
			result, err := Parse(postmark, basic(postmarkUsername, postmarkPassword), body, now, nil)
			updates(t, result, err, tc.want)
		})
	}
}

func TestMailgunDocumentedEvents(t *testing.T) {
	const key = "mailgun-webhook-signing-key"
	cfg := mail.Config{Kind: mail.Mailgun, Mailgun: mail.MailgunConfig{WebhookSigningKey: key}}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(timestamp + "e0b5477167110d68991efc6b9f89f0a11066af27834600e123"))
	signature := map[string]string{"timestamp": timestamp, "token": "e0b5477167110d68991efc6b9f89f0a11066af27834600e123", "signature": hex.EncodeToString(mac.Sum(nil))}
	tests := map[string]struct {
		file  string
		edits []edit
		want  []Update
	}{
		"delivered": {file: "delivered.json", want: []Update{{ProviderMessageID: "20260203192030.53383e583ab41f62@sample.mailgun.com", Recipient: "recipient@sample.mailgun.com", Status: Delivered}}},
		"permanent failure": {file: "failed-permanent-bounce.json", want: []Update{{ProviderMessageID: "20260212174255.58bbb7ce85a423e5@mailgun.com", Recipient: "badrecipient@sample.mailgun.com", Status: Bounced, Permanent: true,
			Detail: "5.5.0 Requested action not taken: mailbox unavailable (S2017062302). [BN3PEPF0000B36D.namprd21.prod.outlook.com 2026-02-12T17:42:55.527Z 08DE657A58651558]"}}},
		"temporary failure": {file: "failed-temporary.json"},
		"complained":        {file: "complained.json", want: []Update{{ProviderMessageID: "20260212182531.0d5ed3254c319957@sample.mailgun.com", Recipient: "recipient@sample.mailgun.com", Status: Complained, Permanent: true}}},
		"accepted":          {file: "accepted.json"},
		"opened":            {file: "opened.json"},
		"our user variable": {file: "delivered.json", edits: []edit{{`"user-variables": []`, `"user-variables": {"message_ref": "ours-1"}`}},
			want: []Update{{MessageID: "ours-1", ProviderMessageID: "20260203192030.53383e583ab41f62@sample.mailgun.com", Recipient: "recipient@sample.mailgun.com", Status: Delivered}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"signature": signature, "event-data": json.RawMessage(edited(t, fixture(t, "mailgun/"+tc.file), tc.edits...))})
			if err != nil {
				t.Fatal(err)
			}
			result, err := Parse(cfg, nil, body, now, nil)
			updates(t, result, err, tc.want)
		})
	}
}

func TestSendGridDocumentedEvents(t *testing.T) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := mail.Config{Kind: mail.SendGrid, SendGrid: mail.SendGridConfig{WebhookPublicKey: base64.StdEncoding.EncodeToString(der)}}
	var events []json.RawMessage
	for _, file := range []string{"processed", "delivered", "deferred", "bounce", "blocked", "dropped", "spamreport", "open"} {
		var batch []json.RawMessage
		if err := json.Unmarshal(fixture(t, "sendgrid/"+file+".json"), &batch); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		events = append(events, batch...)
	}
	body, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	digest := sha256.Sum256(append([]byte(timestamp), body...))
	signature, err := ecdsa.SignASN1(rand.Reader, private, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	header.Set("X-Twilio-Email-Event-Webhook-Signature", base64.StdEncoding.EncodeToString(signature))
	header.Set("X-Twilio-Email-Event-Webhook-Timestamp", timestamp)
	result, err := Parse(cfg, header, body, now, nil)
	const id, to = "14c5d75ce93", "alex@example.com"
	updates(t, result, err, []Update{
		{ProviderMessageID: id, Recipient: to, Status: Delivered},
		{ProviderMessageID: id, Recipient: to, Status: Bounced, Permanent: true, Detail: "500 unknown recipient"},
		{ProviderMessageID: id, Recipient: to, Status: Bounced, Detail: "500 unknown recipient"},
		{ProviderMessageID: id, Recipient: to, Status: Bounced, Detail: "Bounced Address"},
		{ProviderMessageID: id, Recipient: to, Status: Complained, Permanent: true},
	})
}

func TestSendGridSignedVector(t *testing.T) {
	cfg := mail.Config{Kind: mail.SendGrid, SendGrid: mail.SendGridConfig{
		WebhookPublicKey: "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE83T4O/n84iotIvIW4mdBgQ/7dAfSmpqIM8kF9mN1flpVKS3GRqe62gw+2fNNRaINXvVpiglSI8eNEc6wEA3F+g==",
	}}
	body := fixture(t, "sendgrid/signed-vector.bin")
	header := http.Header{}
	header.Set("X-Twilio-Email-Event-Webhook-Signature", "MEUCIGHQVtGj+Y3LkG9fLcxf3qfI10QysgDWmMOVmxG0u6ZUAiEAyBiXDWzM+uOe5W0JuG+luQAbPIqHh89M15TluLtEZtM=")
	header.Set("X-Twilio-Email-Event-Webhook-Timestamp", "1600112502")
	tests := map[string]struct {
		body    []byte
		wantErr error
		want    []Update
	}{
		"published payload": {body: body, want: []Update{{ProviderMessageID: "LRzXl_NHStOGhQ4kofSm_A", Recipient: "hello@world.com", Status: Bounced, Detail: "Bounced Address"}}},
		"without its CRLF":  {body: bytes.TrimSuffix(body, []byte("\r\n")), wantErr: ErrUnauthenticated},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(cfg, header, tc.body, now, nil)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			updates(t, result, err, tc.want)
		})
	}
}

func TestSESDocumentedEvents(t *testing.T) {
	const eventID, eventTo = "EXAMPLE7c191be45-e9aedb9a-02f9-4d12-a87d-dd0099a07f8a-000000", "recipient@example.com"
	tests := map[string]struct {
		file  string
		edits []edit
		want  []Update
	}{
		"bounce": {file: "event-bounce-permanent.json", want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Bounced, Permanent: true, Detail: "smtp; 550 5.1.1 user unknown"}}},
		"bounce, transient": {file: "event-bounce-permanent.json", edits: []edit{{`"bounceType":"Permanent"`, `"bounceType":"Transient"`}},
			want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Bounced, Detail: "smtp; 550 5.1.1 user unknown"}}},
		"complaint": {file: "event-complaint.json", want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Complained, Permanent: true}}},
		"not spam":  {file: "event-complaint.json", edits: []edit{{`"complaintFeedbackType":"abuse"`, `"complaintFeedbackType":"not-spam"`}}},
		"delivery":  {file: "event-delivery.json", want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Delivered}}},
		"our tag": {file: "event-delivery.json", edits: []edit{{`"myCustomTag1"`, `"message_ref"`}},
			want: []Update{{MessageID: "myCustomTagValue1", ProviderMessageID: eventID, Recipient: eventTo, Status: Delivered}}},
		"delivery delay": {file: "event-delivery-delay.json"},
		"send":           {file: "event-send.json"},
		"reject":         {file: "event-reject.json"},
		"bounce notification": {file: "notification-bounce-permanent-with-dsn.json", want: []Update{{ProviderMessageID: "00000138111222aa-33322211-cccc-cccc-cccc-ddddaaaa0680-000000", Recipient: "jane@example.com",
			Status: Bounced, Permanent: true, Detail: "smtp; 550 5.1.1 <jane@example.com>... User"}}},
		"complaint notification": {file: "notification-complaint-with-feedback.json", want: []Update{{ProviderMessageID: "000001378603177f-7a5433e7-8edb-42ae-af10-f0181f34d6ee-000000", Recipient: "jane@example.com", Status: Complained, Permanent: true}}},
		"delivery notification":  {file: "notification-delivery.json", want: []Update{{ProviderMessageID: "0000014644fe5ef6-9a483358-9170-4cb4-a269-f5dcdf415321-000000", Recipient: "jane@example.com", Status: Delivered}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			envelope, err := json.Marshal(SNSEnvelope{Type: "Notification", MessageID: "sns-1", TopicArn: topic, Subject: "Amazon SES Email Event Notification", Message: string(edited(t, fixture(t, "ses/"+tc.file), tc.edits...))})
			if err != nil {
				t.Fatal(err)
			}
			result, err := Parse(sesConfig, nil, envelope, now, snsStub{})
			updates(t, result, err, tc.want)
		})
	}
}
