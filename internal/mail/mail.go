package mail

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	netmail "net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Kind string

const (
	Resend   Kind = "resend"
	SES      Kind = "ses"
	Mailgun  Kind = "mailgun"
	SendGrid Kind = "sendgrid"
	Postmark Kind = "postmark"
	SMTP     Kind = "smtp"
)

type Config struct {
	Kind        Kind           `json:"kind"`
	FromAddress string         `json:"fromAddress"`
	FromName    string         `json:"fromName"`
	ReplyTo     string         `json:"replyTo"`
	Resend      ResendConfig   `json:"resend"`
	SES         SESConfig      `json:"ses"`
	Mailgun     MailgunConfig  `json:"mailgun"`
	SendGrid    SendGridConfig `json:"sendgrid"`
	Postmark    PostmarkConfig `json:"postmark"`
	SMTP        SMTPConfig     `json:"smtp"`
}

type ResendConfig struct {
	APIKey        string `json:"apiKey"`
	WebhookSecret string `json:"webhookSecret"`
}

type SESConfig struct {
	Region           string `json:"region"`
	AccessKeyID      string `json:"accessKeyId"`
	SecretAccessKey  string `json:"secretAccessKey"`
	ConfigurationSet string `json:"configurationSet"`
	SNSTopicARN      string `json:"snsTopicArn"`
}

type MailgunConfig struct {
	APIKey            string `json:"apiKey"`
	Domain            string `json:"domain"`
	Region            string `json:"region"`
	WebhookSigningKey string `json:"webhookSigningKey"`
}

type SendGridConfig struct {
	APIKey           string `json:"apiKey"`
	WebhookPublicKey string `json:"webhookPublicKey"`
}

type PostmarkConfig struct {
	ServerToken     string `json:"serverToken"`
	MessageStream   string `json:"messageStream"`
	WebhookUsername string `json:"webhookUsername"`
	WebhookPassword string `json:"webhookPassword"`
}

type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Security string `json:"security"`
}

const (
	SMTPStartTLS = "starttls"
	SMTPTLS      = "tls"
	SMTPNone     = "none"
)

const minWebhookPassword = 16

var snsTopicARN = regexp.MustCompile(`^arn:aws[a-z-]*:sns:[a-z0-9-]+:[0-9]{12}:[A-Za-z0-9_-]{1,256}(\.fifo)?$`)

func (c Config) Sending() Config {
	c.Resend.WebhookSecret = ""
	c.SES.SNSTopicARN = ""
	c.Mailgun.WebhookSigningKey = ""
	c.SendGrid.WebhookPublicKey = ""
	c.Postmark.WebhookUsername, c.Postmark.WebhookPassword = "", ""
	return c
}

type Problem struct {
	Field string
	Text  string
}

type Problems []Problem

func (p Problems) Error() string {
	texts := make([]string, len(p))
	for i, problem := range p {
		texts[i] = problem.Text
	}
	return strings.Join(texts, "; ")
}

func (c *Config) Validate() error {
	return c.validate(false)
}

func (c *Config) ValidateSystem() error {
	return c.validate(true)
}

func (c *Config) validate(system bool) error {
	var problems Problems
	problem := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Text: fmt.Sprintf(format, args...)})
	}
	require := func(field, title, value string) {
		if value == "" {
			problem(field, "%s is required", title)
		}
	}
	switch c.Kind {
	case Resend, SES, Mailgun, SendGrid, Postmark, SMTP:
	case "":
		problem("kind", "choose a provider")
	default:
		problem("kind", "%q is not a provider: smtp, resend, ses, mailgun, sendgrid, or postmark", c.Kind)
	}
	switch _, err := netmail.ParseAddress(c.FromAddress); {
	case c.FromAddress == "":
		problem("from_address", "From address is required")
	case err != nil || strings.ContainsAny(c.FromAddress, "<> "):
		problem("from_address", "from address %q is not an email address", c.FromAddress)
	}
	if c.ReplyTo != "" {
		if _, err := netmail.ParseAddress(c.ReplyTo); err != nil {
			problem("reply_to", "reply-to %q is not an email address", c.ReplyTo)
		}
	}
	switch c.Kind {
	case SMTP:
		require("smtp.host", "SMTP host", c.SMTP.Host)
		if c.SMTP.Port == 0 {
			problem("smtp.port", "SMTP port is required")
		} else if c.SMTP.Port < 1 || c.SMTP.Port > 65535 {
			problem("smtp.port", "SMTP port %d is out of range", c.SMTP.Port)
		}
		if c.SMTP.Security == "" {
			c.SMTP.Security = SMTPStartTLS
		}
		if c.SMTP.Security != SMTPStartTLS && c.SMTP.Security != SMTPTLS && c.SMTP.Security != SMTPNone {
			problem("smtp.security", "SMTP security %q must be starttls, tls, or none", c.SMTP.Security)
		}
	case Resend:
		require("resend.api_key", "Resend API key", c.Resend.APIKey)
	case SES:
		require("ses.region", "SES region", c.SES.Region)
		switch {
		case !system:
			if c.SES.AccessKeyID == "" {
				problem("ses.access_key_id", "SES access key ID is required: a project sends with its own AWS keys, never the server's")
			}
			require("ses.secret_access_key", "SES secret access key", c.SES.SecretAccessKey)
		case (c.SES.AccessKeyID == "") != (c.SES.SecretAccessKey == ""):
			missing := "ses.access_key_id"
			if c.SES.AccessKeyID != "" {
				missing = "ses.secret_access_key"
			}
			problem(missing, "SES needs both an access key ID and a secret access key, or neither")
		}
		if c.SES.SNSTopicARN != "" && !snsTopicARN.MatchString(c.SES.SNSTopicARN) {
			problem("ses.sns_topic_arn", "SNS topic ARN %q is not a topic's ARN, such as arn:aws:sns:us-east-1:123456789012:emailauthn", c.SES.SNSTopicARN)
		}
	case Mailgun:
		require("mailgun.api_key", "Mailgun API key", c.Mailgun.APIKey)
		require("mailgun.domain", "Mailgun domain", c.Mailgun.Domain)
		if c.Mailgun.Region == "" {
			c.Mailgun.Region = "us"
		}
		if c.Mailgun.Region != "us" && c.Mailgun.Region != "eu" {
			problem("mailgun.region", "Mailgun region %q must be us or eu", c.Mailgun.Region)
		}
	case SendGrid:
		require("sendgrid.api_key", "SendGrid API key", c.SendGrid.APIKey)
	case Postmark:
		require("postmark.server_token", "Postmark server token", c.Postmark.ServerToken)
		if c.Postmark.MessageStream == "" {
			c.Postmark.MessageStream = "outbound"
		}
		username, password := c.Postmark.WebhookUsername, c.Postmark.WebhookPassword
		if strings.Contains(username, ":") {
			problem("postmark.webhook_username", "Postmark webhook username cannot contain a colon")
		}
		switch {
		case username != "" && password == "":
			problem("postmark.webhook_password", "Postmark webhook password is required with a webhook username")
		case password != "" && utf8.RuneCountInString(password) < minWebhookPassword:
			problem("postmark.webhook_password", "Postmark webhook password must be at least %d characters", minWebhookPassword)
		}
	}
	if len(problems) > 0 {
		return problems
	}
	return nil
}

func (c *Config) from() string {
	return (&netmail.Address{Name: c.FromName, Address: c.FromAddress}).String()
}

type Message struct {
	ID      string
	To      string
	Subject string
	HTML    string
	Text    string
}

const (
	RefHeader = "X-Message-Ref"
	RefKey    = "message_ref"
)

type Sender interface {
	Send(ctx context.Context, m Message) (providerMessageID string, err error)
}

type Fault int

const (
	Refused Fault = iota
	Throttled
	Unavailable
)

type SendError struct {
	Kind   Kind
	Status int
	Fault  Fault
	Detail string
}

var kindNames = map[Kind]string{
	Resend:   "Resend",
	SES:      "Amazon SES",
	Mailgun:  "Mailgun",
	SendGrid: "SendGrid",
	Postmark: "Postmark",
	SMTP:     "the SMTP server",
}

var faultVerbs = map[Fault]string{
	Refused:     "refused",
	Throttled:   "rate limited",
	Unavailable: "failed to accept",
}

func (e *SendError) Error() string {
	text := cmp.Or(kindNames[e.Kind], string(e.Kind)) + " " + faultVerbs[e.Fault] + " the email"
	if e.Status != 0 {
		text += fmt.Sprintf(" with status %d", e.Status)
	}
	if e.Detail != "" {
		text += ": " + e.Detail
	}
	return text
}

func New(ctx context.Context, cfg Config, client *http.Client) (Sender, error) {
	return build(ctx, cfg, client, false)
}

func NewSystem(ctx context.Context, cfg Config, client *http.Client) (Sender, error) {
	return build(ctx, cfg, client, true)
}

func build(ctx context.Context, cfg Config, client *http.Client, system bool) (Sender, error) {
	if err := cfg.validate(system); err != nil {
		return nil, err
	}
	switch cfg.Kind {
	case Resend:
		return &resend{cfg: cfg, client: client, baseURL: "https://api.resend.com"}, nil
	case SES:
		return newSES(ctx, cfg, client, system)
	case Mailgun:
		base := "https://api.mailgun.net"
		if cfg.Mailgun.Region == "eu" {
			base = "https://api.eu.mailgun.net"
		}
		return &mailgun{cfg: cfg, client: client, baseURL: base}, nil
	case SendGrid:
		return &sendgrid{cfg: cfg, client: client, baseURL: "https://api.sendgrid.com"}, nil
	case Postmark:
		return &postmark{cfg: cfg, client: client, baseURL: "https://api.postmarkapp.com"}, nil
	default:
		return &smtpSender{cfg: cfg}, nil
	}
}
