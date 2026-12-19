package delivery

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/mail"
)

var now = time.Unix(1_800_000_000, 0)

const (
	topic            = "arn:aws:sns:us-east-1:123456789012:emailauthn"
	postmarkUsername = "emailauthn"
	postmarkPassword = "postmark-webhook-password"
)

var (
	resendKey    = []byte("resend-signing-key")
	resendConfig = mail.Config{Kind: mail.Resend, Resend: mail.ResendConfig{WebhookSecret: "whsec_" + base64.StdEncoding.EncodeToString(resendKey)}}
	sesConfig    = mail.Config{Kind: mail.SES, SES: mail.SESConfig{SNSTopicARN: topic}}
	postmark     = mail.Config{Kind: mail.Postmark, Postmark: mail.PostmarkConfig{WebhookUsername: postmarkUsername, WebhookPassword: postmarkPassword}}
)

func signResend(body []byte, at time.Time) http.Header {
	timestamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, resendKey)
	mac.Write([]byte("msg_1." + timestamp + "."))
	mac.Write(body)
	header := http.Header{}
	header.Set("svix-id", "msg_1")
	header.Set("svix-timestamp", timestamp)
	header.Set("svix-signature", "v1,bm90LWl0 v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return header
}

func basic(username, password string) http.Header {
	header := http.Header{}
	header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(username+":"+password)))
	return header
}

type snsStub struct {
	err error
}

func (s snsStub) VerifySNS(SNSEnvelope) error {
	return s.err
}

func one(t *testing.T, result Result, err error) Update {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Updates) != 1 {
		t.Fatalf("%d updates, want 1", len(result.Updates))
	}
	return result.Updates[0]
}

func TestResend(t *testing.T) {
	cfg := resendConfig
	body := []byte(`{"type":"email.bounced","data":{"email_id":"re-1","to":["a@example.com"],"bounce":{"message":"mailbox full","type":"Transient"}}}`)
	signed := signResend(body, now)

	result, err := Parse(cfg, signed, body, now, nil)
	update := one(t, result, err)
	if update.Status != Bounced || update.Permanent || update.ProviderMessageID != "re-1" || update.Recipient != "a@example.com" || update.Detail != "mailbox full" {
		t.Fatalf("unexpected update %+v", update)
	}

	tampered := append([]byte(nil), body...)
	tampered[len(tampered)-2] = ' '
	for name, tc := range map[string]struct {
		header http.Header
		body   []byte
		at     time.Time
	}{
		"edited body":  {header: signed, body: tampered, at: now},
		"no signature": {header: http.Header{}, body: body, at: now},
		"replayed":     {header: signed, body: body, at: now.Add(10 * time.Minute)},
	} {
		if _, err := Parse(cfg, tc.header, tc.body, tc.at, nil); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%s: error = %v, want ErrUnauthenticated", name, err)
		}
	}

	for payload, want := range map[string]string{
		`{"type":"email.delivered","data":{"email_id":"re-2","to":["b@example.com"]}}`:  Delivered,
		`{"type":"email.complained","data":{"email_id":"re-3","to":["c@example.com"]}}`: Complained,
	} {
		result, err := Parse(cfg, signResend([]byte(payload), now), []byte(payload), now, nil)
		if got := one(t, result, err); got.Status != want {
			t.Errorf("status = %s, want %s", got.Status, want)
		}
		if result, err := Parse(mail.Config{Kind: mail.Resend}, signResend([]byte(payload), now), []byte(payload), now, nil); !errors.Is(err, ErrUnauthenticated) || len(result.Updates) != 0 {
			t.Errorf("with no signing secret set: %d updates, error %v, want ErrUnauthenticated", len(result.Updates), err)
		}
	}
	opened := []byte(`{"type":"email.opened","data":{"email_id":"re-4"}}`)
	result, err = Parse(cfg, signResend(opened, now), opened, now, nil)
	if err != nil || len(result.Updates) != 0 {
		t.Fatalf("an ignored event type produced %d updates (%v)", len(result.Updates), err)
	}
}

func TestMailgun(t *testing.T) {
	cfg := mail.Config{Kind: mail.Mailgun, Mailgun: mail.MailgunConfig{WebhookSigningKey: "mg-key"}}
	payload := func(signature, event, severity, reason string) []byte {
		raw, _ := json.Marshal(map[string]any{
			"signature": map[string]string{"timestamp": strconv.FormatInt(now.Unix(), 10), "token": "tok", "signature": signature},
			"event-data": map[string]any{
				"event": event, "severity": severity, "reason": reason, "recipient": "a@example.com",
				"message":         map[string]any{"headers": map[string]string{"message-id": "mg-1@mg.example.com"}},
				"user-variables":  map[string]string{"message_ref": "ours-1"},
				"delivery-status": map[string]string{"message": "550 no such user"},
			},
		})
		return raw
	}
	mac := hmac.New(sha256.New, []byte("mg-key"))
	mac.Write([]byte(strconv.FormatInt(now.Unix(), 10) + "tok"))
	good := hex.EncodeToString(mac.Sum(nil))

	result, err := Parse(cfg, nil, payload(good, "failed", "permanent", "bounce"), now, nil)
	update := one(t, result, err)
	if update.Status != Bounced || !update.Permanent || update.MessageID != "ours-1" || update.ProviderMessageID != "mg-1@mg.example.com" || update.Detail != "550 no such user" {
		t.Fatalf("unexpected update %+v", update)
	}
	result, err = Parse(cfg, nil, payload(good, "failed", "temporary", "generic"), now, nil)
	if err != nil || len(result.Updates) != 0 {
		t.Fatalf("a temporary failure, which Mailgun retries, produced %d updates (%v)", len(result.Updates), err)
	}
	if _, err := Parse(cfg, nil, payload("00", "delivered", "", ""), now, nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("wrong signature: error = %v", err)
	}
	if _, err := Parse(cfg, nil, payload(good, "delivered", "", ""), now.Add(time.Hour), nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("replay: error = %v", err)
	}
	if result, err := Parse(mail.Config{Kind: mail.Mailgun}, nil, payload(good, "complained", "", ""), now, nil); !errors.Is(err, ErrUnauthenticated) || len(result.Updates) != 0 {
		t.Fatalf("with no signing key set: %d updates, error %v, want ErrUnauthenticated", len(result.Updates), err)
	}
}

func TestSendGrid(t *testing.T) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := mail.Config{Kind: mail.SendGrid, SendGrid: mail.SendGridConfig{WebhookPublicKey: base64.StdEncoding.EncodeToString(der)}}
	body := []byte(`[
		{"event":"delivered","email":"a@example.com","sg_message_id":"sg-1.recvd-abc","message_ref":"ours-1"},
		{"event":"open","email":"a@example.com","sg_message_id":"sg-1.recvd-abc"},
		{"event":"bounce","type":"bounce","email":"b@example.com","sg_message_id":"sg-2.recvd-abc","reason":"550 unknown"},
		{"event":"bounce","type":"blocked","email":"c@example.com","sg_message_id":"sg-3.recvd-abc"},
		{"event":"spamreport","email":"d@example.com","sg_message_id":"sg-4.recvd-abc"}
	]`)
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
	if err != nil {
		t.Fatal(err)
	}
	want := []Update{
		{MessageID: "ours-1", ProviderMessageID: "sg-1", Recipient: "a@example.com", Status: Delivered},
		{ProviderMessageID: "sg-2", Recipient: "b@example.com", Status: Bounced, Permanent: true, Detail: "550 unknown"},
		{ProviderMessageID: "sg-3", Recipient: "c@example.com", Status: Bounced},
		{ProviderMessageID: "sg-4", Recipient: "d@example.com", Status: Complained, Permanent: true},
	}
	if len(result.Updates) != len(want) {
		t.Fatalf("%d updates, want %d", len(result.Updates), len(want))
	}
	for i, update := range result.Updates {
		if update != want[i] {
			t.Errorf("update %d = %+v, want %+v", i, update, want[i])
		}
	}
	if result, err := Parse(mail.Config{Kind: mail.SendGrid}, header, body, now, nil); !errors.Is(err, ErrUnauthenticated) || len(result.Updates) != 0 {
		t.Fatalf("with no verification key set: %d updates, error %v, want ErrUnauthenticated", len(result.Updates), err)
	}
	header.Set("X-Twilio-Email-Event-Webhook-Timestamp", "1")
	if _, err := Parse(cfg, header, body, now, nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("edited timestamp: error = %v", err)
	}
}

func TestPostmark(t *testing.T) {
	cfg := postmark
	tests := map[string]struct {
		payload string
		want    Update
	}{
		"delivery":    {payload: `{"RecordType":"Delivery","MessageID":"pm-1","Recipient":"a@example.com","Metadata":{"message_ref":"ours-1"}}`, want: Update{MessageID: "ours-1", ProviderMessageID: "pm-1", Recipient: "a@example.com", Status: Delivered}},
		"hard bounce": {payload: `{"RecordType":"Bounce","MessageID":"pm-2","Email":"b@example.com","Type":"HardBounce","Description":"no mailbox"}`, want: Update{ProviderMessageID: "pm-2", Recipient: "b@example.com", Status: Bounced, Permanent: true, Detail: "no mailbox"}},
		"soft bounce": {payload: `{"RecordType":"Bounce","MessageID":"pm-3","Email":"c@example.com","Type":"SoftBounce","Description":"full"}`, want: Update{ProviderMessageID: "pm-3", Recipient: "c@example.com", Status: Bounced, Detail: "full"}},
		"complaint":   {payload: `{"RecordType":"SpamComplaint","MessageID":"pm-4","Email":"d@example.com"}`, want: Update{ProviderMessageID: "pm-4", Recipient: "d@example.com", Status: Complained, Permanent: true}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(cfg, basic(postmarkUsername, postmarkPassword), []byte(tc.payload), now, nil)
			if got := one(t, result, err); got != tc.want {
				t.Fatalf("update = %+v, want %+v", got, tc.want)
			}
		})
	}
	result, err := Parse(cfg, basic(postmarkUsername, postmarkPassword), []byte(`{"RecordType":"Open","MessageID":"pm-5"}`), now, nil)
	if err != nil || len(result.Updates) != 0 {
		t.Fatalf("an open event produced %d updates (%v)", len(result.Updates), err)
	}
}

func TestPostmarkBasicAuth(t *testing.T) {
	complaint := []byte(`{"RecordType":"SpamComplaint","MessageID":"pm-4","Email":"d@example.com"}`)
	bearer := http.Header{}
	bearer.Set("Authorization", "Bearer "+postmarkPassword)
	tests := map[string]struct {
		cfg    mail.Config
		header http.Header
	}{
		"no credentials stored":   {cfg: mail.Config{Kind: mail.Postmark}, header: basic("", "")},
		"only a username stored":  {cfg: mail.Config{Kind: mail.Postmark, Postmark: mail.PostmarkConfig{WebhookUsername: postmarkUsername}}, header: basic(postmarkUsername, "")},
		"no Authorization header": {cfg: postmark, header: http.Header{}},
		"no header at all":        {cfg: postmark},
		"wrong password":          {cfg: postmark, header: basic(postmarkUsername, postmarkPassword+"x")},
		"wrong username":          {cfg: postmark, header: basic("someone", postmarkPassword)},
		"password as username":    {cfg: postmark, header: basic(postmarkPassword, postmarkUsername)},
		"a bearer token":          {cfg: postmark, header: bearer},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(tc.cfg, tc.header, complaint, now, nil)
			if !errors.Is(err, ErrUnauthenticated) || len(result.Updates) != 0 {
				t.Fatalf("%d updates, error %v, want ErrUnauthenticated", len(result.Updates), err)
			}
		})
	}
}

func TestSES(t *testing.T) {
	cfg := sesConfig
	message := `{"eventType":"Bounce","mail":{"messageId":"ses-1","destination":["a@example.com"],"tags":{"message_ref":["ours-1"]}},"bounce":{"bounceType":"Permanent","bouncedRecipients":[{"emailAddress":"a@example.com","diagnosticCode":"smtp; 550 5.1.1"}]}}`
	notification, _ := json.Marshal(SNSEnvelope{Type: "Notification", TopicArn: topic, Message: message})
	result, err := Parse(cfg, nil, notification, now, snsStub{})
	update := one(t, result, err)
	if update.Status != Bounced || !update.Permanent || update.MessageID != "ours-1" || update.ProviderMessageID != "ses-1" || update.Detail != "smtp; 550 5.1.1" {
		t.Fatalf("unexpected update %+v", update)
	}

	legacy, _ := json.Marshal(SNSEnvelope{Type: "Notification", TopicArn: topic, Message: `{"notificationType":"Delivery","mail":{"messageId":"ses-2","destination":["b@example.com"]}}`})
	result, err = Parse(cfg, nil, legacy, now, snsStub{})
	if got := one(t, result, err); got.Status != Delivered || got.Recipient != "b@example.com" {
		t.Fatalf("unexpected update %+v", got)
	}

	confirmation, _ := json.Marshal(SNSEnvelope{Type: "SubscriptionConfirmation", TopicArn: topic, SubscribeURL: "https://sns.us-east-1.amazonaws.com/?Action=ConfirmSubscription"})
	result, err = Parse(cfg, nil, confirmation, now, snsStub{})
	if err != nil || result.ConfirmURL == "" || len(result.Updates) != 0 {
		t.Fatalf("subscription confirmation: %+v %v", result, err)
	}
	if _, err := Parse(cfg, nil, notification, now, snsStub{err: errors.New("bad signature")}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("unverified SNS message: error = %v", err)
	}
	if _, err := Parse(mail.Config{Kind: mail.SMTP}, nil, notification, now, snsStub{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("SMTP: error = %v", err)
	}
}

func TestSESTopic(t *testing.T) {
	const other = "arn:aws:sns:us-east-1:210987654321:emailauthn"
	complaint := `{"eventType":"Complaint","mail":{"messageId":"ses-1","destination":["a@example.com"]},"complaint":{"complaintFeedbackType":"abuse"}}`
	envelope := func(kind, topicARN string) []byte {
		raw, _ := json.Marshal(SNSEnvelope{Type: kind, TopicArn: topicARN, Message: complaint, SubscribeURL: "https://sns.us-east-1.amazonaws.com/?Action=ConfirmSubscription"})
		return raw
	}
	tests := map[string]struct {
		cfg  mail.Config
		body []byte
	}{
		"no topic stored":                         {cfg: mail.Config{Kind: mail.SES}, body: envelope("Notification", topic)},
		"no topic stored, a confirmation":         {cfg: mail.Config{Kind: mail.SES}, body: envelope("SubscriptionConfirmation", topic)},
		"another account's topic":                 {cfg: sesConfig, body: envelope("Notification", other)},
		"another account's topic, a confirmation": {cfg: sesConfig, body: envelope("SubscriptionConfirmation", other)},
		"no topic in the envelope":                {cfg: sesConfig, body: envelope("Notification", "")},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := Parse(tc.cfg, nil, tc.body, now, snsStub{})
			if !errors.Is(err, ErrUnauthenticated) || len(result.Updates) != 0 || result.ConfirmURL != "" {
				t.Fatalf("got %+v (%v), want ErrUnauthenticated with nothing to apply or confirm", result, err)
			}
		})
	}
}

func TestVerifySNS(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(e SNSEnvelope) SNSEnvelope {
		digest := sha256.Sum256([]byte(e.Canonical()))
		signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		e.SignatureVersion, e.Signature = "2", base64.StdEncoding.EncodeToString(signature)
		return e
	}
	notification := sign(SNSEnvelope{Type: "Notification", MessageID: "m-1", TopicArn: "arn:aws:sns:us-east-1:1:t", Message: "{}", Timestamp: "2026-11-08T00:00:00Z"})
	if err := verifySNS(cert, notification); err != nil {
		t.Fatalf("a correctly signed notification failed: %v", err)
	}
	subscription := sign(SNSEnvelope{Type: "SubscriptionConfirmation", MessageID: "m-2", Token: "tok", TopicArn: "arn", Message: "confirm", Timestamp: "t", SubscribeURL: "https://sns.us-east-1.amazonaws.com/?x"})
	if err := verifySNS(cert, subscription); err != nil {
		t.Fatalf("a correctly signed subscription confirmation failed: %v", err)
	}
	edited := notification
	edited.Message = `{"eventType":"Delivery"}`
	if err := verifySNS(cert, edited); err == nil {
		t.Fatal("an edited message verified")
	}
	redirected := subscription
	redirected.SubscribeURL = "https://evil.example/confirm"
	if err := verifySNS(cert, redirected); err == nil {
		t.Fatal("an edited SubscribeURL verified")
	}

	for raw, want := range map[string]bool{
		"https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem": true,
		"https://sns.cn-north-1.amazonaws.com.cn/cert.pem":                      true,
		"http://sns.us-east-1.amazonaws.com/cert.pem":                           false,
		"https://sns.us-east-1.amazonaws.com.evil.example/cert.pem":             false,
		"https://evil.example/sns.us-east-1.amazonaws.com/cert.pem":             false,
		"https://s3.amazonaws.com/bucket/cert.pem":                              false,
	} {
		if got := SNSURL(raw); got != want {
			t.Errorf("SNSURL(%s) = %v, want %v", raw, got, want)
		}
	}
}
