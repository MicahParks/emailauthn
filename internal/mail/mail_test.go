package mail

import (
	"errors"
	"slices"
	"testing"
)

func TestValidate(t *testing.T) {
	const arn = "arn:aws:sns:us-east-1:123456789012:emailauthn"
	ses := func(c SESConfig) Config {
		return Config{Kind: SES, FromAddress: "a@example.com", SES: c}
	}
	postmark := func(username, password string) Config {
		return Config{Kind: Postmark, FromAddress: "a@example.com", Postmark: PostmarkConfig{ServerToken: "t", WebhookUsername: username, WebhookPassword: password}}
	}
	tests := map[string]struct {
		cfg    Config
		system bool
		fields []string
	}{
		"resend":                       {cfg: Config{Kind: Resend, FromAddress: "a@example.com", Resend: ResendConfig{APIKey: "k"}}},
		"resend without key":           {cfg: Config{Kind: Resend, FromAddress: "a@example.com"}, fields: []string{"resend.api_key"}},
		"no from address":              {cfg: Config{Kind: Resend, Resend: ResendConfig{APIKey: "k"}}, fields: []string{"from_address"}},
		"from with name":               {cfg: Config{Kind: Resend, FromAddress: "A <a@example.com>", Resend: ResendConfig{APIKey: "k"}}, fields: []string{"from_address"}},
		"bad reply-to":                 {cfg: Config{Kind: Resend, FromAddress: "a@example.com", ReplyTo: "nope", Resend: ResendConfig{APIKey: "k"}}, fields: []string{"reply_to"}},
		"ses keys":                     {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA", SecretAccessKey: "s"})},
		"ses without keys":             {cfg: ses(SESConfig{Region: "us-east-1"}), fields: []string{"ses.access_key_id", "ses.secret_access_key"}},
		"ses half credentials":         {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA"}), fields: []string{"ses.secret_access_key"}},
		"ses a secret alone":           {cfg: ses(SESConfig{SecretAccessKey: "s"}), fields: []string{"ses.region", "ses.access_key_id"}},
		"system ses role credentials":  {cfg: ses(SESConfig{Region: "us-east-1"}), system: true},
		"system ses half credentials":  {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA"}), system: true, fields: []string{"ses.secret_access_key"}},
		"system ses a secret alone":    {cfg: ses(SESConfig{Region: "us-east-1", SecretAccessKey: "s"}), system: true, fields: []string{"ses.access_key_id"}},
		"ses topic":                    {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA", SecretAccessKey: "s", SNSTopicARN: arn})},
		"ses topic in China":           {cfg: ses(SESConfig{Region: "cn-north-1", AccessKeyID: "AKIA", SecretAccessKey: "s", SNSTopicARN: "arn:aws-cn:sns:cn-north-1:123456789012:emailauthn"})},
		"ses queue, not a topic":       {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA", SecretAccessKey: "s", SNSTopicARN: "arn:aws:sqs:us-east-1:123456789012:emailauthn"}), fields: []string{"ses.sns_topic_arn"}},
		"ses topic name alone":         {cfg: ses(SESConfig{Region: "us-east-1", AccessKeyID: "AKIA", SecretAccessKey: "s", SNSTopicARN: "emailauthn"}), fields: []string{"ses.sns_topic_arn"}},
		"postmark webhook credentials": {cfg: postmark("emailauthn", "a-long-webhook-password")},
		"postmark username with colon": {cfg: postmark("email:authn", "a-long-webhook-password"), fields: []string{"postmark.webhook_username"}},
		"postmark username alone":      {cfg: postmark("emailauthn", ""), fields: []string{"postmark.webhook_password"}},
		"postmark short password":      {cfg: postmark("emailauthn", "fifteen-chars!!"), fields: []string{"postmark.webhook_password"}},
		"mailgun, nothing more":        {cfg: Config{Kind: Mailgun}, fields: []string{"from_address", "mailgun.api_key", "mailgun.domain"}},
		"mailgun bad region":           {cfg: Config{Kind: Mailgun, FromAddress: "a@example.com", Mailgun: MailgunConfig{APIKey: "k", Domain: "d", Region: "ap"}}, fields: []string{"mailgun.region"}},
		"smtp default security":        {cfg: Config{Kind: SMTP, FromAddress: "a@example.com", SMTP: SMTPConfig{Host: "smtp.example.com", Port: 587}}},
		"smtp, nothing more":           {cfg: Config{Kind: SMTP, FromAddress: "a@example.com"}, fields: []string{"smtp.host", "smtp.port"}},
		"smtp port":                    {cfg: Config{Kind: SMTP, FromAddress: "a@example.com", SMTP: SMTPConfig{Host: "smtp.example.com", Port: 70000, Security: "ssl"}}, fields: []string{"smtp.port", "smtp.security"}},
		"no kind":                      {cfg: Config{FromAddress: "a@example.com"}, fields: []string{"kind"}},
		"unknown kind":                 {cfg: Config{Kind: "pigeon", FromAddress: "a@example.com"}, fields: []string{"kind"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			validate := tc.cfg.Validate
			if tc.system {
				validate = tc.cfg.ValidateSystem
			}
			err := validate()
			var fields []string
			if problems, ok := errors.AsType[Problems](err); ok {
				for _, problem := range problems {
					fields = append(fields, problem.Field)
				}
			} else if err != nil {
				t.Fatalf("Validate returned %T, want Problems", err)
			}
			if !slices.Equal(fields, tc.fields) {
				t.Fatalf("problems on %q, want %q: %v", fields, tc.fields, err)
			}
		})
	}
}

func TestSendingIgnoresWebhookAuthentication(t *testing.T) {
	cfg := Config{
		Kind:     SES,
		SES:      SESConfig{Region: "us-east-1", SNSTopicARN: "arn:aws:sns:us-east-1:123456789012:emailauthn"},
		Postmark: PostmarkConfig{WebhookUsername: "emailauthn", WebhookPassword: "a-long-webhook-password"},
	}
	if got := cfg.Sending(); got.SES.SNSTopicARN != "" || got.Postmark != (PostmarkConfig{}) || got.SES.Region != "us-east-1" {
		t.Fatalf("Sending() = %+v, want the webhook settings cleared and the rest kept", got)
	}
}

func TestRefusalDetail(t *testing.T) {
	tests := map[string]struct {
		body string
		want string
	}{
		"resend":       {body: `{"message":"API key is invalid","name":"validation_error","statusCode":401}`, want: "API key is invalid"},
		"postmark":     {body: `{"ErrorCode":10,"Message":"Bad or missing Server API token."}`, want: "Bad or missing Server API token."},
		"sendgrid":     {body: `{"errors":[{"message":"The from address does not match a verified Sender Identity.","field":"from"}]}`, want: "The from address does not match a verified Sender Identity."},
		"plain text":   {body: " Forbidden\n", want: "Forbidden"},
		"other JSON":   {body: `{"code":"nope"}`, want: `{"code":"nope"}`},
		"empty":        {body: "", want: ""},
		"JSON message": {body: `{"message":""}`, want: `{"message":""}`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := refusalDetail([]byte(test.body)); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestSendErrorNamesTheProvider(t *testing.T) {
	tests := map[string]struct {
		err  SendError
		want string
	}{
		"status":       {err: SendError{Kind: SendGrid, Status: 401, Detail: "bad key"}, want: "SendGrid refused the email with status 401: bad key"},
		"no status":    {err: SendError{Kind: SES, Detail: "UnrecognizedClientException: invalid"}, want: "Amazon SES refused the email: UnrecognizedClientException: invalid"},
		"smtp":         {err: SendError{Kind: SMTP, Detail: "535 auth failed"}, want: "the SMTP server refused the email: 535 auth failed"},
		"unknown kind": {err: SendError{Kind: "other", Status: 400, Detail: "x"}, want: "other refused the email with status 400: x"},
		"throttled":    {err: SendError{Kind: Mailgun, Status: 420, Fault: Throttled, Detail: "slow down"}, want: "Mailgun rate limited the email with status 420: slow down"},
		"unavailable":  {err: SendError{Kind: Resend, Status: 502, Fault: Unavailable, Detail: "bad gateway"}, want: "Resend failed to accept the email with status 502: bad gateway"},
		"deferred":     {err: SendError{Kind: SMTP, Fault: Unavailable, Detail: "451 4.3.0 try again later"}, want: "the SMTP server failed to accept the email: 451 4.3.0 try again later"},
		"no detail":    {err: SendError{Kind: Postmark, Status: 429, Fault: Throttled}, want: "Postmark rate limited the email with status 429"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := test.err.Error(); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestReplyFault(t *testing.T) {
	tests := map[string]struct {
		code int
		want Fault
	}{
		"service not available": {code: 421, want: Unavailable},
		"mailbox busy":          {code: 450, want: Unavailable},
		"local error":           {code: 451, want: Unavailable},
		"login refused":         {code: 535, want: Refused},
		"mailbox unavailable":   {code: 550, want: Refused},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := replyFault(test.code); got != test.want {
				t.Errorf("got %d, want %d", got, test.want)
			}
		})
	}
}
