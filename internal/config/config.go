package config

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	prefix        = "EMAILAUTHN_"
	FileSuffix    = "_FILE"
	ImageVariable = "EMAILAUTHN_IMAGE"
	LocalMode     = "local"
	LocalKeyID    = "local"
	LocalAdmin    = "admin@example.com"
)

type Config struct {
	Local          bool
	PublicURL      string
	Admins         []string
	Database       Database
	EncryptionKeys []secret.Key
	License        License
	SystemEmail    mail.Config
	Captcha        Captcha
	ClientIPHeader string
	MetricsToken   string
	BootstrapToken []byte
	MCP            MCP
	AdminMFA       string
	AdminPassword  bool
	Social         Social
	SecurityEvents SecurityEvents
	Listen         string
	Log            Log
	ShutdownGrace  time.Duration

	values map[string]string

	Unknown []string
}

type Log struct {
	Level  slog.Level
	Format string
}

type Database struct {
	URL      string
	MaxConns int
}

type Captcha struct {
	Provider string
	SiteKey  string
	Secret   string
}

type MCP struct {
	Enabled             bool
	AllowPrivateClients bool
}

type Social struct {
	AllowPrivateIssuers bool
}

type SecurityEvents struct {
	WebhookURL    string
	WebhookSecret string
	Stdout        bool
	RetentionDays int
}

type License struct {
	Key        string
	Free       string
	TrialStart string
}

func (l License) Choice() (license.Choice, error) {
	return license.ParseChoice(l.Key, l.Free, l.TrialStart)
}

func (c *Config) APIURL() string {
	return c.PublicURL + "/api"
}

func (c *Config) Keyring() (*secret.Keyring, error) {
	return secret.NewKeyring(c.EncryptionKeys)
}

func (c *Config) Fingerprints(keys *secret.Keyring) map[string]string {
	out := make(map[string]string, len(c.values))
	for name, value := range c.values {
		out[name] = base64.RawStdEncoding.EncodeToString(keys.MAC(secret.PurposeInstanceConfig, []byte(name), []byte(value)))
	}
	return out
}

func (c *Config) Unchanged(keys *secret.Keyring, name, fingerprint string) bool {
	value, set := c.values[name]
	tagged, err := base64.RawStdEncoding.DecodeString(fingerprint)
	return set && err == nil && keys.VerifyMAC(secret.PurposeInstanceConfig, tagged, []byte(name), []byte(value))
}

func LocalKey() secret.Key {
	sum := sha256.Sum256([]byte("emailauthn local mode: this key is public and protects nothing"))
	return secret.Key{ID: LocalKeyID, Bytes: sum[:]}
}

type Error struct {
	Problems []string
	None     bool
}

func (e *Error) Error() string {
	setup := SetupCommand()
	if e.None {
		var missing []string
		for _, v := range Variables {
			if v.Need != Optional {
				missing = append(missing, v.Name)
			}
		}
		return fmt.Sprintf("nothing is configured: set %s, a license (%s or %s), and how the dashboard sends its own email (%s), or run `%s` to build them in your browser", strings.Join(missing, ", "), licenseFreeName, licenseKeyName, systemEmailName, setup)
	}
	return fmt.Sprintf("the configuration is not valid: %s. `emailauthn check` lists every problem on its own line, and `%s` builds a valid configuration in your browser", strings.Join(e.Problems, "; "), setup)
}

func SetupCommand() string {
	if image := os.Getenv(ImageVariable); image != "" {
		return "docker run --rm -p 127.0.0.1:8080:8080 " + image + " setup"
	}
	return "emailauthn setup"
}

func ListenAddress() string {
	if address := os.Getenv(listenName); address != "" {
		return address
	}
	return defaultListen
}

func Load() (*Config, error) {
	c, failed := load(os.Environ(), os.ReadFile)
	if failed != nil {
		return c, failed
	}
	return c, nil
}

func Read(environ []string, readFile func(string) ([]byte, error)) (*Config, *Error) {
	return load(environ, readFile)
}

var serviceLink = regexp.MustCompile(`_SERVICE_(HOST|PORT)(_[A-Z0-9_]+)?$|_PORT(_[0-9]+_(TCP|UDP|SCTP)(_(PROTO|PORT|ADDR))?)?$`)

func load(environ []string, readFile func(string) ([]byte, error)) (*Config, *Error) {
	env := map[string]string{}
	for _, pair := range environ {
		name, value, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, prefix) && value != "" {
			env[name] = value
		}
	}
	c := &Config{
		Database:       Database{MaxConns: 20},
		Captcha:        Captcha{Provider: string(captcha.None)},
		AdminMFA:       "optional",
		SecurityEvents: SecurityEvents{RetentionDays: 365},
		Listen:         defaultListen,
		Log:            Log{Level: slog.LevelInfo, Format: "json"},
		ShutdownGrace:  20 * time.Second,
		values:         map[string]string{},
	}
	failed := &Error{None: true}
	problem := func(format string, args ...any) {
		failed.Problems = append(failed.Problems, fmt.Sprintf(format, args...))
	}
	invalid := map[string]bool{}
	local := env[modeName] == LocalMode
	known := map[string]bool{ImageVariable: true}
	for _, v := range Variables {
		known[v.Name] = true
		value, set := env[v.Name]
		if v.Secret {
			file := v.Name + FileSuffix
			known[file] = true
			if path, named := env[file]; named {
				failed.None = false
				if set {
					problem("%s and %s are both set; set one of them", v.Name, file)
					continue
				}
				raw, err := readFile(path)
				if err != nil {
					problem("%s: %v", file, err)
					continue
				}
				value, set = strings.TrimRight(string(raw), "\r\n"), true
				if value == "" {
					problem("%s names %s, which is empty", file, path)
					continue
				}
			}
		}
		switch {
		case set:
			failed.None = false
			if value != v.Default {
				c.values[v.Name] = value
			}
			if err := v.set(c, value); err != nil {
				problem("%s: %v", v.Name, err)
				invalid[v.Name] = true
			}
		case v.Need == Optional || (v.Need == RequiredOutsideLocalMode && local):
		case v.Secret:
			problem("%s is not set (or %s%s, a file that holds it)", v.Name, v.Name, FileSuffix)
		default:
			problem("%s is not set", v.Name)
		}
	}
	for name := range env {
		if !known[name] && !serviceLink.MatchString(name) {
			c.Unknown = append(c.Unknown, name)
		}
	}
	slices.Sort(c.Unknown)

	if c.Local && c.PublicURL != "" && !localhost(c.PublicURL) {
		problem("%s=%s needs a localhost %s, and it is %s: local mode logs every email and sends none; leave %s unset for an instance that sends", modeName, LocalMode, publicURLName, c.PublicURL, modeName)
	}
	if _, err := c.License.Choice(); err != nil {
		problem("%v", err)
	} else if c.License.Free == "" && c.License.Key == "" && !c.Local {
		problem("no license is set: set %s to %s or %s, or %s to a license key", licenseFreeName, license.Community, license.FreeTrial, licenseKeyName)
	}
	if c.SystemEmail.Kind != "" {
		problems, _ := errors.AsType[mail.Problems](c.SystemEmail.ValidateSystem())
		for _, p := range problems {
			if name := systemEmailVariable(p.Field); !invalid[name] {
				problem("%s: %s", name, p.Text)
			}
		}
	} else if !c.Local {
		problem("%s is not set: it names how the dashboard sends its own email (smtp, resend, ses, mailgun, sendgrid, or postmark); to try EmailAuthn with no email provider, set %s=%s on a localhost %s", systemEmailName, modeName, LocalMode, publicURLName)
	}
	if c.Captcha.Provider != string(captcha.None) && (c.Captcha.SiteKey == "" || c.Captcha.Secret == "") {
		problem("%s=%s needs EMAILAUTHN_CAPTCHA_SITE_KEY and EMAILAUTHN_CAPTCHA_SECRET", captchaName, c.Captcha.Provider)
	}
	switch {
	case c.SecurityEvents.WebhookURL != "" && c.SecurityEvents.WebhookSecret == "":
		problem("%s needs %s (or %s%s), the secret that signs each delivery", securityWebhookURLName, securityWebhookSecretName, securityWebhookSecretName, FileSuffix)
	case c.SecurityEvents.WebhookURL == "" && c.SecurityEvents.WebhookSecret != "":
		problem("%s is set without %s; set both, or neither", securityWebhookSecretName, securityWebhookURLName)
	}
	if len(failed.Problems) > 0 {
		return c, failed
	}
	if c.Local {
		if len(c.EncryptionKeys) == 0 {
			c.EncryptionKeys = []secret.Key{LocalKey()}
		}
		if len(c.Admins) == 0 {
			c.Admins = []string{LocalAdmin}
		}
	}
	return c, nil
}

func systemEmailVariable(field string) string {
	return systemEmailPrefix + strings.ToUpper(strings.ReplaceAll(field, ".", "_"))
}

func localhost(publicURL string) bool {
	u, err := url.Parse(publicURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
