package config

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/secret"
)

type Need int

const (
	Optional Need = iota
	Required
	RequiredOutsideLocalMode
)

type Variable struct {
	Name    string
	Secret  bool
	Need    Need
	Default string
	set     func(c *Config, value string) error
}

func text(field func(*Config) *string) func(*Config, string) error {
	return func(c *Config, value string) error {
		*field(c) = value
		return nil
	}
}

func oneOf(field func(*Config) *string, allowed ...string) func(*Config, string) error {
	return func(c *Config, value string) error {
		if !slices.Contains(allowed, value) {
			return fmt.Errorf("%q is not one of %s", value, strings.Join(allowed, ", "))
		}
		*field(c) = value
		return nil
	}
}

func boolean(field func(*Config) *bool) func(*Config, string) error {
	return func(c *Config, value string) error {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%q is not true or false", value)
		}
		*field(c) = parsed
		return nil
	}
}

func integer(field func(*Config) *int, least, most int) func(*Config, string) error {
	return func(c *Config, value string) error {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < least || parsed > most {
			return fmt.Errorf("%q is not a whole number from %d to %d", value, least, most)
		}
		*field(c) = parsed
		return nil
	}
}

const (
	securityWebhookURLName    = "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL"
	securityWebhookSecretName = "EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET"
	minWebhookSecret          = 32
)

func setSecurityWebhookURL(c *Config, value string) error {
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return errors.New("is not an http or https URL with a host and no user info")
	}
	c.SecurityEvents.WebhookURL = value
	return nil
}

func setSecurityWebhookSecret(c *Config, value string) error {
	if len(value) < minWebhookSecret {
		return fmt.Errorf("is %d characters; it needs at least %d, such as openssl rand -hex 32 prints", len(value), minWebhookSecret)
	}
	c.SecurityEvents.WebhookSecret = value
	return nil
}

func setBootstrapToken(c *Config, value string) error {
	sum, err := hex.DecodeString(strings.TrimSpace(value))
	if err != nil || len(sum) != sha256.Size {
		return errors.New("is not a SHA-256 in hex, 64 characters, such as `emailauthn token generate` prints")
	}
	c.BootstrapToken = sum
	return nil
}

func setMode(c *Config, value string) error {
	if value != LocalMode {
		return fmt.Errorf("%q is not %s; leave it unset for an instance that sends email", value, LocalMode)
	}
	c.Local = true
	return nil
}

func setPublicURL(c *Config, value string) error {
	trimmed := strings.TrimRight(value, "/")
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("%q is not a URL of only a scheme and a host, such as https://auth.example.com", value)
	}
	c.PublicURL = trimmed
	return nil
}

func setAdmins(c *Config, value string) error {
	var admins []string
	for entry := range strings.SplitSeq(value, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		address, ok := mail.NormalizeAddress(entry)
		if !ok {
			return fmt.Errorf("%q is not an email address; list addresses separated by commas", strings.TrimSpace(entry))
		}
		if !slices.Contains(admins, address) {
			admins = append(admins, address)
		}
	}
	if len(admins) == 0 {
		return errors.New("lists no address")
	}
	c.Admins = admins
	return nil
}

var keyEncodings = []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding}

func setEncryptionKeys(c *Config, value string) error {
	var keys []secret.Key
	position := 0
	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		position++
		id, encoded, named := strings.Cut(entry, ":")
		what := fmt.Sprintf("key %q", strings.TrimSpace(id))
		if !named {
			encoded, what = entry, fmt.Sprintf("key %d", position)
		}
		var raw []byte
		for _, encoding := range keyEncodings {
			if decoded, err := encoding.DecodeString(strings.TrimSpace(encoded)); err == nil {
				raw = decoded
				break
			}
		}
		if len(raw) != 32 {
			return fmt.Errorf("%s is not 32 bytes of base64, such as `openssl rand -base64 32` prints", what)
		}
		key := secret.Key{ID: strings.TrimSpace(id), Bytes: raw}
		if !named {
			key.ID = secret.KeyID(raw)
		}
		if key.ID == LocalKeyID {
			return fmt.Errorf("the key ID %q is local mode's own; name the key something else", LocalKeyID)
		}
		keys = append(keys, key)
	}
	if _, err := secret.NewKeyring(keys); err != nil {
		return err
	}
	c.EncryptionKeys = keys
	return nil
}

func setListen(c *Config, value string) error {
	if _, _, err := net.SplitHostPort(value); err != nil {
		return fmt.Errorf("%q is not an address such as :8080 or 127.0.0.1:8080", value)
	}
	c.Listen = value
	return nil
}

func setLogLevel(c *Config, value string) error {
	if err := c.Log.Level.UnmarshalText([]byte(value)); err != nil {
		return fmt.Errorf("%q is not debug, info, warn, or error", value)
	}
	return nil
}

func setShutdownGrace(c *Config, value string) error {
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < 0 {
		return fmt.Errorf("%q is not a duration such as 30s", value)
	}
	c.ShutdownGrace = parsed
	return nil
}

func setEmailKind(c *Config, value string) error {
	c.SystemEmail.Kind = mail.Kind(value)
	return nil
}

const (
	modeName          = "EMAILAUTHN_MODE"
	adminsName        = "EMAILAUTHN_ADMINS"
	publicURLName     = "EMAILAUTHN_PUBLIC_URL"
	encryptionName    = "EMAILAUTHN_ENCRYPTION_KEYS"
	licenseFreeName   = "EMAILAUTHN_LICENSE_FREE"
	licenseKeyName    = "EMAILAUTHN_LICENSE_KEY"
	systemEmailName   = "EMAILAUTHN_SYSTEM_EMAIL_KIND"
	systemEmailPrefix = "EMAILAUTHN_SYSTEM_EMAIL_"
	captchaName       = "EMAILAUTHN_CAPTCHA_PROVIDER"
	listenName        = "EMAILAUTHN_LISTEN"
	defaultListen     = ":8080"
)

var Variables = []Variable{
	{Name: publicURLName, Need: Required, set: setPublicURL},
	{Name: adminsName, Need: RequiredOutsideLocalMode, set: setAdmins},
	{Name: "EMAILAUTHN_DATABASE_URL", Secret: true, Need: Required, set: text(func(c *Config) *string { return &c.Database.URL })},
	{Name: encryptionName, Secret: true, Need: RequiredOutsideLocalMode, set: setEncryptionKeys},
	{Name: modeName, set: setMode},
	{Name: licenseFreeName, set: text(func(c *Config) *string { return &c.License.Free })},
	{Name: "EMAILAUTHN_LICENSE_TRIAL_START", set: text(func(c *Config) *string { return &c.License.TrialStart })},
	{Name: licenseKeyName, Secret: true, set: text(func(c *Config) *string { return &c.License.Key })},
	{Name: systemEmailName, set: setEmailKind},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS", set: text(func(c *Config) *string { return &c.SystemEmail.FromAddress })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME", set: text(func(c *Config) *string { return &c.SystemEmail.FromName })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO", set: text(func(c *Config) *string { return &c.SystemEmail.ReplyTo })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST", set: text(func(c *Config) *string { return &c.SystemEmail.SMTP.Host })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT", set: integer(func(c *Config) *int { return &c.SystemEmail.SMTP.Port }, 1, 65535)},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME", set: text(func(c *Config) *string { return &c.SystemEmail.SMTP.Username })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.SMTP.Password })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY", Default: mail.SMTPStartTLS, set: text(func(c *Config) *string { return &c.SystemEmail.SMTP.Security })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.Resend.APIKey })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SES_REGION", set: text(func(c *Config) *string { return &c.SystemEmail.SES.Region })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SES_ACCESS_KEY_ID", set: text(func(c *Config) *string { return &c.SystemEmail.SES.AccessKeyID })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.SES.SecretAccessKey })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SES_CONFIGURATION_SET", set: text(func(c *Config) *string { return &c.SystemEmail.SES.ConfigurationSet })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.Mailgun.APIKey })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN", set: text(func(c *Config) *string { return &c.SystemEmail.Mailgun.Domain })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION", Default: "us", set: text(func(c *Config) *string { return &c.SystemEmail.Mailgun.Region })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.SendGrid.APIKey })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN", Secret: true, set: text(func(c *Config) *string { return &c.SystemEmail.Postmark.ServerToken })},
	{Name: "EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_MESSAGE_STREAM", Default: "outbound", set: text(func(c *Config) *string { return &c.SystemEmail.Postmark.MessageStream })},
	{Name: captchaName, Default: string(captcha.None), set: oneOf(func(c *Config) *string { return &c.Captcha.Provider }, string(captcha.None), string(captcha.Turnstile), string(captcha.Recaptcha), string(captcha.Hcaptcha))},
	{Name: "EMAILAUTHN_CAPTCHA_SITE_KEY", set: text(func(c *Config) *string { return &c.Captcha.SiteKey })},
	{Name: "EMAILAUTHN_CAPTCHA_SECRET", Secret: true, set: text(func(c *Config) *string { return &c.Captcha.Secret })},
	{Name: "EMAILAUTHN_CLIENT_IP_HEADER", set: text(func(c *Config) *string { return &c.ClientIPHeader })},
	{Name: "EMAILAUTHN_METRICS_TOKEN", Secret: true, set: text(func(c *Config) *string { return &c.MetricsToken })},
	{Name: "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256", set: setBootstrapToken},
	{Name: "EMAILAUTHN_MCP_ENABLED", Default: "false", set: boolean(func(c *Config) *bool { return &c.MCP.Enabled })},
	{Name: "EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS", Default: "false", set: boolean(func(c *Config) *bool { return &c.MCP.AllowPrivateClients })},
	{Name: "EMAILAUTHN_ADMIN_MFA", Default: "optional", set: oneOf(func(c *Config) *string { return &c.AdminMFA }, "off", "optional", "required")},
	{Name: "EMAILAUTHN_ADMIN_PASSWORD", Default: "false", set: boolean(func(c *Config) *bool { return &c.AdminPassword })},
	{Name: "EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS", Default: "false", set: boolean(func(c *Config) *bool { return &c.Social.AllowPrivateIssuers })},
	{Name: securityWebhookURLName, Secret: true, set: setSecurityWebhookURL},
	{Name: securityWebhookSecretName, Secret: true, set: setSecurityWebhookSecret},
	{Name: "EMAILAUTHN_SECURITY_EVENTS_STDOUT", Default: "false", set: boolean(func(c *Config) *bool { return &c.SecurityEvents.Stdout })},
	{Name: "EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS", Default: "365", set: integer(func(c *Config) *int { return &c.SecurityEvents.RetentionDays }, 30, 36500)},
	{Name: listenName, Default: defaultListen, set: setListen},
	{Name: "EMAILAUTHN_LOG_LEVEL", Default: "info", set: setLogLevel},
	{Name: "EMAILAUTHN_LOG_FORMAT", Default: "json", set: oneOf(func(c *Config) *string { return &c.Log.Format }, "json", "text")},
	{Name: "EMAILAUTHN_DATABASE_MAX_CONNS", Default: "20", set: integer(func(c *Config) *int { return &c.Database.MaxConns }, 1, 10000)},
	{Name: "EMAILAUTHN_SHUTDOWN_GRACE", Default: "20s", set: setShutdownGrace},
}
