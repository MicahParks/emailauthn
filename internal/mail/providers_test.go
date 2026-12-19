package mail

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type reroute map[string]string

func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	if target, ok := r[req.URL.Host]; ok {
		req = req.Clone(req.Context())
		parsed, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		req.URL.Scheme, req.URL.Host = parsed.Scheme, parsed.Host
	}
	return http.DefaultTransport.RoundTrip(req)
}

type captured struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type fakeProvider struct {
	server  *httptest.Server
	request captured
	respond func(w http.ResponseWriter)
}

func newFakeProvider(t *testing.T) *fakeProvider {
	f := &fakeProvider{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.request = captured{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), body: body}
		f.respond(w)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeProvider) client(host string) *http.Client {
	return &http.Client{Transport: reroute{host: f.server.URL}}
}

const testMessageID = "0193f1c2-7a4e-7cbb-9d2a-5f0e6c1b2a3d"

var testMessage = Message{ID: testMessageID, To: "user@example.com", Subject: "Sign in to Acme", HTML: "<p>Your code is <b>493817</b></p>", Text: "Your code is 493817"}

func providerConfig(kind Kind) Config {
	cfg := Config{Kind: kind, FromAddress: "auth@example.com", FromName: "Acme, Inc.", ReplyTo: "help@example.com"}
	cfg.Resend.APIKey = "re_test_key"
	cfg.SES = SESConfig{Region: "us-east-1", AccessKeyID: "AKIATESTKEY", SecretAccessKey: "secret", ConfigurationSet: "emailauthn-events"}
	cfg.Mailgun = MailgunConfig{APIKey: "mg-test-key", Domain: "mg.example.com"}
	cfg.SendGrid.APIKey = "SG.test-key"
	cfg.Postmark.ServerToken = "pm-server-token"
	return cfg
}

func jsonEqual(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("the request body is not JSON: %v\n%s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("the expected body is not JSON: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("request body\n got %s\nwant %s", got, want)
	}
}

func wantHeader(t *testing.T, header http.Header, name, want string) {
	t.Helper()
	if got := header.Get(name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func TestProviderRequests(t *testing.T) {
	tests := map[string]struct {
		kind    Kind
		region  string
		host    string
		respond func(w http.ResponseWriter)
		check   func(t *testing.T, r captured)
		wantID  string
	}{
		"resend": {
			kind: Resend,
			host: "api.resend.com",
			respond: func(w http.ResponseWriter) {
				io.WriteString(w, `{"id":"49a3999c-0ce1-4ea6-ab68-afcd6dc2e794"}`)
			},
			check: func(t *testing.T, r captured) {
				if r.method != http.MethodPost || r.path != "/emails" {
					t.Errorf("%s %s, want POST /emails", r.method, r.path)
				}
				wantHeader(t, r.header, "Authorization", "Bearer re_test_key")
				wantHeader(t, r.header, "Content-Type", "application/json")
				if r.header.Get("User-Agent") == "" {
					t.Error("Resend refuses a request without a User-Agent")
				}
				jsonEqual(t, r.body, `{
					"from": "\"Acme, Inc.\" <auth@example.com>",
					"to": ["user@example.com"],
					"subject": "Sign in to Acme",
					"html": "<p>Your code is <b>493817</b></p>",
					"text": "Your code is 493817",
					"reply_to": "help@example.com",
					"headers": {"X-Message-Ref": "`+testMessageID+`"},
					"tags": [{"name": "message_ref", "value": "`+testMessageID+`"}]
				}`)
			},
			wantID: "49a3999c-0ce1-4ea6-ab68-afcd6dc2e794",
		},
		"postmark": {
			kind: Postmark,
			host: "api.postmarkapp.com",
			respond: func(w http.ResponseWriter) {
				io.WriteString(w, `{"To":"user@example.com","SubmittedAt":"2014-02-17T07:25:01.4178645-05:00","MessageID":"0a129aee-e1cd-480d-b08d-4f48548ff48d","ErrorCode":0,"Message":"OK"}`)
			},
			check: func(t *testing.T, r captured) {
				if r.method != http.MethodPost || r.path != "/email" {
					t.Errorf("%s %s, want POST /email", r.method, r.path)
				}
				wantHeader(t, r.header, "X-Postmark-Server-Token", "pm-server-token")
				wantHeader(t, r.header, "Accept", "application/json")
				wantHeader(t, r.header, "Content-Type", "application/json")
				jsonEqual(t, r.body, `{
					"From": "\"Acme, Inc.\" <auth@example.com>",
					"To": "user@example.com",
					"Subject": "Sign in to Acme",
					"HtmlBody": "<p>Your code is <b>493817</b></p>",
					"TextBody": "Your code is 493817",
					"ReplyTo": "help@example.com",
					"MessageStream": "outbound",
					"TrackOpens": false,
					"TrackLinks": "None",
					"Metadata": {"message_ref": "`+testMessageID+`"},
					"Headers": [{"Name": "X-Message-Ref", "Value": "`+testMessageID+`"}]
				}`)
			},
			wantID: "0a129aee-e1cd-480d-b08d-4f48548ff48d",
		},
		"sendgrid": {
			kind: SendGrid,
			host: "api.sendgrid.com",
			respond: func(w http.ResponseWriter) {
				w.Header().Set("X-Message-Id", "14c5d75ce93")
				w.WriteHeader(http.StatusAccepted)
			},
			check: func(t *testing.T, r captured) {
				if r.method != http.MethodPost || r.path != "/v3/mail/send" {
					t.Errorf("%s %s, want POST /v3/mail/send", r.method, r.path)
				}
				wantHeader(t, r.header, "Authorization", "Bearer SG.test-key")
				wantHeader(t, r.header, "Content-Type", "application/json")
				jsonEqual(t, r.body, `{
					"personalizations": [{"to": [{"email": "user@example.com"}], "custom_args": {"message_ref": "`+testMessageID+`"}}],
					"from": {"email": "auth@example.com", "name": "Acme, Inc."},
					"reply_to": {"email": "help@example.com"},
					"subject": "Sign in to Acme",
					"content": [{"type": "text/plain", "value": "Your code is 493817"}, {"type": "text/html", "value": "<p>Your code is <b>493817</b></p>"}],
					"headers": {"X-Message-Ref": "`+testMessageID+`"},
					"tracking_settings": {
						"click_tracking": {"enable": false},
						"open_tracking": {"enable": false},
						"subscription_tracking": {"enable": false},
						"ganalytics": {"enable": false}
					}
				}`)
			},
			wantID: "14c5d75ce93",
		},
		"mailgun": {
			kind: Mailgun,
			host: "api.mailgun.net",
			respond: func(w http.ResponseWriter) {
				io.WriteString(w, `{"id":"<20260212174255.58bbb7ce85a423e5@mg.example.com>","message":"Queued. Thank you."}`)
			},
			check:  checkMailgun,
			wantID: "20260212174255.58bbb7ce85a423e5@mg.example.com",
		},
		"mailgun eu": {
			kind:   Mailgun,
			region: "eu",
			host:   "api.eu.mailgun.net",
			respond: func(w http.ResponseWriter) {
				io.WriteString(w, `{"id":"<eu-1@mg.example.com>","message":"Queued. Thank you."}`)
			},
			check:  checkMailgun,
			wantID: "eu-1@mg.example.com",
		},
		"ses": {
			kind: SES,
			host: "email.us-east-1.amazonaws.com",
			respond: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"MessageId":"010001934f6a7b2c-5d9e8f1a-2b3c-4d5e-8f90-1a2b3c4d5e6f-000000"}`)
			},
			check: func(t *testing.T, r captured) {
				if r.method != http.MethodPost || r.path != "/v2/email/outbound-emails" {
					t.Errorf("%s %s, want POST /v2/email/outbound-emails", r.method, r.path)
				}
				if auth := r.header.Get("Authorization"); !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIATESTKEY/") || !strings.Contains(auth, "/us-east-1/ses/aws4_request") {
					t.Errorf("Authorization = %q, want SigV4 for ses in us-east-1", auth)
				}
				jsonEqual(t, r.body, `{
					"FromEmailAddress": "\"Acme, Inc.\" <auth@example.com>",
					"Destination": {"ToAddresses": ["user@example.com"]},
					"ReplyToAddresses": ["help@example.com"],
					"ConfigurationSetName": "emailauthn-events",
					"Content": {"Simple": {
						"Subject": {"Data": "Sign in to Acme", "Charset": "UTF-8"},
						"Body": {
							"Html": {"Data": "<p>Your code is <b>493817</b></p>", "Charset": "UTF-8"},
							"Text": {"Data": "Your code is 493817", "Charset": "UTF-8"}
						},
						"Headers": [{"Name": "X-Message-Ref", "Value": "`+testMessageID+`"}]
					}},
					"EmailTags": [{"Name": "message_ref", "Value": "`+testMessageID+`"}]
				}`)
			},
			wantID: "010001934f6a7b2c-5d9e8f1a-2b3c-4d5e-8f90-1a2b3c4d5e6f-000000",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fake := newFakeProvider(t)
			fake.respond = tc.respond
			cfg := providerConfig(tc.kind)
			cfg.Mailgun.Region = tc.region
			sender, err := New(context.Background(), cfg, fake.client(tc.host))
			if err != nil {
				t.Fatal(err)
			}
			id, err := sender.Send(context.Background(), testMessage)
			if err != nil {
				t.Fatal(err)
			}
			if id != tc.wantID {
				t.Errorf("provider message ID = %q, want %q", id, tc.wantID)
			}
			tc.check(t, fake.request)
		})
	}
}

func checkMailgun(t *testing.T, r captured) {
	t.Helper()
	if r.method != http.MethodPost || r.path != "/v3/mg.example.com/messages" {
		t.Errorf("%s %s, want POST /v3/mg.example.com/messages", r.method, r.path)
	}
	wantHeader(t, r.header, "Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("api:mg-test-key")))
	mediaType, params, err := mime.ParseMediaType(r.header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("Content-Type = %q, want multipart/form-data", r.header.Get("Content-Type"))
	}
	form, err := multipart.NewReader(strings.NewReader(string(r.body)), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"from":              {`"Acme, Inc." <auth@example.com>`},
		"to":                {"user@example.com"},
		"subject":           {"Sign in to Acme"},
		"text":              {"Your code is 493817"},
		"html":              {"<p>Your code is <b>493817</b></p>"},
		"o:tracking":        {"no"},
		"o:tracking-clicks": {"no"},
		"o:tracking-opens":  {"no"},
		"v:message_ref":     {testMessageID},
		"h:X-Message-Ref":   {testMessageID},
		"h:Reply-To":        {"help@example.com"},
	}
	if !reflect.DeepEqual(form.Value, want) || len(form.File) != 0 {
		t.Fatalf("form = %v, want %v", form.Value, want)
	}
}

func TestProviderRefusals(t *testing.T) {
	type refusal struct {
		status      int
		contentType string
		body        string
		wantDetail  string
		wantFault   Fault
	}
	html502 := refusal{status: http.StatusBadGateway, contentType: "text/html", body: "<html><body><h1>502 Bad Gateway</h1></body></html>\n", wantDetail: "<html><body><h1>502 Bad Gateway</h1></body></html>", wantFault: Unavailable}
	tests := map[string]struct {
		kind     Kind
		host     string
		refusals []refusal
	}{
		"resend": {
			kind: Resend,
			host: "api.resend.com",
			refusals: []refusal{
				{status: 401, body: `{"name":"validation_error","statusCode":401,"message":"API key is invalid"}`, wantDetail: "API key is invalid"},
				{status: 403, body: `{"name":"validation_error","statusCode":403,"message":"The example.com domain is not verified. Please, add and verify your domain on https://resend.com/domains"}`, wantDetail: "The example.com domain is not verified. Please, add and verify your domain on https://resend.com/domains"},
				{status: 422, body: `{"statusCode":422,"message":"Invalid ` + "`from`" + ` field.","name":"validation_error"}`, wantDetail: "Invalid `from` field."},
				{status: 429, body: `{"statusCode":429,"message":"Too many requests. You can only make 10 requests per second.","name":"rate_limit_exceeded"}`, wantDetail: "Too many requests. You can only make 10 requests per second.", wantFault: Throttled},
				{status: 500, body: `{"statusCode":500,"message":"An unexpected error occurred.","name":"application_error"}`, wantDetail: "An unexpected error occurred.", wantFault: Unavailable},
				html502,
			},
		},
		"postmark": {
			kind: Postmark,
			host: "api.postmarkapp.com",
			refusals: []refusal{
				{status: 401, body: `{"ErrorCode":10,"Message":"The Server Token you provided in the X-Postmark-Server-Token request header was invalid."}`, wantDetail: "The Server Token you provided in the X-Postmark-Server-Token request header was invalid."},
				{status: 422, body: `{"ErrorCode":403,"Message":"Invalid request field(s): 'From'."}`, wantDetail: "Invalid request field(s): 'From'."},
				{status: 422, body: `{"ErrorCode":406,"Message":"You tried to send to recipient(s) that have been marked as inactive."}`, wantDetail: "You tried to send to recipient(s) that have been marked as inactive."},
				{status: 429, body: "", wantDetail: "", wantFault: Throttled},
				{status: 500, body: `{"ErrorCode":101,"Message":"An unexpected error occurred. Error ID: 1a2b3c"}`, wantDetail: "An unexpected error occurred. Error ID: 1a2b3c", wantFault: Unavailable},
				html502,
			},
		},
		"sendgrid": {
			kind: SendGrid,
			host: "api.sendgrid.com",
			refusals: []refusal{
				{status: 400, body: `{"errors":[{"message":"invalid request","field":"null"}]}`, wantDetail: "invalid request"},
				{status: 401, body: `{"errors":[{"message":"authorization required","field":"null"}]}`, wantDetail: "authorization required"},
				{status: 403, body: `{"errors":[{"message":"The from address does not match a verified Sender Identity.","field":"from","help":null}]}`, wantDetail: "The from address does not match a verified Sender Identity."},
				{status: 413, body: `{"errors":[{"message":"too big","field":"null"}]}`, wantDetail: "too big"},
				{status: 429, body: "{\n  \"errors\": [\n    {\n      \"field\": null,\n      \"message\": \"too many requests\"\n    },\n  ]\n}", wantDetail: "{\n  \"errors\": [\n    {\n      \"field\": null,\n      \"message\": \"too many requests\"\n    },\n  ]\n}", wantFault: Throttled},
				{status: 500, body: `{"errors":[{"message":"internal server error"}]}`, wantDetail: "internal server error", wantFault: Unavailable},
				html502,
			},
		},
		"mailgun": {
			kind: Mailgun,
			host: "api.mailgun.net",
			refusals: []refusal{
				{status: 400, body: `{"message":"to parameter is not a valid address. please check documentation."}`, wantDetail: "to parameter is not a valid address. please check documentation."},
				{status: 401, contentType: "text/plain", body: "Forbidden", wantDetail: "Forbidden"},
				{status: 404, body: `{"message":"Domain not found: mg.example.com"}`, wantDetail: "Domain not found: mg.example.com"},
				{status: 420, body: `{"message":"request limit exceeded"}`, wantDetail: "request limit exceeded", wantFault: Throttled},
				{status: 429, body: `{"message":"Domain example.com is not allowed to send: account-requests-per-sec limit exceeded, try again after 120 seconds"}`, wantDetail: "Domain example.com is not allowed to send: account-requests-per-sec limit exceeded, try again after 120 seconds", wantFault: Throttled},
				{status: 500, body: `{"message":"Internal Server Error"}`, wantDetail: "Internal Server Error", wantFault: Unavailable},
				html502,
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fake := newFakeProvider(t)
			sender, err := New(context.Background(), providerConfig(tc.kind), fake.client(tc.host))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.refusals {
				fake.respond = func(w http.ResponseWriter) {
					w.Header().Set("Content-Type", cmp.Or(r.contentType, "application/json"))
					w.WriteHeader(r.status)
					io.WriteString(w, r.body)
				}
				_, err := sender.Send(context.Background(), testMessage)
				var refused *SendError
				if !errors.As(err, &refused) {
					t.Fatalf("status %d: error %v is not a SendError", r.status, err)
				}
				if refused.Kind != tc.kind || refused.Status != r.status || refused.Detail != r.wantDetail || refused.Fault != r.wantFault {
					t.Errorf("status %d: SendError %+v, want detail %q and fault %d", r.status, refused, r.wantDetail, r.wantFault)
				}
			}
		})
	}
}

func TestSESRefusals(t *testing.T) {
	t.Setenv("AWS_MAX_ATTEMPTS", "1")
	tests := map[string]struct {
		status     int
		errorType  string
		body       string
		wantDetail string
		wantFault  Fault
	}{
		"unverified sender": {status: 400, errorType: "MessageRejected", body: `{"message":"Email address is not verified. The following identities failed the check in region US-EAST-1: auth@example.com"}`,
			wantDetail: "MessageRejected: Email address is not verified. The following identities failed the check in region US-EAST-1: auth@example.com"},
		"sending paused": {status: 400, errorType: "SendingPausedException", body: `{"message":"Sending is paused for this account."}`, wantDetail: "SendingPausedException: Sending is paused for this account."},
		"bad credentials": {status: 403, errorType: "UnrecognizedClientException", body: `{"message":"The security token included in the request is invalid."}`,
			wantDetail: "UnrecognizedClientException: The security token included in the request is invalid."},
		"no configuration set":  {status: 404, errorType: "NotFoundException", body: `{"message":"Configuration set <emailauthn-events> does not exist."}`, wantDetail: "NotFoundException: Configuration set <emailauthn-events> does not exist."},
		"sending rate exceeded": {status: 429, errorType: "TooManyRequestsException", body: `{"message":"Maximum sending rate exceeded."}`, wantDetail: "TooManyRequestsException: Maximum sending rate exceeded.", wantFault: Throttled},
		"daily quota exceeded":  {status: 400, errorType: "LimitExceededException", body: `{"message":"Daily message quota exceeded."}`, wantDetail: "LimitExceededException: Daily message quota exceeded.", wantFault: Throttled},
		"service failure":       {status: 500, errorType: "InternalFailure", body: `{"message":"The request processing has failed because of an unknown error, exception or failure."}`, wantDetail: "InternalFailure: The request processing has failed because of an unknown error, exception or failure.", wantFault: Unavailable},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fake := newFakeProvider(t)
			fake.respond = func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Amzn-ErrorType", tc.errorType)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}
			sender, err := New(context.Background(), providerConfig(SES), fake.client("email.us-east-1.amazonaws.com"))
			if err != nil {
				t.Fatal(err)
			}
			_, err = sender.Send(context.Background(), testMessage)
			var refused *SendError
			if !errors.As(err, &refused) || refused.Kind != SES || refused.Detail != tc.wantDetail || refused.Fault != tc.wantFault {
				t.Fatalf("error = %v, want a SendError with %q", err, tc.wantDetail)
			}
		})
	}
}

func TestSESCredentials(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIAAMBIENT")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "ambient-secret")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_MAX_ATTEMPTS", "1")
	keyless := providerConfig(SES)
	keyless.SES.AccessKeyID, keyless.SES.SecretAccessKey = "", ""
	type build func(context.Context, Config, *http.Client) (Sender, error)
	tests := map[string]struct {
		build   build
		cfg     Config
		wantKey string
	}{
		"a project's own keys":   {build: New, cfg: providerConfig(SES), wantKey: "AKIATESTKEY"},
		"a project without keys": {build: New, cfg: keyless},
		"a project's sender past validation": {build: func(ctx context.Context, cfg Config, client *http.Client) (Sender, error) {
			return newSES(ctx, cfg, client, false)
		}, cfg: keyless},
		"the system's own keys":   {build: NewSystem, cfg: providerConfig(SES), wantKey: "AKIATESTKEY"},
		"the system without keys": {build: NewSystem, cfg: keyless, wantKey: "AKIAAMBIENT"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			fake := newFakeProvider(t)
			fake.respond = func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"MessageId":"ses-1"}`)
			}
			sender, err := tc.build(context.Background(), tc.cfg, fake.client("email.us-east-1.amazonaws.com"))
			if err == nil {
				_, err = sender.Send(context.Background(), testMessage)
			}
			auth := fake.request.header.Get("Authorization")
			if tc.wantKey == "" {
				if err == nil || strings.Contains(auth, "AKIAAMBIENT") {
					t.Fatalf("a project without keys sent with %q (%v), want a refusal before the server's credentials are used", auth, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+tc.wantKey+"/") {
				t.Fatalf("Authorization = %q, want it signed by %s", auth, tc.wantKey)
			}
		})
	}
	_, err := New(context.Background(), keyless, http.DefaultClient)
	if problems, _ := errors.AsType[Problems](err); len(problems) == 0 || problems[0].Field != "ses.access_key_id" {
		t.Fatalf("New without keys: %v, want a problem on ses.access_key_id", err)
	}
}

func TestProviderUnreachable(t *testing.T) {
	for _, kind := range []Kind{Resend, Postmark, SendGrid, Mailgun} {
		t.Run(string(kind), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err == nil {
					_ = conn.Close()
				}
			}))
			defer server.Close()
			host := map[Kind]string{Resend: "api.resend.com", Postmark: "api.postmarkapp.com", SendGrid: "api.sendgrid.com", Mailgun: "api.mailgun.net"}[kind]
			sender, err := New(context.Background(), providerConfig(kind), &http.Client{Transport: reroute{host: server.URL}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = sender.Send(context.Background(), testMessage)
			var refused *SendError
			if err == nil || errors.As(err, &refused) || !strings.HasPrefix(err.Error(), "reach "+string(kind)) {
				t.Fatalf("a dropped connection gave %v, want a reach error that is not a refusal", err)
			}
		})
	}
}
