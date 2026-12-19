package app

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"html"
	"io"
	"net/http"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/reseal"
)

type Level int

const (
	OK Level = iota
	Warning
	Problem
)

var levelNames = map[Level]string{OK: "ok", Warning: "warning", Problem: "problem"}

type Finding struct {
	Level Level
	Text  string
}

type Report []Finding

func (r *Report) add(level Level, format string, args ...any) {
	*r = append(*r, Finding{Level: level, Text: fmt.Sprintf(format, args...)})
}

func (r Report) Problems() int {
	problems := 0
	for _, finding := range r {
		if finding.Level == Problem {
			problems++
		}
	}
	return problems
}

func (r Report) Write(w io.Writer) error {
	for _, finding := range r {
		if _, err := fmt.Fprintf(w, "%-8s %s\n", levelNames[finding.Level], finding.Text); err != nil {
			return err
		}
	}
	summary := "no problems"
	if problems := r.Problems(); problems == 1 {
		summary = "1 problem"
	} else if problems > 1 {
		summary = fmt.Sprintf("%d problems", problems)
	}
	_, err := fmt.Fprintln(w, summary)
	return err
}

type CheckOptions struct {
	Config      *config.Config
	ConfigError *config.Error
	SendTest    string

	SystemSender     mail.Sender
	HTTPClient       *http.Client
	LicensePublicKey ed25519.PublicKey
	Released         time.Time
	Now              func() time.Time
}

func Check(ctx context.Context, o CheckOptions) Report {
	var report Report
	cfg := o.Config
	if o.ConfigError != nil {
		for _, problem := range o.ConfigError.Problems {
			report.add(Problem, "%s", problem)
		}
	} else if cfg.Local {
		report.add(OK, "configuration: local mode at %s, with %s as instance admin", cfg.PublicURL, cfg.Admins[0])
	} else {
		report.add(OK, "configuration: every setting reads, for %s", cfg.PublicURL)
	}
	for _, name := range cfg.Unknown {
		report.add(Warning, "%s is not a setting, and is ignored: check its spelling", name)
	}
	checkDatabase(ctx, &report, cfg)
	checkLicense(&report, o)
	checkSystemEmail(ctx, &report, o)
	return report
}

func checkDatabase(ctx context.Context, report *Report, cfg *config.Config) {
	if cfg.Database.URL == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, cfg.Database.URL, 2)
	if err == nil {
		defer db.Close()
		err = db.Ping(ctx)
	}
	if err != nil {
		report.add(Problem, "database: not reachable: %v", err)
		return
	}
	schema, err := db.Schema(ctx)
	switch {
	case err != nil:
		report.add(Problem, "database: %v", err)
		return
	case schema.Empty:
		report.add(OK, "database: reachable and empty; the first start loads the schema")
		return
	case schema.Version < schema.Latest:
		report.add(OK, "database: reachable, at schema version %d; the next start migrates it to %d", schema.Version, schema.Latest)
	default:
		report.add(OK, "database: reachable, at schema version %d, this build's", schema.Version)
	}
	keys, err := cfg.Keyring()
	if err != nil {
		return
	}
	if _, err := reseal.Check(ctx, db, keys); err != nil {
		report.add(Problem, "encryption keys: %v", err)
		return
	}
	opened, err := reseal.Verify(ctx, db, keys)
	open := fmt.Sprintf("%d sealed values open", opened)
	if opened == 1 {
		open = "1 sealed value opens"
	}
	switch {
	case err != nil:
		report.add(Problem, "encryption keys: %v: the key with that ID is not the one that sealed it", err)
	case keys.CurrentID() == config.LocalKeyID:
		report.add(OK, "encryption keys: local mode's built-in key, which protects nothing; %s", open)
	default:
		report.add(OK, "encryption keys: %s; new values are sealed by key %q", open, keys.CurrentID())
	}
}

func checkLicense(report *Report, o CheckOptions) {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	licenses, err := openLicense(o.Config, o.LicensePublicKey, o.Released, now)
	if err != nil {
		if _, parseErr := o.Config.License.Choice(); parseErr == nil {
			report.add(Problem, "license: %v", err)
		}
		return
	}
	status := licenses.Status()
	switch status.State {
	case license.Licensed:
		report.add(OK, "license: a key for %s, with updates until %s", status.License.GetLicensee(), status.License.GetUpdateEndTime().AsTime().Format(time.DateOnly))
	case license.CommunityLicensed:
		report.add(OK, "license: the Hypoxia Community License")
	case license.FreeTrialLicensed:
		report.add(OK, "license: Free Trial, until %s", status.TrialEnd.AddDate(0, 0, -1).Format(time.DateOnly))
	case license.FreeTrialEnded:
		report.add(Problem, "license: Free Trial ended on %s: set another license", status.TrialEnd.Format(time.DateOnly))
	case license.UpdatesEnded:
		report.add(Problem, "license: the key's updates ended on %s, before this build was released: renew, or run an earlier version", status.License.GetUpdateEndTime().AsTime().Format(time.DateOnly))
	case license.Revoked:
		report.add(Problem, "license: the key for %s was revoked: set another license", status.License.GetLicensee())
	case license.Unchosen:
		if o.Config.Local {
			report.add(OK, "license: none chosen, which local mode allows")
		}
	}
}

func checkSystemEmail(ctx context.Context, report *Report, o CheckOptions) {
	cfg := o.Config
	if cfg.Local {
		if o.SendTest != "" {
			report.add(Problem, "system email: --send-test sends nothing in local mode, which logs every email instead")
			return
		}
		report.add(OK, "system email: local mode writes every email to the log and sends none")
		return
	}
	settings := cfg.SystemEmail
	if settings.Kind == "" || settings.ValidateSystem() != nil {
		return
	}
	sender := o.SystemSender
	if sender == nil {
		client := o.HTTPClient
		if client == nil {
			client = &http.Client{Timeout: 15 * time.Second}
		}
		var err error
		sender, err = mail.NewSystem(ctx, settings, client)
		if err != nil {
			report.add(Problem, "system email: %v", err)
			return
		}
	}
	if o.SendTest == "" {
		report.add(OK, "system email: the %s settings are complete; nothing was sent (--send-test <address> sends one email)", settings.Kind)
		return
	}
	to, ok := mail.NormalizeAddress(o.SendTest)
	if !ok {
		report.add(Problem, "system email: --send-test %q is not an email address", o.SendTest)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	text := "This is the test email of `emailauthn check --send-test`, sent with the system email settings of the instance at " + cfg.PublicURL + ". Nothing else was sent, and you need do nothing."
	_, err := sender.Send(ctx, mail.Message{
		ID:      uuid.NewV7().String(),
		To:      to,
		Subject: "EmailAuthn test email",
		HTML:    "<p>" + html.EscapeString(text) + "</p>",
		Text:    text,
	})
	if err != nil {
		report.add(Problem, "system email: %s did not accept the test email to %s: %v", settings.Kind, to, err)
		return
	}
	report.add(OK, "system email: %s accepted the test email to %s", settings.Kind, to)
}
