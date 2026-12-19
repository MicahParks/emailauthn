//go:build integration

package app_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/app"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func TestCheck(t *testing.T) {
	h := newHarness(t, nil)
	h.workspace()
	_, emptyURL := postgrestest.EmptyAt(t)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	otherKey := secret.Key{ID: "test", Bytes: []byte("another-key-another-key-32bytes!")}

	tests := map[string]struct {
		mutate   func(o *app.CheckOptions)
		problems int
		want     []string
		sent     int
	}{
		"an instance in order": {
			want: []string{
				"ok       configuration: every setting reads, for " + h.server.URL,
				"ok       database: reachable, at schema version 0, this build's",
				`sealed values open; new values are sealed by key "test"`,
				"ok       license: a key for Acme Test, with updates until ",
				"ok       system email: the smtp settings are complete; nothing was sent",
				"no problems",
			},
		},
		"a test email": {
			mutate: func(o *app.CheckOptions) { o.SendTest = "Admin@Example.com" },
			want:   []string{"ok       system email: smtp accepted the test email to admin@example.com"},
			sent:   1,
		},
		"a test email to no address": {
			mutate:   func(o *app.CheckOptions) { o.SendTest = "admin" },
			problems: 1,
			want:     []string{`problem  system email: --send-test "admin" is not an email address`, "1 problem"},
		},
		"a configuration with problems": {
			mutate: func(o *app.CheckOptions) {
				o.ConfigError = &config.Error{Problems: []string{"EMAILAUTHN_ADMINS is not set", "no license is set"}}
				o.Config.Unknown = []string{"EMAILAUTHN_LISTN"}
				o.Config.License = config.License{}
			},
			problems: 2,
			want: []string{
				"problem  EMAILAUTHN_ADMINS is not set",
				"problem  no license is set",
				"warning  EMAILAUTHN_LISTN is not a setting, and is ignored: check its spelling",
				"ok       database: reachable",
				"2 problems",
			},
		},
		"a database that cannot be reached": {
			mutate: func(o *app.CheckOptions) {
				o.Config.Database.URL = "postgres://postgres:password@127.0.0.1:1/emailauthn"
			},
			problems: 1,
			want:     []string{"problem  database: not reachable: "},
		},
		"an empty database": {
			mutate: func(o *app.CheckOptions) { o.Config.Database.URL = emptyURL },
			want:   []string{"ok       database: reachable and empty; the first start loads the schema"},
		},
		"a key the database's values were not sealed by": {
			mutate:   func(o *app.CheckOptions) { o.Config.EncryptionKeys = []secret.Key{{ID: "k2", Bytes: testKey.Bytes}} },
			problems: 1,
			want:     []string{`problem  encryption keys: values are sealed by encryption keys this instance does not hold (`, `by key "test"`},
		},
		"another key under the same ID": {
			mutate:   func(o *app.CheckOptions) { o.Config.EncryptionKeys = []secret.Key{otherKey} },
			problems: 1,
			want:     []string{"problem  encryption keys: ", "does not open", "the key with that ID is not the one that sealed it"},
		},
		"a license key that does not verify": {
			mutate:   func(o *app.CheckOptions) { o.Config.License = config.License{Key: "EMAILAUTHN-1.bm90.cmVhbA"} },
			problems: 1,
			want:     []string{"problem  license: EMAILAUTHN_LICENSE_KEY: the license key is not valid"},
		},
		"a license key whose updates ended": {
			mutate: func(o *app.CheckOptions) {
				o.Config.License = config.License{Key: testLicenseKey(t, "Corp, Inc.", today)}
			},
			problems: 1,
			want:     []string{"problem  license: the key's updates ended on " + today.Format(time.DateOnly)},
		},
		"Free Trial, on its last day": {
			mutate: func(o *app.CheckOptions) {
				o.Config.License = config.License{Free: "free-trial", TrialStart: today.AddDate(0, 0, -30).Format(time.DateOnly)}
				o.Now = func() time.Time { return today.Add(24*time.Hour - time.Second) }
			},
			want: []string{"ok       license: Free Trial, until " + today.Format(time.DateOnly)},
		},
		"Free Trial, ended": {
			mutate: func(o *app.CheckOptions) {
				o.Config.License = config.License{Free: "free-trial", TrialStart: today.AddDate(0, 0, -31).Format(time.DateOnly)}
			},
			problems: 1,
			want:     []string{"problem  license: Free Trial ended on " + today.Format(time.DateOnly)},
		},
		"Community": {
			mutate: func(o *app.CheckOptions) { o.Config.License = config.License{Free: "community"} },
			want:   []string{"ok       license: the Hypoxia Community License"},
		},
		"local mode": {
			mutate: func(o *app.CheckOptions) {
				localMode(o.Config)
				o.Config.EncryptionKeys = []secret.Key{testKey}
			},
			want: []string{
				"ok       configuration: local mode at " + h.server.URL + ", with owner@example.com as instance admin",
				"ok       license: none chosen, which local mode allows",
				"ok       system email: local mode writes every email to the log and sends none",
			},
		},
		"a test email in local mode": {
			mutate: func(o *app.CheckOptions) {
				localMode(o.Config)
				o.Config.EncryptionKeys = []secret.Key{testKey}
				o.SendTest = "admin@example.com"
			},
			problems: 1,
			want:     []string{"problem  system email: --send-test sends nothing in local mode"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := *h.cfg
			cfg.SystemEmail = mail.Config{Kind: mail.SMTP, FromAddress: "auth@example.com", SMTP: mail.SMTPConfig{Host: "smtp.example.com", Port: 587}}
			sender := &outbox{}
			options := app.CheckOptions{Config: &cfg, SystemSender: sender, LicensePublicKey: licensePublic, Released: today}
			if test.mutate != nil {
				test.mutate(&options)
			}
			report := app.Check(h.ctx, options)
			var out bytes.Buffer
			if err := report.Write(&out); err != nil {
				t.Fatal(err)
			}
			if report.Problems() != test.problems {
				t.Fatalf("got %d problems, want %d:\n%s", report.Problems(), test.problems, out.String())
			}
			for _, want := range test.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("the report lacks %q:\n%s", want, out.String())
				}
			}
			if got := len(sender.to("admin@example.com")); got != test.sent {
				t.Fatalf("sent %d test emails, want %d", got, test.sent)
			}
		})
	}
}
