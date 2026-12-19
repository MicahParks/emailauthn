//go:build containers

package delivery

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/mail"
)

const (
	localstack  = "http://127.0.0.1:3566"
	snsEndpoint = "sns.us-east-1.amazonaws.com"
)

const localstackCertDir = "/_aws/sns"

type reroute map[string]string

func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	if target, ok := r[req.URL.Host]; ok {
		req = req.Clone(req.Context())
		parsed, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		req.URL.Scheme, req.URL.Host = parsed.Scheme, parsed.Host
		if strings.HasPrefix(req.URL.Path, "/SimpleNotificationService-") {
			req.URL.Path = localstackCertDir + req.URL.Path
		}
	}
	return http.DefaultTransport.RoundTrip(req)
}

// LocalStack serves its certificate under /_aws/sns/, AWS at the root, the only path snsCertURL accepts; SigningCertURL is unsigned, so moving it keeps the signature.
func atAWSPath(body []byte) []byte {
	return bytes.ReplaceAll(body, []byte(snsEndpoint+localstackCertDir+"/"), []byte(snsEndpoint+"/"))
}

var toLocalStack = &http.Client{Transport: reroute{snsEndpoint: localstack}}

type delivered struct {
	header http.Header
	body   []byte
}

type endpoint struct {
	url      string
	received chan delivered
}

func newEndpoint(t *testing.T) endpoint {
	e := endpoint{received: make(chan delivered, 16)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.received <- delivered{header: r.Header.Clone(), body: atAWSPath(body)}
	}))
	t.Cleanup(server.Close)
	e.url = server.URL + "/api/webhooks/email/token"
	return e
}

func (e endpoint) next(t *testing.T, messageType string) delivered {
	t.Helper()
	select {
	case d := <-e.received:
		if got := d.header.Get("X-Amz-Sns-Message-Type"); got != messageType {
			t.Fatalf("SNS sent a %s, want %s:\n%s", got, messageType, d.body)
		}
		return d
	case <-time.After(15 * time.Second):
		t.Fatalf("no %s arrived", messageType)
	}
	return delivered{}
}

func awsQuery(t *testing.T, service string, params url.Values) string {
	t.Helper()
	params.Set("Version", map[string]string{"sns": "2010-03-31", "ses": "2010-12-01"}[service])
	req, err := http.NewRequest(http.MethodPost, localstack+"/", strings.NewReader(params.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=000000000000/20261212/us-east-1/"+service+"/aws4_request, SignedHeaders=host, Signature=0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: %d %s", service, params.Get("Action"), resp.StatusCode, body)
	}
	return string(body)
}

func xmlValue(t *testing.T, body, element string) string {
	t.Helper()
	match := regexp.MustCompile("<" + element + ">([^<]*)</" + element + ">").FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no <%s> in %s", element, body)
	}
	return match[1]
}

func unique(prefix string) string {
	return prefix + "-" + strings.ToLower(rand.Text()[:10])
}

type subscription struct {
	topic    string
	arn      string
	endpoint endpoint
	version  string
}

func (s subscription) config() mail.Config {
	return mail.Config{Kind: mail.SES, SES: mail.SESConfig{SNSTopicARN: s.topic}}
}

func pendingSubscription(t *testing.T, version string) (subscription, delivered) {
	t.Helper()
	s := subscription{endpoint: newEndpoint(t), version: version}
	s.topic = xmlValue(t, awsQuery(t, "sns", url.Values{
		"Action":                   {"CreateTopic"},
		"Name":                     {unique("emailauthn")},
		"Attributes.entry.1.key":   {"SignatureVersion"},
		"Attributes.entry.1.value": {version},
	}), "TopicArn")
	t.Cleanup(func() { awsQuery(t, "sns", url.Values{"Action": {"DeleteTopic"}, "TopicArn": {s.topic}}) })
	s.arn = xmlValue(t, awsQuery(t, "sns", url.Values{"Action": {"Subscribe"}, "TopicArn": {s.topic}, "Protocol": {"http"}, "Endpoint": {s.endpoint.url}, "ReturnSubscriptionArn": {"true"}}), "SubscriptionArn")
	return s, s.endpoint.next(t, "SubscriptionConfirmation")
}

func subscribe(t *testing.T, version string) subscription {
	t.Helper()
	s, confirmation := pendingSubscription(t, version)
	var envelope SNSEnvelope
	if err := json.Unmarshal(confirmation.body, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.SignatureVersion != version || !SNSURL(envelope.SigningCertURL) {
		t.Fatalf("SNS signed with version %s and certificate %s", envelope.SignatureVersion, envelope.SigningCertURL)
	}
	result, err := Parse(s.config(), confirmation.header, confirmation.body, time.Now(), &SNSVerifier{Client: toLocalStack})
	if err != nil || len(result.Updates) != 0 || !SNSURL(result.ConfirmURL) {
		t.Fatalf("subscription confirmation: %+v %v", result, err)
	}
	if s.pending(t) != "true" {
		t.Fatal("the subscription was confirmed before anyone visited its SubscribeURL")
	}
	if err := ConfirmSNS(context.Background(), toLocalStack, result.ConfirmURL); err != nil {
		t.Fatal(err)
	}
	if s.pending(t) != "false" {
		t.Fatal("visiting the SubscribeURL left the subscription pending")
	}
	return s
}

func (s subscription) pending(t *testing.T) string {
	t.Helper()
	body := awsQuery(t, "sns", url.Values{"Action": {"GetSubscriptionAttributes"}, "SubscriptionArn": {s.arn}})
	match := regexp.MustCompile(`<key>PendingConfirmation</key>\s*<value>([^<]*)</value>`).FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no PendingConfirmation in %s", body)
	}
	return match[1]
}

func (s subscription) publish(t *testing.T, message, subject string) delivered {
	t.Helper()
	params := url.Values{"Action": {"Publish"}, "TopicArn": {s.topic}, "Message": {message}}
	if subject != "" {
		params.Set("Subject", subject)
	}
	awsQuery(t, "sns", params)
	return s.endpoint.next(t, "Notification")
}

func TestSNSSignedDelivery(t *testing.T) {
	const sesSubject = "Amazon SES Email Event Notification"
	const eventID, eventTo = "EXAMPLE7c191be45-e9aedb9a-02f9-4d12-a87d-dd0099a07f8a-000000", "recipient@example.com"
	events := map[string]struct {
		file    string
		subject string
		want    []Update
	}{
		"bounce":                {file: "event-bounce-permanent.json", subject: sesSubject, want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Bounced, Permanent: true, Detail: "smtp; 550 5.1.1 user unknown"}}},
		"complaint":             {file: "event-complaint.json", subject: sesSubject, want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Complained, Permanent: true}}},
		"delivery":              {file: "event-delivery.json", subject: sesSubject, want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Delivered}}},
		"delivery, no subject":  {file: "event-delivery.json", want: []Update{{ProviderMessageID: eventID, Recipient: eventTo, Status: Delivered}}},
		"send":                  {file: "event-send.json", subject: sesSubject},
		"delivery notification": {file: "notification-delivery.json", want: []Update{{ProviderMessageID: "0000014644fe5ef6-9a483358-9170-4cb4-a269-f5dcdf415321-000000", Recipient: "jane@example.com", Status: Delivered}}},
	}
	for _, version := range []string{"1", "2"} {
		t.Run("signature version "+version, func(t *testing.T) {
			s := subscribe(t, version)
			verifier := &SNSVerifier{Client: toLocalStack}
			var last delivered
			for name, tc := range events {
				t.Run(name, func(t *testing.T) {
					last = s.publish(t, string(fixture(t, "ses/"+tc.file)), tc.subject)
					result, err := Parse(s.config(), last.header, last.body, time.Now(), verifier)
					updates(t, result, err, tc.want)
				})
			}

			var envelope SNSEnvelope
			if err := json.Unmarshal(last.body, &envelope); err != nil {
				t.Fatal(err)
			}
			forged := map[string]func(e *SNSEnvelope){
				"edited message": func(e *SNSEnvelope) {
					e.Message = strings.Replace(e.Message, "@example.com", "@attacker.example", 1)
				},
				"edited topic":  func(e *SNSEnvelope) { e.TopicArn += "-other" },
				"subject added": func(e *SNSEnvelope) { e.Subject = "Injected" },
				"certificate moved": func(e *SNSEnvelope) {
					e.SigningCertURL = localstack + localstackCertDir + "/SimpleNotificationService-6c6f63616c737461636b69736e696365.pem"
				},
				"signature truncated": func(e *SNSEnvelope) { e.Signature = e.Signature[:len(e.Signature)/2] },
			}
			for name, forge := range forged {
				t.Run(name, func(t *testing.T) {
					e := envelope
					forge(&e)
					body, err := json.Marshal(e)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := Parse(s.config(), last.header, body, time.Now(), verifier); !errors.Is(err, ErrUnauthenticated) {
						t.Fatalf("error = %v, want ErrUnauthenticated", err)
					}
				})
			}

			awsQuery(t, "sns", url.Values{"Action": {"Unsubscribe"}, "SubscriptionArn": {s.arn}})
			goodbye := s.endpoint.next(t, "UnsubscribeConfirmation")
			result, err := Parse(s.config(), goodbye.header, goodbye.body, time.Now(), verifier)
			if err != nil || result.ConfirmURL != "" || len(result.Updates) != 0 {
				t.Fatalf("an unsubscribe confirmation gave %+v (%v); it must not resubscribe", result, err)
			}
		})
	}
}

func TestSNSOtherTopic(t *testing.T) {
	ours, _ := pendingSubscription(t, "2")
	theirs, confirmation := pendingSubscription(t, "2")
	verifier := &SNSVerifier{Client: toLocalStack}
	result, err := Parse(ours.config(), confirmation.header, confirmation.body, time.Now(), verifier)
	if !errors.Is(err, ErrUnauthenticated) || result.ConfirmURL != "" {
		t.Fatalf("another topic's subscription confirmation gave %+v (%v), want ErrUnauthenticated and nothing to confirm", result, err)
	}
	if theirs.pending(t) != "true" {
		t.Fatal("another topic's subscription was confirmed")
	}
	if _, err := Parse(theirs.config(), confirmation.header, confirmation.body, time.Now(), verifier); err != nil {
		t.Fatalf("the same confirmation for its own topic: %v", err)
	}
}

func TestSESEventPublishing(t *testing.T) {
	s := subscribe(t, "2")
	verifier := &SNSVerifier{Client: toLocalStack}
	awsQuery(t, "ses", url.Values{"Action": {"VerifyEmailIdentity"}, "EmailAddress": {"auth@example.com"}})
	configurationSet := unique("emailauthn")
	awsQuery(t, "ses", url.Values{"Action": {"CreateConfigurationSet"}, "ConfigurationSet.Name": {configurationSet}})
	t.Cleanup(func() {
		awsQuery(t, "ses", url.Values{"Action": {"DeleteConfigurationSet"}, "ConfigurationSetName": {configurationSet}})
	})
	awsQuery(t, "ses", url.Values{
		"Action":                   {"CreateConfigurationSetEventDestination"},
		"ConfigurationSetName":     {configurationSet},
		"EventDestination.Name":    {unique("emailauthn")},
		"EventDestination.Enabled": {"true"},
		"EventDestination.MatchingEventTypes.member.1": {"send"},
		"EventDestination.MatchingEventTypes.member.2": {"delivery"},
		"EventDestination.SNSDestination.TopicARN":     {s.topic},
	})
	validation := s.endpoint.next(t, "Notification")
	result, err := Parse(s.config(), validation.header, validation.body, time.Now(), verifier)
	if err != nil || len(result.Updates) != 0 {
		t.Fatalf("SES's topic validation message gave %+v (%v)", result, err)
	}

	const ours = "0193f1c2-7a4e-7cbb-9d2a-5f0e6c1b2a3d"
	sent := awsQuery(t, "ses", url.Values{
		"Action":                           {"SendEmail"},
		"Source":                           {"auth@example.com"},
		"Destination.ToAddresses.member.1": {"user@example.com"},
		"Message.Subject.Data":             {"Sign in to Acme"},
		"Message.Body.Text.Data":           {"Your code is 493817"},
		"Tags.member.1.Name":               {mail.RefKey},
		"Tags.member.1.Value":              {ours},
		"ConfigurationSetName":             {configurationSet},
	})
	providerID := xmlValue(t, sent, "MessageId")
	var got []Update
	for range 2 {
		event := s.endpoint.next(t, "Notification")
		result, err := Parse(s.config(), event.header, event.body, time.Now(), verifier)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, result.Updates...)
	}
	updates(t, Result{Updates: got}, nil, []Update{{MessageID: ours, ProviderMessageID: providerID, Recipient: "user@example.com", Status: Delivered}})
}
