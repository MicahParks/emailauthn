package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	testKey      = "q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA="
	otherTestKey = "Zm9yLXRlc3RzLW9ubHktbm90LWEtcmVhbC1rZXktMDE="
)

func production(extra ...string) []string {
	return append([]string{
		"EMAILAUTHN_PUBLIC_URL=https://auth.example.com",
		"EMAILAUTHN_ADMINS=owner@example.com",
		"EMAILAUTHN_DATABASE_URL=postgres://localhost/emailauthn",
		"EMAILAUTHN_ENCRYPTION_KEYS=" + testKey,
		"EMAILAUTHN_LICENSE_FREE=community",
		"EMAILAUTHN_SYSTEM_EMAIL_KIND=resend",
		"EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com",
		"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY=re_test",
	}, extra...)
}

func local(extra ...string) []string {
	return append([]string{
		"EMAILAUTHN_MODE=local",
		"EMAILAUTHN_PUBLIC_URL=http://localhost:8080",
		"EMAILAUTHN_DATABASE_URL=postgres://localhost/emailauthn",
	}, extra...)
}

func without(environ []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		return slices.Contains(names, name)
	})
}

func files(contents map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		content, ok := contents[path]
		if !ok {
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
		}
		return []byte(content), nil
	}
}

func TestLoad(t *testing.T) {
	tests := map[string]struct {
		environ []string
		files   map[string]string
		check   func(t *testing.T, c *Config)
	}{
		"the least an instance needs": {
			environ: production(),
			check: func(t *testing.T, c *Config) {
				want := Config{
					PublicURL:      "https://auth.example.com",
					Admins:         []string{"owner@example.com"},
					Database:       Database{URL: "postgres://localhost/emailauthn", MaxConns: 20},
					EncryptionKeys: c.EncryptionKeys,
					License:        License{Free: "community"},
					SystemEmail:    mail.Config{Kind: mail.Resend, FromAddress: "auth@example.com", Resend: mail.ResendConfig{APIKey: "re_test"}},
					Captcha:        Captcha{Provider: "none"},
					AdminMFA:       "optional",
					SecurityEvents: SecurityEvents{RetentionDays: 365},
					Listen:         ":8080",
					Log:            Log{Level: slog.LevelInfo, Format: "json"},
					ShutdownGrace:  20 * time.Second,
				}
				if got, want := describe(c), describe(&want); got != want {
					t.Fatalf("got\n%s\nwant\n%s", got, want)
				}
				if len(c.EncryptionKeys) != 1 || c.EncryptionKeys[0].ID != "35939753" || len(c.EncryptionKeys[0].Bytes) != 32 {
					t.Fatalf("got keys %v, want one 32-byte key with the ID derived from it", ids(c.EncryptionKeys))
				}
			},
		},
		"every optional setting": {
			environ: production(
				"EMAILAUTHN_PUBLIC_URL=https://auth.example.com/",
				"EMAILAUTHN_ADMINS= Owner@Example.com ,second@example.com,owner@example.com,",
				"EMAILAUTHN_ENCRYPTION_KEYS=k2:"+otherTestKey+", k1:"+testKey,
				"EMAILAUTHN_LICENSE_FREE=free-trial",
				"EMAILAUTHN_LICENSE_TRIAL_START=2026-12-01",
				"EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp",
				"EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com",
				"EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587",
				"EMAILAUTHN_CAPTCHA_PROVIDER=turnstile",
				"EMAILAUTHN_CAPTCHA_SITE_KEY=site",
				"EMAILAUTHN_CAPTCHA_SECRET=secret",
				"EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For",
				"EMAILAUTHN_METRICS_TOKEN=metrics",
				"EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08",
				"EMAILAUTHN_MCP_ENABLED=true",
				"EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS=1",
				"EMAILAUTHN_ADMIN_MFA=required",
				"EMAILAUTHN_ADMIN_PASSWORD=true",
				"EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true",
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL=https://siem.example.com/hook",
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET=0123456789abcdef0123456789abcdef",
				"EMAILAUTHN_SECURITY_EVENTS_STDOUT=true",
				"EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS=90",
				"EMAILAUTHN_LISTEN=127.0.0.1:9000",
				"EMAILAUTHN_LOG_LEVEL=debug",
				"EMAILAUTHN_LOG_FORMAT=text",
				"EMAILAUTHN_DATABASE_MAX_CONNS=5",
				"EMAILAUTHN_SHUTDOWN_GRACE=45s",
			),
			check: func(t *testing.T, c *Config) {
				if c.PublicURL != "https://auth.example.com" || c.APIURL() != "https://auth.example.com/api" {
					t.Fatalf("got public URL %q, want the trailing slash dropped", c.PublicURL)
				}
				if !slices.Equal(c.Admins, []string{"owner@example.com", "second@example.com"}) {
					t.Fatalf("got admins %v, want each address once, lowercased", c.Admins)
				}
				if !slices.Equal(ids(c.EncryptionKeys), []string{"k2", "k1"}) {
					t.Fatalf("got keys %v, want k2 then k1", ids(c.EncryptionKeys))
				}
				if c.SystemEmail.SMTP.Port != 587 || c.SystemEmail.SMTP.Security != mail.SMTPStartTLS {
					t.Fatalf("got SMTP %+v, want port 587 and STARTTLS", c.SystemEmail.SMTP)
				}
				if !c.MCP.Enabled || !c.MCP.AllowPrivateClients || c.Captcha.Secret != "secret" || c.MetricsToken != "metrics" || c.ClientIPHeader != "X-Forwarded-For" || hex.EncodeToString(c.BootstrapToken) != "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" {
					t.Fatalf("an optional setting was not read: %+v", c)
				}
				want := SecurityEvents{WebhookURL: "https://siem.example.com/hook", WebhookSecret: "0123456789abcdef0123456789abcdef", Stdout: true, RetentionDays: 90}
				if c.AdminMFA != "required" || !c.AdminPassword || !c.Social.AllowPrivateIssuers || c.SecurityEvents != want {
					t.Fatalf("an optional setting was not read: %+v", c)
				}
				if c.Listen != "127.0.0.1:9000" || c.Log.Level != slog.LevelDebug || c.Log.Format != "text" || c.Database.MaxConns != 5 || c.ShutdownGrace != 45*time.Second {
					t.Fatalf("an optional setting was not read: %+v", c)
				}
			},
		},
		"local mode needs only where it is and its database": {
			environ: local(),
			check: func(t *testing.T, c *Config) {
				if !c.Local || !slices.Equal(c.Admins, []string{LocalAdmin}) {
					t.Fatalf("got local %v and admins %v, want local mode's own admin", c.Local, c.Admins)
				}
				if !slices.Equal(ids(c.EncryptionKeys), []string{LocalKeyID}) {
					t.Fatalf("got keys %v, want local mode's own key", ids(c.EncryptionKeys))
				}
				if c.License != (License{}) || c.SystemEmail.Kind != "" {
					t.Fatalf("got license %+v and system email %q, want neither", c.License, c.SystemEmail.Kind)
				}
			},
		},
		"local mode keeps what is set": {
			environ: local("EMAILAUTHN_PUBLIC_URL=http://127.0.0.1:18080", "EMAILAUTHN_ADMINS=me@example.com", "EMAILAUTHN_ENCRYPTION_KEYS="+testKey, "EMAILAUTHN_LICENSE_FREE=community"),
			check: func(t *testing.T, c *Config) {
				if !slices.Equal(c.Admins, []string{"me@example.com"}) || !slices.Equal(ids(c.EncryptionKeys), []string{"35939753"}) || c.License.Free != "community" {
					t.Fatalf("got admins %v, keys %v, license %+v", c.Admins, ids(c.EncryptionKeys), c.License)
				}
			},
		},
		"an empty variable is unset": {
			environ: production("EMAILAUTHN_MODE=", "EMAILAUTHN_LISTEN=", "EMAILAUTHN_LICENSE_KEY=", "EMAILAUTHN_LICENSE_KEY_FILE="),
			check: func(t *testing.T, c *Config) {
				if c.Local || c.Listen != ":8080" {
					t.Fatalf("got local %v and listen %q, want the defaults", c.Local, c.Listen)
				}
			},
		},
		"a secret from a file": {
			environ: append(without(production(), "EMAILAUTHN_DATABASE_URL", "EMAILAUTHN_ENCRYPTION_KEYS", "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY"),
				"EMAILAUTHN_DATABASE_URL_FILE=/run/secrets/database",
				"EMAILAUTHN_ENCRYPTION_KEYS_FILE=/run/secrets/keys",
				"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY_FILE=/run/secrets/resend",
			),
			files: map[string]string{
				"/run/secrets/database": "postgres://db/emailauthn\n",
				"/run/secrets/keys":     "k2:" + otherTestKey + "," + testKey + "\r\n",
				"/run/secrets/resend":   "re_file",
			},
			check: func(t *testing.T, c *Config) {
				if c.Database.URL != "postgres://db/emailauthn" || c.SystemEmail.Resend.APIKey != "re_file" {
					t.Fatalf("got database %q and API key %q, want the files' contents without the newline", c.Database.URL, c.SystemEmail.Resend.APIKey)
				}
				if !slices.Equal(ids(c.EncryptionKeys), []string{"k2", "35939753"}) {
					t.Fatalf("got keys %v, want the same syntax as the variable", ids(c.EncryptionKeys))
				}
			},
		},
		"the security event webhook from files": {
			environ: production(
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE=/run/secrets/siem-url",
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET_FILE=/run/secrets/siem-secret",
			),
			files: map[string]string{
				"/run/secrets/siem-url":    "https://siem.example.com/hook?token=abc\n",
				"/run/secrets/siem-secret": "0123456789abcdef0123456789abcdef\n",
			},
			check: func(t *testing.T, c *Config) {
				if c.SecurityEvents.WebhookURL != "https://siem.example.com/hook?token=abc" || c.SecurityEvents.WebhookSecret != "0123456789abcdef0123456789abcdef" {
					t.Fatalf("got %+v, want both read from their files", c.SecurityEvents)
				}
			},
		},
		"URL-safe and unpadded keys": {
			environ: production("EMAILAUTHN_ENCRYPTION_KEYS=" + strings.NewReplacer("+", "-", "/", "_", "=", "").Replace("+/+/EjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=")),
			check: func(t *testing.T, c *Config) {
				if len(c.EncryptionKeys) != 1 || len(c.EncryptionKeys[0].Bytes) != 32 {
					t.Fatalf("got keys %v, want one", ids(c.EncryptionKeys))
				}
			},
		},
		"names that are not settings": {
			environ: production(
				"EMAILAUTHN_IMAGE=micahparks/emailauthn",
				"EMAILAUTHN_SERVICE_HOST=10.0.0.1",
				"EMAILAUTHN_SERVICE_PORT=8080",
				"EMAILAUTHN_SERVICE_PORT_HTTP=8080",
				"EMAILAUTHN_PORT=tcp://10.0.0.1:8080",
				"EMAILAUTHN_PORT_8080_TCP=tcp://10.0.0.1:8080",
				"EMAILAUTHN_PORT_8080_TCP_ADDR=10.0.0.1",
				"EMAILAUTHN_POSTGRES_SERVICE_HOST=10.0.0.2",
				"EMAILAUTHN_OWNER_EMAIL=owner@example.com",
				"EMAILAUTHN_LISTN=:9000",
				"EMAILAUTHN_LISTEN_FILE=/run/secrets/listen",
				"OTHER=1",
			),
			check: func(t *testing.T, c *Config) {
				if want := []string{"EMAILAUTHN_LISTEN_FILE", "EMAILAUTHN_LISTN", "EMAILAUTHN_OWNER_EMAIL"}; !slices.Equal(c.Unknown, want) {
					t.Fatalf("got unknown %v, want %v", c.Unknown, want)
				}
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			c, failed := load(test.environ, files(test.files))
			if failed != nil {
				t.Fatalf("load: %v", failed.Problems)
			}
			if _, err := c.Keyring(); err != nil {
				t.Fatalf("keyring: %v", err)
			}
			test.check(t, c)
		})
	}
}

func TestLoadProblems(t *testing.T) {
	tests := map[string]struct {
		environ []string
		files   map[string]string
		none    bool
		want    []string
	}{
		"nothing set": {
			environ: []string{"PATH=/bin", "EMAILAUTHN_IMAGE=micahparks/emailauthn", "EMAILAUTHN_SERVICE_HOST=10.0.0.1", "EMAILAUTHN_LISTN=:1"},
			none:    true,
			want: []string{
				"EMAILAUTHN_PUBLIC_URL is not set",
				"EMAILAUTHN_ADMINS is not set",
				"EMAILAUTHN_DATABASE_URL is not set (or EMAILAUTHN_DATABASE_URL_FILE",
				"EMAILAUTHN_ENCRYPTION_KEYS is not set (or EMAILAUTHN_ENCRYPTION_KEYS_FILE",
				"no license is set",
				"EMAILAUTHN_SYSTEM_EMAIL_KIND is not set",
			},
		},
		"every problem is reported at once": {
			environ: []string{
				"EMAILAUTHN_PUBLIC_URL=auth.example.com",
				"EMAILAUTHN_ADMINS=owner",
				"EMAILAUTHN_ENCRYPTION_KEYS=short",
				"EMAILAUTHN_LICENSE_FREE=gratis",
				"EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp",
				"EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com",
				"EMAILAUTHN_MCP_ENABLED=yes",
				"EMAILAUTHN_LOG_LEVEL=loud",
				"EMAILAUTHN_LOG_FORMAT=xml",
				"EMAILAUTHN_DATABASE_MAX_CONNS=0",
				"EMAILAUTHN_SHUTDOWN_GRACE=soon",
				"EMAILAUTHN_LISTEN=8080",
				"EMAILAUTHN_CAPTCHA_PROVIDER=turnstile",
			},
			want: []string{
				`EMAILAUTHN_PUBLIC_URL: "auth.example.com" is not a URL`,
				`EMAILAUTHN_ADMINS: "owner" is not an email address`,
				"EMAILAUTHN_DATABASE_URL is not set",
				"EMAILAUTHN_ENCRYPTION_KEYS: key 1 is not 32 bytes of base64",
				`EMAILAUTHN_MCP_ENABLED: "yes" is not true or false`,
				`EMAILAUTHN_LISTEN: "8080" is not an address`,
				`EMAILAUTHN_LOG_LEVEL: "loud" is not debug, info, warn, or error`,
				`EMAILAUTHN_LOG_FORMAT: "xml" is not one of json, text`,
				`EMAILAUTHN_DATABASE_MAX_CONNS: "0" is not a whole number from 1 to 10000`,
				`EMAILAUTHN_SHUTDOWN_GRACE: "soon" is not a duration`,
				`EMAILAUTHN_LICENSE_FREE: "gratis" is not community or free-trial`,
				"EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST: SMTP host is required",
				"EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT: SMTP port is required",
				"EMAILAUTHN_CAPTCHA_PROVIDER=turnstile needs EMAILAUTHN_CAPTCHA_SITE_KEY and EMAILAUTHN_CAPTCHA_SECRET",
			},
		},
		"a security event webhook without its secret": {
			environ: production("EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL=https://siem.example.com/hook"),
			want:    []string{"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL needs EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET"},
		},
		"a security event secret without its webhook": {
			environ: production("EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET=0123456789abcdef0123456789abcdef"),
			want:    []string{"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET is set without EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL"},
		},
		"security event settings out of range": {
			environ: production(
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL=siem.example.com",
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET=short",
				"EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS=7",
				"EMAILAUTHN_ADMIN_MFA=always",
			),
			want: []string{
				`EMAILAUTHN_ADMIN_MFA: "always" is not one of off, optional, required`,
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL: is not an http or https URL with a host and no user info",
				"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET: is 5 characters; it needs at least 32",
				`EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS: "7" is not a whole number from 30 to 36500`,
			},
		},
		"a secret set both ways": {
			environ: production("EMAILAUTHN_DATABASE_URL_FILE=/run/secrets/database"),
			files:   map[string]string{"/run/secrets/database": "postgres://db/emailauthn"},
			want:    []string{"EMAILAUTHN_DATABASE_URL and EMAILAUTHN_DATABASE_URL_FILE are both set"},
		},
		"a secret file that is missing": {
			environ: append(without(production(), "EMAILAUTHN_DATABASE_URL"), "EMAILAUTHN_DATABASE_URL_FILE=/run/secrets/database"),
			want:    []string{"EMAILAUTHN_DATABASE_URL_FILE: open /run/secrets/database: file does not exist"},
		},
		"a secret file that is empty": {
			environ: append(without(production(), "EMAILAUTHN_DATABASE_URL"), "EMAILAUTHN_DATABASE_URL_FILE=/run/secrets/database"),
			files:   map[string]string{"/run/secrets/database": "\n"},
			want:    []string{"EMAILAUTHN_DATABASE_URL_FILE names /run/secrets/database, which is empty"},
		},
		"local mode on a public URL": {
			environ: local("EMAILAUTHN_PUBLIC_URL=https://auth.example.com"),
			want:    []string{"EMAILAUTHN_MODE=local needs a localhost EMAILAUTHN_PUBLIC_URL, and it is https://auth.example.com"},
		},
		"a mode that is not local": {
			environ: production("EMAILAUTHN_MODE=production"),
			want:    []string{`EMAILAUTHN_MODE: "production" is not local`},
		},
		"a public URL with a path": {
			environ: production("EMAILAUTHN_PUBLIC_URL=https://example.com/auth"),
			want:    []string{`EMAILAUTHN_PUBLIC_URL: "https://example.com/auth" is not a URL of only a scheme and a host`},
		},
		"local mode's key ID": {
			environ: production("EMAILAUTHN_ENCRYPTION_KEYS=local:" + testKey),
			want:    []string{`EMAILAUTHN_ENCRYPTION_KEYS: the key ID "local" is local mode's own`},
		},
		"one key twice": {
			environ: production("EMAILAUTHN_ENCRYPTION_KEYS=" + testKey + "," + testKey),
			want:    []string{"EMAILAUTHN_ENCRYPTION_KEYS: "},
		},
		"a key that is not base64": {
			environ: production("EMAILAUTHN_ENCRYPTION_KEYS=k1:not base64 at all"),
			want:    []string{`EMAILAUTHN_ENCRYPTION_KEYS: key "k1" is not 32 bytes of base64`},
		},
		"a bootstrap token that is not a SHA-256": {
			environ: production("EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=ea_bt_notahash"),
			want:    []string{"EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256: is not a SHA-256 in hex"},
		},
		"a free trial with no start": {
			environ: production("EMAILAUTHN_LICENSE_FREE=free-trial"),
			want:    []string{"EMAILAUTHN_LICENSE_TRIAL_START is not set"},
		},
		"no license outside local mode": {
			environ: without(production(), "EMAILAUTHN_LICENSE_FREE"),
			want:    []string{"no license is set: set EMAILAUTHN_LICENSE_FREE to community or free-trial, or EMAILAUTHN_LICENSE_KEY to a license key"},
		},
		"no system email outside local mode": {
			environ: without(production(), "EMAILAUTHN_SYSTEM_EMAIL_KIND"),
			want:    []string{"EMAILAUTHN_SYSTEM_EMAIL_KIND is not set: it names how the dashboard sends its own email"},
		},
		"a system email provider missing its settings": {
			environ: without(production(), "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY"),
			want:    []string{"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY: Resend API key is required"},
		},
		"every system email problem on its own setting": {
			environ: production("EMAILAUTHN_SYSTEM_EMAIL_KIND=mailgun", "EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO=nope", "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION=ap"),
			want: []string{
				`EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO: reply-to "nope" is not an email address`,
				"EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY: Mailgun API key is required",
				"EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN: Mailgun domain is required",
				`EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION: Mailgun region "ap" must be us or eu`,
			},
		},
		"a system email setting that does not read": {
			environ: production("EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=99999"),
			want:    []string{`EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT: "99999" is not a whole number from 1 to 65535`},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			c, failed := load(test.environ, files(test.files))
			if failed == nil || c == nil {
				t.Fatalf("got %v and %v, want what was read and its problems", c, failed)
			}
			if failed.None != test.none {
				t.Fatalf("got none %v, want %v", failed.None, test.none)
			}
			if len(failed.Problems) != len(test.want) {
				t.Fatalf("got %d problems, want %d:\n%s", len(failed.Problems), len(test.want), strings.Join(failed.Problems, "\n"))
			}
			if message := failed.Error(); strings.Contains(message, "\n") || !strings.Contains(message, "emailauthn setup") {
				t.Fatalf("got %q, want one line that names the setup command", message)
			}
			for i, want := range test.want {
				if !strings.HasPrefix(failed.Problems[i], want) {
					t.Errorf("problem %d: got %q, want it to start %q", i, failed.Problems[i], want)
				}
			}
		})
	}
}

func TestVariables(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range Variables {
		if seen[v.Name] {
			t.Errorf("%s is listed twice", v.Name)
		}
		seen[v.Name] = true
		if !strings.HasPrefix(v.Name, prefix) || strings.HasSuffix(v.Name, FileSuffix) || v.Name == ImageVariable {
			t.Errorf("%s is not a name a setting may have", v.Name)
		}
		if v.set == nil {
			t.Errorf("%s sets nothing", v.Name)
		}
		if v.Default == "" {
			continue
		}
		if v.Need != Optional {
			t.Errorf("%s is required and has a default", v.Name)
		}
		defaults, failed := load(production(), files(nil))
		if failed != nil {
			t.Fatalf("load: %v", failed.Problems)
		}
		set, failed := load(production(v.Name+"="+v.Default), files(nil))
		if failed != nil {
			t.Fatalf("%s=%s: %v", v.Name, v.Default, failed.Problems)
		}
		if got, want := describe(set), describe(defaults); got != want && !strings.HasPrefix(v.Name, systemEmailPrefix) {
			t.Errorf("%s: its default %q is not what an unset variable gives:\n%s\n%s", v.Name, v.Default, got, want)
		}
	}
}

func ids(keys []secret.Key) []string {
	out := make([]string, len(keys))
	for i, key := range keys {
		out[i] = key.ID
	}
	return out
}

func describe(c *Config) string {
	clone := *c
	clone.EncryptionKeys, clone.values = nil, nil
	return strings.Join(ids(c.EncryptionKeys), ",") + " " + strings.ReplaceAll(strings.TrimSpace(strings.Join(strings.Fields(stringify(clone)), " ")), "\n", " ")
}

func stringify(c Config) string {
	return fmt.Sprintf("%+v", c)
}

func TestFingerprints(t *testing.T) {
	keys, err := secret.NewKeyring([]secret.Key{LocalKey()})
	if err != nil {
		t.Fatal(err)
	}
	before, failed := load(production("EMAILAUTHN_LOG_LEVEL=debug"), files(nil))
	if failed != nil {
		t.Fatal(failed.Problems)
	}
	fingerprints := before.Fingerprints(keys)
	tests := map[string]struct {
		environ   []string
		unchanged []string
		changed   []string
	}{
		"the same settings":          {environ: production("EMAILAUTHN_LOG_LEVEL=debug"), unchanged: []string{"EMAILAUTHN_LOG_LEVEL", "EMAILAUTHN_DATABASE_URL"}},
		"a changed value":            {environ: production("EMAILAUTHN_LOG_LEVEL=warn"), unchanged: []string{"EMAILAUTHN_DATABASE_URL"}, changed: []string{"EMAILAUTHN_LOG_LEVEL"}},
		"a value now unset":          {environ: production(), changed: []string{"EMAILAUTHN_LOG_LEVEL"}},
		"a value set to its default": {environ: production("EMAILAUTHN_ADMIN_MFA=optional"), changed: []string{"EMAILAUTHN_LOG_LEVEL"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			after, failed := load(tc.environ, files(nil))
			if failed != nil {
				t.Fatal(failed.Problems)
			}
			for _, v := range tc.unchanged {
				if !after.Unchanged(keys, v, fingerprints[v]) {
					t.Errorf("%s reads as changed", v)
				}
			}
			for _, v := range tc.changed {
				if after.Unchanged(keys, v, fingerprints[v]) {
					t.Errorf("%s reads as unchanged", v)
				}
			}
			if _, recorded := after.Fingerprints(keys)["EMAILAUTHN_ADMIN_MFA"]; recorded {
				t.Error("a variable at its default is fingerprinted")
			}
		})
	}
	for name, fingerprint := range fingerprints {
		if strings.Contains(fingerprint, "postgres") || strings.Contains(fingerprint, "re_test") {
			t.Fatalf("the fingerprint of %s holds its value", name)
		}
	}
}

func TestSystemEmailProblemsNameAVariable(t *testing.T) {
	tests := map[string]struct {
		cfg mail.Config
	}{
		"no kind":    {cfg: mail.Config{ReplyTo: "nope"}},
		"smtp":       {cfg: mail.Config{Kind: mail.SMTP, SMTP: mail.SMTPConfig{Port: -1, Security: "ssl"}}},
		"resend":     {cfg: mail.Config{Kind: mail.Resend}},
		"ses":        {cfg: mail.Config{Kind: mail.SES, SES: mail.SESConfig{AccessKeyID: "AKIA"}}},
		"ses secret": {cfg: mail.Config{Kind: mail.SES, SES: mail.SESConfig{SecretAccessKey: "s"}}},
		"mailgun":    {cfg: mail.Config{Kind: mail.Mailgun, Mailgun: mail.MailgunConfig{Region: "ap"}}},
		"sendgrid":   {cfg: mail.Config{Kind: mail.SendGrid}},
		"postmark":   {cfg: mail.Config{Kind: mail.Postmark}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			problems, ok := errors.AsType[mail.Problems](test.cfg.ValidateSystem())
			if !ok {
				t.Fatal("no problems")
			}
			for _, problem := range problems {
				variable := systemEmailVariable(problem.Field)
				if !slices.ContainsFunc(Variables, func(v Variable) bool { return v.Name == variable }) {
					t.Errorf("%q names %s, which is not a variable", problem.Field, variable)
				}
			}
		})
	}
}
