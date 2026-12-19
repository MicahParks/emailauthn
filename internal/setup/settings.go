package setup

import (
	"github.com/MicahParks/emailauthn/internal/config"
)

type Section string

const (
	SectionInstance    Section = "instance"
	SectionDatabase    Section = "database"
	SectionLicense     Section = "license"
	SectionSystemEmail Section = "system_email"
	SectionAdmins      Section = "admins"
	SectionSecurityLog Section = "security_log"
	SectionOther       Section = "other"
)

type Need string

const (
	NeedOptional                 Need = "optional"
	NeedRequired                 Need = "required"
	NeedRequiredOutsideLocalMode Need = "required_outside_local_mode"
)

type Setting struct {
	Name     string   `json:"name"`
	Section  Section  `json:"section"`
	Title    string   `json:"title"`
	Meaning  string   `json:"meaning"`
	Secret   bool     `json:"secret,omitempty"`
	Need     Need     `json:"need"`
	Default  string   `json:"default,omitempty"`
	Options  []string `json:"options,omitempty"`
	Example  string   `json:"example,omitempty"`
	Generate string   `json:"generate,omitempty"`
	Provider string   `json:"provider,omitempty"`
}

type note struct {
	section  Section
	title    string
	meaning  string
	options  []string
	example  string
	generate string
	provider string
}

const (
	publicURL            = "EMAILAUTHN_PUBLIC_URL"
	admins               = "EMAILAUTHN_ADMINS"
	databaseURL          = "EMAILAUTHN_DATABASE_URL"
	encryptionKeys       = "EMAILAUTHN_ENCRYPTION_KEYS"
	modeName             = "EMAILAUTHN_MODE"
	licenseFree          = "EMAILAUTHN_LICENSE_FREE"
	licenseTrialStart    = "EMAILAUTHN_LICENSE_TRIAL_START"
	licenseKey           = "EMAILAUTHN_LICENSE_KEY"
	emailKind            = "EMAILAUTHN_SYSTEM_EMAIL_KIND"
	fromAddress          = "EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS"
	replyTo              = "EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO"
	smtpHost             = "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST"
	smtpPort             = "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT"
	smtpUsername         = "EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME"
	smtpPassword         = "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD"
	smtpSecurity         = "EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY"
	resendAPIKey         = "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY"
	sesRegion            = "EMAILAUTHN_SYSTEM_EMAIL_SES_REGION"
	sesAccessKeyID       = "EMAILAUTHN_SYSTEM_EMAIL_SES_ACCESS_KEY_ID"
	sesSecretAccessKey   = "EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY"
	mailgunAPIKey        = "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY"
	mailgunDomain        = "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN"
	mailgunRegion        = "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION"
	sendgridAPIKey       = "EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY"
	postmarkServerToken  = "EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN"
	clientIPHeader       = "EMAILAUTHN_CLIENT_IP_HEADER"
	bootstrapTokenSHA256 = "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256"
	webhookURL           = "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL"
	webhookSecret        = "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET"
	logLevel             = "EMAILAUTHN_LOG_LEVEL"
	logFormat            = "EMAILAUTHN_LOG_FORMAT"

	generateKey = "openssl rand -base64 32"
	generateHex = "openssl rand -hex 32"
)

var notes = map[string]note{
	publicURL: {
		section: SectionInstance, title: "Public URL", example: "https://auth.example.com",
		meaning: "Where browsers and SDKs reach the instance: a scheme and a host, no path. It is the issuer of every token, so every replica sets the same one.",
	},
	admins: {
		section: SectionAdmins, title: "Instance admins", example: "you@example.com",
		meaning: "The email addresses that are instance admins, separated by commas. Each may always sign in to the dashboard, and only this list makes an account an instance admin.",
	},
	databaseURL: {
		section: SectionDatabase, title: "Database URL", example: "postgres://emailauthn:password@db.example.com:5432/emailauthn",
		meaning: "The PostgreSQL 18 database, as a connection URL. The first start loads the schema, and each upgrade migrates it.",
	},
	encryptionKeys: {
		section: SectionDatabase, title: "Encryption keys", generate: generateKey,
		meaning: "The keys that encrypt the secrets in the database, separated by commas, the current one first. A backup is useless without them: keep a copy off the server.",
	},
	modeName: {
		section: SectionInstance, title: "Mode", options: []string{config.LocalMode},
		meaning: "local runs local mode on your own machine: every email is written to the log and none is sent. Unset for an instance that sends email.",
	},
	licenseFree: {
		section: SectionLicense, title: "Free license", options: []string{"community", "free-trial"},
		meaning: "A free license, for whoever it covers: community, or free-trial with the date it started.",
	},
	licenseTrialStart: {
		section: SectionLicense, title: "Free Trial start", example: "2026-12-12",
		meaning: "The date Free Trial started, as YYYY-MM-DD. It covers that day and the 30 after it.",
	},
	licenseKey: {
		section: SectionLicense, title: "License key", example: "EMAILAUTHN-1.…",
		meaning: "A license key bought at emailauthn.com, which grants the Hypoxia Commercial License. It wins over a free license, and one that does not verify stops the server at start.",
	},
	emailKind: {
		section: SectionSystemEmail, title: "Provider", options: []string{"smtp", "resend", "ses", "mailgun", "sendgrid", "postmark"},
		meaning: "How the dashboard sends its own email, such as sign-in codes and invitations. Each project connects its own provider later, in the dashboard.",
	},
	fromAddress: {
		section: SectionSystemEmail, title: "From address", example: "auth@example.com",
		meaning: "The address the dashboard's email comes from, on a domain your provider has verified.",
	},
	"EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME": {
		section: SectionSystemEmail, title: "From name", example: "Example",
		meaning: "The name shown beside the from address.",
	},
	replyTo: {
		section: SectionSystemEmail, title: "Reply-to", example: "support@example.com",
		meaning: "Where a reply to the dashboard's email goes. Unset, replies go to the from address.",
	},
	smtpHost: {
		section: SectionSystemEmail, title: "SMTP host", example: "smtp.example.com", provider: "smtp",
		meaning: "The SMTP server's host name.",
	},
	smtpPort: {
		section: SectionSystemEmail, title: "SMTP port", example: "587", provider: "smtp",
		meaning: "The SMTP server's port: usually 587 with STARTTLS, or 465 with TLS.",
	},
	smtpUsername: {
		section: SectionSystemEmail, title: "SMTP username", example: "auth@example.com", provider: "smtp",
		meaning: "The login the SMTP server asks for. Unset for a server that takes none.",
	},
	smtpPassword: {
		section: SectionSystemEmail, title: "SMTP password", provider: "smtp",
		meaning: "The password of that login.",
	},
	smtpSecurity: {
		section: SectionSystemEmail, title: "SMTP security", options: []string{"starttls", "tls", "none"}, provider: "smtp",
		meaning: "How the connection is encrypted: starttls upgrades a plain connection, tls encrypts from the first byte, none sends in the clear.",
	},
	resendAPIKey: {
		section: SectionSystemEmail, title: "Resend API key", example: "re_…", provider: "resend",
		meaning: "A Resend API key that may send from the from address's domain.",
	},
	sesRegion: {
		section: SectionSystemEmail, title: "SES region", example: "us-east-1", provider: "ses",
		meaning: "The AWS region whose Amazon SES sends the email.",
	},
	sesAccessKeyID: {
		section: SectionSystemEmail, title: "SES access key ID", example: "AKIA…", provider: "ses",
		meaning: "An AWS access key ID. Leave both keys unset to use the default AWS credential chain, such as an instance role.",
	},
	sesSecretAccessKey: {
		section: SectionSystemEmail, title: "SES secret access key", provider: "ses",
		meaning: "The secret access key of that access key ID.",
	},
	"EMAILAUTHN_SYSTEM_EMAIL_SES_CONFIGURATION_SET": {
		section: SectionSystemEmail, title: "SES configuration set", provider: "ses",
		meaning: "An SES configuration set to send with. Unset sends with none.",
	},
	mailgunAPIKey: {
		section: SectionSystemEmail, title: "Mailgun API key", provider: "mailgun",
		meaning: "A Mailgun sending API key for the domain.",
	},
	mailgunDomain: {
		section: SectionSystemEmail, title: "Mailgun domain", example: "mg.example.com", provider: "mailgun",
		meaning: "The sending domain as Mailgun names it.",
	},
	mailgunRegion: {
		section: SectionSystemEmail, title: "Mailgun region", options: []string{"us", "eu"}, provider: "mailgun",
		meaning: "The Mailgun region the domain lives in.",
	},
	sendgridAPIKey: {
		section: SectionSystemEmail, title: "SendGrid API key", example: "SG.…", provider: "sendgrid",
		meaning: "A SendGrid API key with Mail Send access.",
	},
	postmarkServerToken: {
		section: SectionSystemEmail, title: "Postmark server token", provider: "postmark",
		meaning: "The server API token of the Postmark server that sends the email.",
	},
	"EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_MESSAGE_STREAM": {
		section: SectionSystemEmail, title: "Postmark message stream", provider: "postmark",
		meaning: "The transactional message stream to send through.",
	},
	"EMAILAUTHN_CAPTCHA_PROVIDER": {
		section: SectionAdmins, title: "CAPTCHA provider", options: []string{"none", "turnstile", "recaptcha", "hcaptcha"},
		meaning: "A CAPTCHA on the dashboard's own sign-in page. A project's CAPTCHA for its users is set in the dashboard instead.",
	},
	"EMAILAUTHN_CAPTCHA_SITE_KEY": {
		section: SectionAdmins, title: "CAPTCHA site key",
		meaning: "The site key of that CAPTCHA provider.",
	},
	"EMAILAUTHN_CAPTCHA_SECRET": {
		section: SectionAdmins, title: "CAPTCHA secret",
		meaning: "The secret key of that CAPTCHA provider.",
	},
	clientIPHeader: {
		section: SectionInstance, title: "Client IP header", example: "X-Forwarded-For",
		meaning: "The header your reverse proxy writes the client's address into; the rightmost address in it is used. Unset uses the connection's address.",
	},
	"EMAILAUTHN_METRICS_TOKEN": {
		section: SectionOther, title: "Metrics token", generate: generateHex,
		meaning: "A bearer token that unlocks the Prometheus metrics at /api/metrics. Unset turns the endpoint off.",
	},
	bootstrapTokenSHA256: {
		section: SectionAdmins, title: "Bootstrap token SHA-256",
		meaning: "The SHA-256, in hex, of a bootstrap token. The token acts as an instance admin through the management API only, so Terraform can create the first projects before anyone signs in. Unset it once an instance admin has signed in.",
	},
	"EMAILAUTHN_MCP_ENABLED": {
		section: SectionOther, title: "MCP server", options: []string{"false", "true"},
		meaning: "true serves the MCP server at /mcp, so coding agents can connect as a dashboard account.",
	},
	"EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS": {
		section: SectionOther, title: "MCP private clients", options: []string{"false", "true"},
		meaning: "true lets the MCP server fetch an agent's metadata document from a private address, for an agent platform inside your network.",
	},
	"EMAILAUTHN_ADMIN_MFA": {
		section: SectionAdmins, title: "Two-factor sign-in", options: []string{"off", "optional", "required"},
		meaning: "Two-factor sign-in for dashboard accounts: off, optional (each account may add an authenticator app or a passkey), or required (each account sets one up at its next sign-in).",
	},
	"EMAILAUTHN_ADMIN_PASSWORD": {
		section: SectionAdmins, title: "Password sign-in", options: []string{"false", "true"},
		meaning: "true lets dashboard accounts sign in with a password as well as an emailed code.",
	},
	"EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS": {
		section: SectionOther, title: "Private sign-in providers", options: []string{"false", "true"},
		meaning: "true lets a generic OpenID Connect or self-managed GitLab sign-in provider live at a private address or over http, for an identity provider inside your network.",
	},
	webhookURL: {
		section: SectionSecurityLog, title: "Webhook URL", example: "https://siem.example.com/emailauthn",
		meaning: "Streams every security event of every project, and of the instance, to this URL as signed JSON, for a SIEM or log pipeline.",
	},
	webhookSecret: {
		section: SectionSecurityLog, title: "Webhook secret", generate: generateHex,
		meaning: "The secret that signs each delivery to the webhook URL, at least 32 characters.",
	},
	"EMAILAUTHN_SECURITY_EVENTS_STDOUT": {
		section: SectionSecurityLog, title: "Write events to stdout", options: []string{"false", "true"},
		meaning: "true writes every security event to standard output as one JSON line, apart from the server log, for a log collector to pick up.",
	},
	"EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS": {
		section: SectionSecurityLog, title: "Retention in days", example: "365",
		meaning: "How many days security events are kept, from 30 to 36500. Older events are deleted daily.",
	},
	"EMAILAUTHN_LISTEN": {
		section: SectionOther, title: "Listen address", example: "127.0.0.1:8080",
		meaning: "The address the server binds.",
	},
	logLevel: {
		section: SectionOther, title: "Log level", options: []string{"debug", "info", "warn", "error"},
		meaning: "How much the server logs.",
	},
	logFormat: {
		section: SectionOther, title: "Log format", options: []string{"json", "text"},
		meaning: "json for a log collector, text for reading in a terminal.",
	},
	"EMAILAUTHN_DATABASE_MAX_CONNS": {
		section: SectionDatabase, title: "Database connections", example: "20",
		meaning: "The most connections the server opens to PostgreSQL.",
	},
	"EMAILAUTHN_SHUTDOWN_GRACE": {
		section: SectionOther, title: "Shutdown grace", example: "20s",
		meaning: "How long requests in flight get to finish on shutdown, as a duration such as 30s.",
	},
}

var needs = map[config.Need]Need{
	config.Optional:                 NeedOptional,
	config.Required:                 NeedRequired,
	config.RequiredOutsideLocalMode: NeedRequiredOutsideLocalMode,
}

func Settings() []Setting {
	settings := make([]Setting, len(config.Variables))
	for i, v := range config.Variables {
		n := notes[v.Name]
		settings[i] = Setting{
			Name:     v.Name,
			Section:  n.section,
			Title:    n.title,
			Meaning:  n.meaning,
			Secret:   v.Secret,
			Need:     needs[v.Need],
			Default:  v.Default,
			Options:  n.options,
			Example:  n.example,
			Generate: n.generate,
			Provider: n.provider,
		}
	}
	return settings
}

func settingsByName() map[string]Setting {
	byName := make(map[string]Setting, len(config.Variables))
	for _, s := range Settings() {
		byName[s.Name] = s
	}
	return byName
}
