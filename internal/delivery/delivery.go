package delivery

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/mail"
)

const (
	Delivered  = "delivered"
	Bounced    = "bounced"
	Complained = "complained"

	tolerance = 5 * time.Minute
)

var (
	ErrUnauthenticated = errors.New("the delivery event is not authenticated")
	ErrUnsupported     = errors.New("this provider sends no delivery events")

	errNoSecret    = fmt.Errorf("%w: the provider has no webhook signing secret", ErrUnauthenticated)
	errSignature   = fmt.Errorf("%w: the signature is missing or wrong", ErrUnauthenticated)
	errNoTopic     = fmt.Errorf("%w: the provider has no SNS topic ARN", ErrUnauthenticated)
	errOtherTopic  = fmt.Errorf("%w: the SNS topic is not the provider's", ErrUnauthenticated)
	errNoBasicAuth = fmt.Errorf("%w: the provider has no webhook username and password", ErrUnauthenticated)
	errBasicAuth   = fmt.Errorf("%w: the HTTP Basic credentials are missing or wrong", ErrUnauthenticated)
)

type Update struct {
	MessageID         string
	ProviderMessageID string
	Recipient         string
	Status            string
	Permanent         bool
	Detail            string
}

type Result struct {
	Updates    []Update
	ConfirmURL string
}

type Verifier interface {
	VerifySNS(envelope SNSEnvelope) error
}

func Parse(cfg mail.Config, header http.Header, body []byte, now time.Time, sns Verifier) (Result, error) {
	switch cfg.Kind {
	case mail.Resend:
		return parseResend(cfg.Resend, header, body, now)
	case mail.SES:
		return parseSES(cfg.SES, body, sns)
	case mail.Mailgun:
		return parseMailgun(cfg.Mailgun, body, now)
	case mail.SendGrid:
		return parseSendGrid(cfg.SendGrid, header, body)
	case mail.Postmark:
		return parsePostmark(cfg.Postmark, header, body)
	default:
		return Result{}, ErrUnsupported
	}
}

func fresh(unix string, now time.Time) bool {
	seconds, err := strconv.ParseInt(unix, 10, 64)
	if err != nil {
		return false
	}
	sent := time.Unix(seconds, 0)
	return now.Sub(sent) <= tolerance && sent.Sub(now) <= tolerance
}

func parseResend(cfg mail.ResendConfig, header http.Header, body []byte, now time.Time) (Result, error) {
	if cfg.WebhookSecret == "" {
		return Result{}, errNoSecret
	}
	id, timestamp := header.Get("svix-id"), header.Get("svix-timestamp")
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cfg.WebhookSecret, "whsec_"))
	if err != nil || !fresh(timestamp, now) {
		return Result{}, errSignature
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	matched := false
	for candidate := range strings.FieldsSeq(header.Get("svix-signature")) {
		version, encoded, _ := strings.Cut(candidate, ",")
		got, err := base64.StdEncoding.DecodeString(encoded)
		if version == "v1" && err == nil && hmac.Equal(got, want) {
			matched = true
		}
	}
	if !matched {
		return Result{}, errSignature
	}
	var event struct {
		Type string `json:"type"`
		Data struct {
			EmailID string          `json:"email_id"`
			To      []string        `json:"to"`
			Tags    json.RawMessage `json:"tags"`
			Bounce  struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			} `json:"bounce"`
			Suppressed struct {
				Message string `json:"message"`
			} `json:"suppressed"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return Result{}, fmt.Errorf("decode Resend event: %w", err)
	}
	var tags map[string]string
	_ = json.Unmarshal(event.Data.Tags, &tags)
	update := Update{MessageID: tags[mail.RefKey], ProviderMessageID: event.Data.EmailID}
	if len(event.Data.To) > 0 {
		update.Recipient = event.Data.To[0]
	}
	switch event.Type {
	case "email.delivered":
		update.Status = Delivered
	case "email.bounced":
		update.Status, update.Detail = Bounced, event.Data.Bounce.Message
		update.Permanent = strings.EqualFold(event.Data.Bounce.Type, "Permanent")
	case "email.suppressed":
		update.Status, update.Permanent, update.Detail = Bounced, true, event.Data.Suppressed.Message
	case "email.complained":
		update.Status, update.Permanent = Complained, true
	default:
		return Result{}, nil
	}
	return Result{Updates: []Update{update}}, nil
}

type SNSEnvelope struct {
	Type             string `json:"Type"`
	MessageID        string `json:"MessageId"`
	Token            string `json:"Token"`
	TopicArn         string `json:"TopicArn"`
	Subject          string `json:"Subject"`
	Message          string `json:"Message"`
	Timestamp        string `json:"Timestamp"`
	SignatureVersion string `json:"SignatureVersion"`
	Signature        string `json:"Signature"`
	SigningCertURL   string `json:"SigningCertURL"`
	SubscribeURL     string `json:"SubscribeURL"`
}

func (e SNSEnvelope) Canonical() string {
	var b strings.Builder
	add := func(key, value string) {
		b.WriteString(key + "\n" + value + "\n")
	}
	add("Message", e.Message)
	add("MessageId", e.MessageID)
	if e.Type == "Notification" {
		if e.Subject != "" {
			add("Subject", e.Subject)
		}
	} else {
		add("SubscribeURL", e.SubscribeURL)
	}
	add("Timestamp", e.Timestamp)
	if e.Type != "Notification" {
		add("Token", e.Token)
	}
	add("TopicArn", e.TopicArn)
	add("Type", e.Type)
	return b.String()
}

func parseSES(cfg mail.SESConfig, body []byte, sns Verifier) (Result, error) {
	if cfg.SNSTopicARN == "" {
		return Result{}, errNoTopic
	}
	var envelope SNSEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return Result{}, fmt.Errorf("decode SNS envelope: %w", err)
	}
	if envelope.TopicArn != cfg.SNSTopicARN {
		return Result{}, errOtherTopic
	}
	if err := sns.VerifySNS(envelope); err != nil {
		return Result{}, fmt.Errorf("%w: %w", errSignature, err)
	}
	if envelope.Type == "SubscriptionConfirmation" {
		return Result{ConfirmURL: envelope.SubscribeURL}, nil
	}
	if envelope.Type != "Notification" {
		return Result{}, nil
	}
	var event struct {
		EventType        string `json:"eventType"`
		NotificationType string `json:"notificationType"`
		Mail             struct {
			MessageID   string              `json:"messageId"`
			Destination []string            `json:"destination"`
			Tags        map[string][]string `json:"tags"`
		} `json:"mail"`
		Bounce struct {
			BounceType        string `json:"bounceType"`
			BouncedRecipients []struct {
				EmailAddress   string `json:"emailAddress"`
				DiagnosticCode string `json:"diagnosticCode"`
			} `json:"bouncedRecipients"`
		} `json:"bounce"`
		Complaint struct {
			FeedbackType string `json:"complaintFeedbackType"`
		} `json:"complaint"`
	}
	if err := json.Unmarshal([]byte(envelope.Message), &event); err != nil {
		return Result{}, nil
	}
	update := Update{ProviderMessageID: event.Mail.MessageID}
	if ids := event.Mail.Tags[mail.RefKey]; len(ids) > 0 {
		update.MessageID = ids[0]
	}
	if len(event.Mail.Destination) > 0 {
		update.Recipient = event.Mail.Destination[0]
	}
	kind := event.EventType
	if kind == "" {
		kind = event.NotificationType
	}
	switch kind {
	case "Delivery":
		update.Status = Delivered
	case "Bounce":
		update.Status, update.Permanent = Bounced, event.Bounce.BounceType == "Permanent"
		if len(event.Bounce.BouncedRecipients) > 0 {
			update.Recipient = event.Bounce.BouncedRecipients[0].EmailAddress
			update.Detail = event.Bounce.BouncedRecipients[0].DiagnosticCode
		}
	case "Complaint":
		if event.Complaint.FeedbackType == "not-spam" {
			return Result{}, nil
		}
		update.Status, update.Permanent = Complained, true
	default:
		return Result{}, nil
	}
	return Result{Updates: []Update{update}}, nil
}

func parseMailgun(cfg mail.MailgunConfig, body []byte, now time.Time) (Result, error) {
	if cfg.WebhookSigningKey == "" {
		return Result{}, errNoSecret
	}
	var event struct {
		Signature struct {
			Timestamp string `json:"timestamp"`
			Token     string `json:"token"`
			Signature string `json:"signature"`
		} `json:"signature"`
		Data struct {
			Event     string `json:"event"`
			Severity  string `json:"severity"`
			Reason    string `json:"reason"`
			Recipient string `json:"recipient"`
			Message   struct {
				Headers struct {
					MessageID string `json:"message-id"`
				} `json:"headers"`
			} `json:"message"`
			UserVariables  json.RawMessage `json:"user-variables"`
			DeliveryStatus struct {
				Message     string `json:"message"`
				Description string `json:"description"`
				BounceType  string `json:"bounce-type"`
			} `json:"delivery-status"`
		} `json:"event-data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return Result{}, fmt.Errorf("decode Mailgun event: %w", err)
	}
	mac := hmac.New(sha256.New, []byte(cfg.WebhookSigningKey))
	mac.Write([]byte(event.Signature.Timestamp + event.Signature.Token))
	got, err := hex.DecodeString(event.Signature.Signature)
	if err != nil || !hmac.Equal(got, mac.Sum(nil)) || !fresh(event.Signature.Timestamp, now) {
		return Result{}, errSignature
	}
	var variables map[string]any
	_ = json.Unmarshal(event.Data.UserVariables, &variables)
	ours, _ := variables[mail.RefKey].(string)
	update := Update{
		MessageID:         ours,
		ProviderMessageID: strings.Trim(event.Data.Message.Headers.MessageID, "<>"),
		Recipient:         event.Data.Recipient,
		Detail:            event.Data.DeliveryStatus.Message,
	}
	if update.Detail == "" {
		update.Detail = event.Data.DeliveryStatus.Description
	}
	switch event.Data.Event {
	case "delivered":
		update.Status, update.Detail = Delivered, ""
	case "failed":
		if event.Data.Severity != "permanent" {
			return Result{}, nil
		}
		update.Status = Bounced
		update.Permanent = event.Data.Reason == "bounce" || strings.HasPrefix(event.Data.Reason, "suppress-") || event.Data.DeliveryStatus.BounceType == "hard"
	case "complained":
		update.Status, update.Permanent = Complained, true
	default:
		return Result{}, nil
	}
	return Result{Updates: []Update{update}}, nil
}

func parseSendGrid(cfg mail.SendGridConfig, header http.Header, body []byte) (Result, error) {
	if cfg.WebhookPublicKey == "" {
		return Result{}, errNoSecret
	}
	der, err := base64.StdEncoding.DecodeString(cfg.WebhookPublicKey)
	if err != nil {
		return Result{}, errSignature
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	public, ok := parsed.(*ecdsa.PublicKey)
	if err != nil || !ok {
		return Result{}, errSignature
	}
	signature, err := base64.StdEncoding.DecodeString(header.Get("X-Twilio-Email-Event-Webhook-Signature"))
	if err != nil {
		return Result{}, errSignature
	}
	digest := sha256.New()
	digest.Write([]byte(header.Get("X-Twilio-Email-Event-Webhook-Timestamp")))
	digest.Write(body)
	if !ecdsa.VerifyASN1(public, digest.Sum(nil), signature) {
		return Result{}, errSignature
	}
	var events []struct {
		Event       string `json:"event"`
		Email       string `json:"email"`
		MessageID   string `json:"sg_message_id"`
		Ref         string `json:"message_ref"`
		Reason      string `json:"reason"`
		Type        string `json:"type"`
		BounceClass string `json:"bounce_classification"`
	}
	if err := json.Unmarshal(body, &events); err != nil {
		return Result{}, fmt.Errorf("decode SendGrid events: %w", err)
	}
	var result Result
	for _, e := range events {
		providerID, _, _ := strings.Cut(strings.TrimSpace(e.MessageID), ".")
		update := Update{MessageID: e.Ref, ProviderMessageID: providerID, Recipient: e.Email, Detail: e.Reason}
		switch e.Event {
		case "delivered":
			update.Status, update.Detail = Delivered, ""
		case "bounce":
			update.Status, update.Permanent = Bounced, e.Type != "blocked"
		case "dropped":
			update.Status = Bounced
		case "spamreport":
			update.Status, update.Permanent = Complained, true
		default:
			continue
		}
		result.Updates = append(result.Updates, update)
	}
	return result, nil
}

var postmarkDelivered = map[string]bool{
	"AutoResponder":         true,
	"AddressChange":         true,
	"Subscribe":             true,
	"Unsubscribe":           true,
	"ChallengeVerification": true,
	"OpenRelayTest":         true,
	"SpamNotification":      true,
	"VirusNotification":     true,
}

func sameSecret(got, want string) int {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:])
}

func basicAuth(cfg mail.PostmarkConfig, header http.Header) error {
	if cfg.WebhookUsername == "" || cfg.WebhookPassword == "" {
		return errNoBasicAuth
	}
	username, password, ok := (&http.Request{Header: header}).BasicAuth()
	if !ok || sameSecret(username, cfg.WebhookUsername)&sameSecret(password, cfg.WebhookPassword) != 1 {
		return errBasicAuth
	}
	return nil
}

func parsePostmark(cfg mail.PostmarkConfig, header http.Header, body []byte) (Result, error) {
	if err := basicAuth(cfg, header); err != nil {
		return Result{}, err
	}
	var event struct {
		RecordType  string            `json:"RecordType"`
		MessageID   string            `json:"MessageID"`
		Recipient   string            `json:"Recipient"`
		Email       string            `json:"Email"`
		Type        string            `json:"Type"`
		Description string            `json:"Description"`
		Details     string            `json:"Details"`
		Inactive    bool              `json:"Inactive"`
		Metadata    map[string]string `json:"Metadata"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return Result{}, fmt.Errorf("decode Postmark event: %w", err)
	}
	update := Update{MessageID: event.Metadata[mail.RefKey], ProviderMessageID: event.MessageID, Recipient: event.Recipient}
	if update.Recipient == "" {
		update.Recipient = event.Email
	}
	switch event.RecordType {
	case "Delivery":
		update.Status = Delivered
	case "Bounce":
		if postmarkDelivered[event.Type] && !event.Inactive {
			return Result{}, nil
		}
		update.Status, update.Detail = Bounced, cmp.Or(event.Details, event.Description)
		update.Permanent = event.Inactive || event.Type == "HardBounce" || event.Type == "BadEmailAddress" || event.Type == "ManuallyDeactivated"
	case "SpamComplaint":
		update.Status, update.Permanent = Complained, true
	default:
		return Result{}, nil
	}
	return Result{Updates: []Update{update}}, nil
}
