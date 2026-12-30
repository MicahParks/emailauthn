package setup

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/MicahParks/emailauthn"
	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
)

const (
	testURL      = "https://auth.acme.test"
	testDatabase = "postgres://emailauthn:database-secret-71c@db.acme.test:5432/emailauthn"
)

var testNow = time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)

func testService(t *testing.T) (*Service, func(end time.Time) string) {
	t.Helper()
	seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
	signer, err := license.NewSigner(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		t.Fatal(err)
	}
	s := New(Options{
		LicensePublicKey: ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey),
		Released:         testNow.AddDate(0, -1, 0),
		Revoked:          []string{"revoked-license"},
		Now:              func() time.Time { return testNow },
	})
	return s, func(end time.Time) string {
		l := licensev1.License_builder{
			Id:            new("license-" + end.Format(time.DateOnly)),
			Licensee:      new("Acme, Inc."),
			IssueTime:     timestamppb.New(testNow.AddDate(-1, 0, 0)),
			UpdateEndTime: timestamppb.New(end),
		}.Build()
		key, err := signer.Sign(l)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
}

func production(variables map[string]string) map[string]string {
	all := map[string]string{
		publicURL:                                testURL,
		admins:                                   "admin@acme.test, second@acme.test",
		licenseFree:                              "community",
		emailKind:                                "resend",
		fromAddress:                              "auth@acme.test",
		"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY": "re_secret_5d0a",
	}
	for name, value := range variables {
		all[name] = value
	}
	return all
}

func TestSettings(t *testing.T) {
	settings := Settings()
	if len(settings) != len(config.Variables) || len(notes) != len(config.Variables) {
		t.Fatalf("%d settings and %d notes for %d variables", len(settings), len(notes), len(config.Variables))
	}
	base := []string{
		publicURL + "=" + testURL,
		admins + "=admin@acme.test",
		databaseURL + "=" + testDatabase,
		encryptionKeys + "=" + random{}.encryptionKey(),
	}
	for i, setting := range settings {
		v := config.Variables[i]
		if setting.Name != v.Name || setting.Section == "" || setting.Title == "" || setting.Meaning == "" {
			t.Errorf("%s: an incomplete setting: %+v", v.Name, setting)
		}
		if strings.Contains(setting.Meaning, "\n") || len(setting.Meaning) > 240 {
			t.Errorf("%s: the meaning is one line of at most 240 characters", v.Name)
		}
		if len(setting.Options) > 0 && v.Default != "" && !slices.Contains(setting.Options, v.Default) {
			t.Errorf("%s: the default %q is not among %v", v.Name, v.Default, setting.Options)
		}
		for _, option := range setting.Options {
			_, failed := config.Read(append(slices.Clone(base), v.Name+"="+option), nil)
			for _, problem := range failed.Problems {
				if strings.HasPrefix(problem, v.Name+":") {
					t.Errorf("%s: the server refuses the option %q: %s", v.Name, option, problem)
				}
			}
		}
		if setting.Provider != "" && !slices.Contains(settingsByName()[emailKind].Options, setting.Provider) {
			t.Errorf("%s: %q is not a provider", v.Name, setting.Provider)
		}
	}
}

func TestLicenseOptions(t *testing.T) {
	collapse := func(text string) string {
		return strings.Join(strings.Fields(text), " ")
	}
	tests := map[License]struct {
		quotes  []string
		wording []string
	}{
		LicenseCommunity: {
			quotes: []string{
				"fewer than 100 total individuals working as employees and independent contractors",
				"less than 1,000,000 USD (2019) total revenue in the prior tax year",
				"Personal use for research, experiment, and testing for the benefit of public knowledge, personal study, private entertainment, hobby projects, amateur pursuits, or religious observance, without any anticipated commercial application",
				"charitable organization, educational institution, public research organization, public safety or health organization, environmental protection organization, or government institution",
				"Any noncommercial purpose is a permitted purpose",
			},
			wording: []string{"fewer than 100 employees and independent contractors", "less than 1,000,000 USD (2019", "noncommercial purpose", "government institution"},
		},
		LicenseFreeTrial: {
			quotes:  []string{"Use to evaluate whether the software suits a particular application for less than 32 consecutive calendar days"},
			wording: []string{"less than 32 consecutive calendar days", "the 30 days after it"},
		},
		LicenseCommercial: {
			quotes:  []string{"Your license key states the date your updates end. Your license covers every version of the software released before that date, forever."},
			wording: []string{"100 or more employees", "1,000,000 USD (2019", "states the date your updates end", "every version released before that date, forever"},
		},
	}
	options := LicenseOptions()
	if len(options) != len(tests) {
		t.Fatalf("%d license options", len(options))
	}
	s, _ := testService(t)
	for _, option := range options {
		tc := tests[option.License]
		text, err := s.LicenseText(string(option.License))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(text, "# "+option.TextTitle+"\n") {
			t.Errorf("%s: the text is not titled %q", option.License, option.TextTitle)
		}
		for _, quote := range tc.quotes {
			if !strings.Contains(collapse(text), quote) {
				t.Errorf("%s: the text no longer says %q: reword the option from the text", option.License, quote)
			}
		}
		wording := option.Summary + " " + strings.Join(option.Points, " ")
		for _, fragment := range tc.wording {
			if !strings.Contains(wording, fragment) {
				t.Errorf("%s: the option no longer says %q", option.License, fragment)
			}
		}
		if strings.Contains(strings.ToLower(wording), "not for production") {
			t.Errorf("%s: a free license is never called not for production", option.License)
		}
	}
	if _, err := s.LicenseText("mit"); err == nil {
		t.Error("an unknown license has a text")
	}
	entries, err := fs.Glob(emailauthn.Licenses, "LICENSES/*.md")
	if err != nil || len(entries) < len(options) {
		t.Errorf("the embedded license texts: %v, %v", entries, err)
	}
}

func TestVerifyKey(t *testing.T) {
	s, sign := testService(t)
	tests := map[string]struct {
		key   string
		state KeyState
	}{
		"valid":          {key: sign(testNow.AddDate(1, 0, 0)), state: KeyValid},
		"updates ended":  {key: sign(testNow.AddDate(-1, 0, 0)), state: KeyUpdatesEnded},
		"empty":          {key: "", state: KeyInvalid},
		"not a key":      {key: "EMAILAUTHN-1.abc.def", state: KeyInvalid},
		"another signer": {key: strings.Replace(sign(testNow.AddDate(1, 0, 0)), ".", ".A", 1), state: KeyInvalid},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			report, err := s.VerifyKey(tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if report.State != tc.state {
				t.Fatalf("state %q, want %q", report.State, tc.state)
			}
			if (report.License != nil) != (tc.state == KeyValid || tc.state == KeyUpdatesEnded) {
				t.Errorf("the license read back: %v", report.License)
			}
			if tc.state != KeyInvalid && report.License.GetLicensee() != "Acme, Inc." {
				t.Errorf("licensee %q", report.License.GetLicensee())
			}
			if (report.Problem() == "") != (tc.state == KeyValid) {
				t.Errorf("problem %q", report.Problem())
			}
		})
	}
}

func TestValidate(t *testing.T) {
	s, sign := testService(t)
	noResend := map[string]string{resendAPIKey: ""}
	email := func(variables map[string]string) map[string]string {
		all := map[string]string{resendAPIKey: ""}
		for name, value := range variables {
			all[name] = value
		}
		return production(all)
	}
	tests := map[string]struct {
		draft  Draft
		fields []string
		texts  []string
	}{
		"no mode":             {draft: Draft{}, fields: []string{FieldMode}},
		"local":               {draft: Draft{Mode: ModeLocal}},
		"local, a public URL": {draft: Draft{Mode: ModeLocal, Variables: map[string]string{publicURL: testURL}}, fields: []string{modeName}},
		"production, nothing": {
			draft:  Draft{Mode: ModeProduction},
			fields: []string{publicURL, admins, licenseFree, emailKind},
			texts:  []string{"Public URL is required", "Instance admins is required", "choose a provider"},
		},
		"production":            {draft: Draft{Mode: ModeProduction, Variables: production(nil)}},
		"an unknown variable":   {draft: Draft{Mode: ModeLocal, Variables: map[string]string{"EMAILAUTHN_NOPE": "1"}}, fields: []string{"EMAILAUTHN_NOPE"}},
		"the mode variable":     {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{modeName: "local"})}},
		"an unknown path":       {draft: Draft{Mode: ModeProduction, Path: "cloud", Variables: production(nil)}, fields: []string{FieldPath}},
		"an unknown runtime":    {draft: Draft{Mode: ModeProduction, Runtime: "nomad", Variables: production(nil)}, fields: []string{FieldRuntime}},
		"an unknown target":     {draft: Draft{Mode: ModeProduction, Path: PathIaC, Targets: []TargetKind{"nomad"}, Variables: production(nil)}, fields: []string{FieldTargets}},
		"an unknown TLS":        {draft: Draft{Mode: ModeProduction, TLS: "nginx", Variables: production(nil)}, fields: []string{FieldTLS}},
		"an unknown database":   {draft: Draft{Mode: ModeProduction, Database: "mysql", Variables: production(nil)}, fields: []string{FieldDatabase}},
		"systemd, no database":  {draft: Draft{Mode: ModeProduction, Runtime: RuntimeSystemd, Variables: production(nil)}, fields: []string{databaseURL}, texts: []string{"Database URL is required"}},
		"systemd, Compose's":    {draft: Draft{Mode: ModeProduction, Runtime: RuntimeSystemd, Database: DatabaseCompose, Variables: production(nil)}, fields: []string{FieldDatabase}},
		"Compose's and a URL":   {draft: Draft{Mode: ModeProduction, Database: DatabaseCompose, Variables: production(map[string]string{databaseURL: testDatabase})}, fields: []string{databaseURL}},
		"a URL alone":           {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{databaseURL: testDatabase})}},
		"a password with a /":   {draft: Draft{Mode: ModeProduction, PostgresPassword: "a/b", Variables: production(nil)}, fields: []string{FieldPostgresPassword}},
		"Caddy for Helm":        {draft: Draft{Mode: ModeProduction, Path: PathIaC, TLS: TLSCaddy, Targets: []TargetKind{TargetHelm}, Variables: production(nil)}, fields: []string{FieldTLS}},
		"IaC, Compose's, Helm":  {draft: Draft{Mode: ModeProduction, Path: PathIaC, Database: DatabaseCompose, Targets: []TargetKind{TargetCompose, TargetHelm}, Variables: production(nil)}, fields: []string{FieldDatabase}},
		"IaC, secrets pending":  {draft: Draft{Mode: ModeProduction, Path: PathIaC, Variables: production(noResend)}},
		"manual, no API key":    {draft: Draft{Mode: ModeProduction, Variables: production(noResend)}, fields: []string{resendAPIKey}, texts: []string{resendAPIKey + ": Resend API key is required"}},
		"a _FILE in Compose":    {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{encryptionKeys + "_FILE": "/run/secrets/keys"})}},
		"a _FILE under systemd": {draft: Draft{Mode: ModeProduction, Runtime: RuntimeSystemd, Variables: production(map[string]string{databaseURL + "_FILE": "/run/secrets/url"})}, fields: []string{databaseURL + "_FILE"}},
		"a _FILE of no secret":  {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{admins + "_FILE": "/x"})}, fields: []string{admins + "_FILE"}},
		"an invalid option":     {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{"EMAILAUTHN_ADMIN_MFA": "always"})}, fields: []string{"EMAILAUTHN_ADMIN_MFA"}},
		"a webhook, no secret":  {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{webhookURL: "https://siem.acme.test/in"})}},
		"no provider":           {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: ""})}, fields: []string{emailKind}},
		"an unknown provider":   {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{emailKind: "pigeon"})}, fields: []string{emailKind}, texts: []string{emailKind + `: "pigeon" is not a provider: smtp, resend, ses, mailgun, sendgrid, or postmark`}},
		"no from address":       {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{fromAddress: ""})}, fields: []string{fromAddress}},
		"bad addresses": {
			draft:  Draft{Mode: ModeProduction, Variables: production(map[string]string{fromAddress: "not an address", replyTo: "nope"})},
			fields: []string{fromAddress, replyTo},
			texts:  []string{fromAddress + `: from address "not an address" is not an email address`, replyTo + `: reply-to "nope" is not an email address`},
		},
		"Mailgun, nothing more": {
			draft:  Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "mailgun", fromAddress: ""})},
			fields: []string{fromAddress, mailgunAPIKey, mailgunDomain},
			texts:  []string{fromAddress + ": From address is required", mailgunAPIKey + ": Mailgun API key is required", mailgunDomain + ": Mailgun domain is required"},
		},
		"Mailgun on IaC":          {draft: Draft{Mode: ModeProduction, Path: PathIaC, Variables: email(map[string]string{emailKind: "mailgun"})}, fields: []string{mailgunDomain}},
		"Mailgun, another region": {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "mailgun", mailgunAPIKey: "k", mailgunDomain: "mg.acme.test", mailgunRegion: "ap"})}, fields: []string{mailgunRegion}},
		"SMTP, nothing more":      {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "smtp"})}, fields: []string{smtpHost, smtpPort}, texts: []string{smtpHost + ": SMTP host is required", smtpPort + ": SMTP port is required"}},
		"SMTP, a port too high":   {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "smtp", smtpHost: "smtp.acme.test", smtpPort: "99999"})}, fields: []string{smtpPort}},
		"SMTP, another security":  {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "smtp", smtpHost: "smtp.acme.test", smtpPort: "25", smtpSecurity: "ssl"})}, fields: []string{smtpSecurity}},
		"SES, a key ID alone":     {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "ses", sesRegion: "us-east-1", sesAccessKeyID: "AKIA"})}, fields: []string{sesSecretAccessKey}},
		"SES, a secret alone":     {draft: Draft{Mode: ModeProduction, Variables: email(map[string]string{emailKind: "ses", sesSecretAccessKey: "s"})}, fields: []string{sesRegion, sesAccessKeyID}},
		"SES on IaC, a key ID":    {draft: Draft{Mode: ModeProduction, Path: PathIaC, Variables: email(map[string]string{emailKind: "ses", sesRegion: "us-east-1", sesAccessKeyID: "AKIA"})}},
		"local, a provider alone": {draft: Draft{Mode: ModeLocal, Variables: map[string]string{emailKind: "resend"}}, fields: []string{fromAddress, resendAPIKey}},
		"a trial, no start":       {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "free-trial"})}},
		"a trial on its last day": {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "free-trial", licenseTrialStart: "2026-11-12"})}},
		"a trial that ended": {
			draft:  Draft{Mode: ModeLocal, Variables: map[string]string{licenseFree: "free-trial", licenseTrialStart: "2026-11-11"}},
			fields: []string{licenseTrialStart},
			texts:  []string{"this Free Trial started on 2026-11-11 and ended after 2026-12-11: choose Community if it covers you, or enter a license key"},
		},
		"an ended trial and a key": {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "free-trial", licenseTrialStart: "2026-11-01", licenseKey: sign(testNow.AddDate(1, 0, 0))})}},
		"a license key":            {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "", licenseKey: sign(testNow.AddDate(1, 0, 0))})}},
		"a mistyped key":           {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "", licenseKey: "EMAILAUTHN-1.a.b"})}, fields: []string{licenseKey}},
		"a key, updates ended":     {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: "", licenseKey: sign(testNow.AddDate(-1, 0, 0))})}, fields: []string{licenseKey}},
		"no license":               {draft: Draft{Mode: ModeProduction, Variables: production(map[string]string{licenseFree: ""})}, fields: []string{licenseFree}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			problems := s.Validate(tc.draft)
			var fields, texts []string
			for _, problem := range problems {
				if problem.Text == "" {
					t.Errorf("a problem without a text: %+v", problem)
				}
				fields = append(fields, problem.Field)
				texts = append(texts, problem.Text)
			}
			if !slices.Equal(fields, tc.fields) {
				t.Fatalf("fields %q, want %q: %+v", fields, tc.fields, problems)
			}
			for _, text := range tc.texts {
				if !slices.Contains(texts, text) {
					t.Errorf("no problem %q among %q", text, texts)
				}
			}
			build, err := s.Build(tc.draft)
			if err != nil {
				t.Fatal(err)
			}
			if (len(build.Files) == 0) != (len(tc.fields) > 0) || (len(build.Problems) > 0) != (len(tc.fields) > 0) {
				t.Errorf("%d files and %d problems", len(build.Files), len(build.Problems))
			}
		})
	}
}

func TestEverySecretTakesItsFileTwin(t *testing.T) {
	s, _ := testService(t)
	beside := map[string]map[string]string{
		licenseKey:         {licenseFree: ""},
		webhookSecret:      {webhookURL: "https://siem.acme.test/in"},
		smtpPassword:       {smtpHost: "smtp.acme.test", smtpPort: "465", smtpUsername: "mailer"},
		sesSecretAccessKey: {sesRegion: "us-east-1", sesAccessKeyID: "AKIAACME"},
		mailgunAPIKey:      {mailgunDomain: "mg.acme.test"},
	}
	for _, setting := range Settings() {
		if !setting.Secret {
			continue
		}
		t.Run(setting.Name, func(t *testing.T) {
			variables := production(beside[setting.Name])
			if setting.Provider != "" {
				variables[emailKind], variables[resendAPIKey] = setting.Provider, ""
			}
			variables[setting.Name] = ""
			variables[setting.Name+config.FileSuffix] = "/run/secrets/" + secretFile(setting.Name)
			if problems := s.Validate(Draft{Mode: ModeProduction, Variables: variables}); len(problems) > 0 {
				t.Fatalf("setup refuses the file: %+v", problems)
			}
		})
	}
}

type combination struct {
	name  string
	draft Draft
}

func providers() map[string]map[string]string {
	return map[string]map[string]string{
		"smtp":      {emailKind: "smtp", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST": "smtp.acme.test", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT": "465", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY": "tls", smtpUsername: "mailer", smtpPassword: `smtp secret 'q' "d" $x #1`},
		"smtp bare": {emailKind: "smtp", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST": "smtp.acme.test", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT": "25", "EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY": "none"},
		"resend":    {emailKind: "resend", "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY": "re_secret_5d0a"},
		"ses":       {emailKind: "ses", "EMAILAUTHN_SYSTEM_EMAIL_SES_REGION": "us-east-1"},
		"ses keys":  {emailKind: "ses", "EMAILAUTHN_SYSTEM_EMAIL_SES_REGION": "eu-west-1", sesAccessKeyID: "AKIAACME", sesSecretAccessKey: "ses-secret-b77e"},
		"mailgun":   {emailKind: "mailgun", "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY": "mailgun-secret-1c9d", "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN": "mg.acme.test", "EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION": "eu"},
		"sendgrid":  {emailKind: "sendgrid", "EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY": "SG.sendgrid-secret-40aa"},
		"postmark":  {emailKind: "postmark", "EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN": "postmark-secret-e2f1"},
	}
}

func combinations(sign func(time.Time) string) []combination {
	licenses := map[string]map[string]string{
		"community":     {licenseFree: "community"},
		"trial":         {licenseFree: "free-trial"},
		"trial started": {licenseFree: "free-trial", licenseTrialStart: "2026-12-01"},
		"key":           {licenseKey: sign(testNow.AddDate(1, 0, 0))},
	}
	extras := []map[string]string{
		nil,
		{"EMAILAUTHN_ADMIN_MFA": "required", "EMAILAUTHN_ADMIN_PASSWORD": "true", webhookURL: "https://siem.acme.test/in", "EMAILAUTHN_SECURITY_EVENTS_STDOUT": "true", "EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS": "90"},
		{logLevel: "debug", logFormat: "text", "EMAILAUTHN_METRICS_TOKEN": "metrics-secret-9a31", "EMAILAUTHN_MCP_ENABLED": "true", "EMAILAUTHN_CAPTCHA_PROVIDER": "turnstile", "EMAILAUTHN_CAPTCHA_SITE_KEY": "0x4AAA", "EMAILAUTHN_CAPTCHA_SECRET": "captcha-secret-77b0"},
	}
	var all []combination
	n := 0
	add := func(name string, draft Draft, variables ...map[string]string) {
		draft.Variables = map[string]string{}
		for _, set := range variables {
			for key, value := range set {
				draft.Variables[key] = value
			}
		}
		draft.BootstrapToken = n%2 == 0
		n++
		all = append(all, combination{name: name, draft: draft})
	}
	all = append(all, combination{name: "local, no license", draft: Draft{Mode: ModeLocal}})
	for licenseName, licenseVariables := range licenses {
		add("local, "+licenseName, Draft{Mode: ModeLocal}, licenseVariables)
	}
	shapes := map[string]Draft{
		"manual, Compose, a proxy, Compose's database": {Runtime: RuntimeCompose, TLS: TLSProxy, Database: DatabaseCompose},
		"manual, Compose, a proxy, a database":         {Runtime: RuntimeCompose, TLS: TLSProxy, Database: DatabaseExternal},
		"manual, Compose, Caddy, Compose's database":   {Runtime: RuntimeCompose, TLS: TLSCaddy, Database: DatabaseCompose, PostgresPassword: "postgres-secret-0e4d"},
		"manual, Compose, Caddy, a database":           {Runtime: RuntimeCompose, TLS: TLSCaddy, Database: DatabaseExternal},
		"manual, systemd, a proxy":                     {Runtime: RuntimeSystemd, TLS: TLSProxy, Database: DatabaseExternal},
		"manual, systemd, Caddy":                       {Runtime: RuntimeSystemd, TLS: TLSCaddy},
		"manual, defaults":                             {},
		"IaC, variables alone":                         {Path: PathIaC},
		"IaC, every target":                            {Path: PathIaC, Targets: targetOrder},
		"IaC, Compose and its database":                {Path: PathIaC, Targets: []TargetKind{TargetCompose}, Database: DatabaseCompose},
		"IaC, Compose and systemd, Caddy":              {Path: PathIaC, Targets: []TargetKind{TargetSystemd, TargetCompose}, TLS: TLSCaddy},
	}
	for _, kind := range targetOrder {
		shapes["IaC, "+string(kind)] = Draft{Path: PathIaC, Targets: []TargetKind{kind}}
	}
	base := map[string]string{publicURL: testURL, admins: "admin@acme.test, second@acme.test", fromAddress: "auth@acme.test", "EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME": "Acme Sign-in"}
	for shapeName, shape := range shapes {
		shape.Mode = ModeProduction
		for licenseName, licenseVariables := range licenses {
			for providerName, provider := range providers() {
				database := map[string]string{}
				if shape.Database == DatabaseExternal || shape.Runtime == RuntimeSystemd || (shape.Path == PathIaC && shape.Database != DatabaseCompose) {
					database[databaseURL] = testDatabase
				}
				name := strings.Join([]string{shapeName, licenseName, providerName}, "; ")
				add(name, shape, base, licenseVariables, provider, database, extras[n%len(extras)])
				if shape.Path != PathIaC {
					continue
				}
				pending := map[string]string{}
				for key, value := range provider {
					if !settingsByName()[key].Secret {
						pending[key] = value
					}
				}
				add(name+"; secrets pending", shape, base, licenseVariables, pending, extras[n%len(extras)])
			}
		}
	}
	return all
}

var (
	unitEnvironment = regexp.MustCompile(`(?m)^Environment=([A-Z0-9_]+)=(.*)$`)
	yamlPair        = regexp.MustCompile(`(?m)^\s*- (?:name|key): ([A-Z0-9_]+)\n\s*value: (.*)$`)
	tomlPair        = regexp.MustCompile(`(?m)^  ([A-Z0-9_]+) = (.*)$`)
)

type built struct {
	t     *testing.T
	build Build
	files map[string]File
}

func (b *built) content(path string) string {
	b.t.Helper()
	file, ok := b.files[path]
	if !ok {
		b.t.Fatalf("no %s among %v", path, slices.Sorted(func(yield func(string) bool) {
			for name := range b.files {
				if !yield(name) {
					return
				}
			}
		}))
	}
	return file.Content
}

func (b *built) secrets() (byName, byFile map[string]string) {
	byName, byFile = map[string]string{}, map[string]string{}
	for _, value := range b.build.Variables {
		if !value.Secret {
			continue
		}
		v := value.Value
		if value.Pending {
			v = placeholder(value.Name, &Service{secrets: random{}})
		}
		byName[value.Name] = v
		if value.File != "" {
			byFile[value.File] = v
		}
	}
	return byName, byFile
}

func pairs(expression *regexp.Regexp, text string) []string {
	var environ []string
	for _, match := range expression.FindAllStringSubmatch(text, -1) {
		value := match[2]
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		environ = append(environ, match[1]+"="+value)
	}
	return environ
}

func dotenv(text string) []string {
	values, order := parseDotenv(text)
	environ := make([]string, len(order))
	for i, name := range order {
		environ[i] = name + "=" + values[name]
	}
	return environ
}

func named(environ []string, name string) (string, bool) {
	for _, pair := range environ {
		if value, ok := strings.CutPrefix(pair, name+"="); ok {
			return value, true
		}
	}
	return "", false
}

func composeEnviron(compose string, environ []string) []string {
	if strings.Contains(compose, `EMAILAUTHN_MODE: "${EMAILAUTHN_MODE-local}"`) {
		if _, set := named(environ, modeName); !set {
			environ = append(environ, modeName+"=local")
		}
	}
	if strings.Contains(compose, "EMAILAUTHN_DATABASE_URL:") {
		password, _ := named(environ, postgresPassword)
		if password == "" {
			password = localPassword
		}
		environ = append(environ, databaseURL+"="+composeURL(password))
	}
	return environ
}

func (b *built) accept(what string, environ []string, readFile func(string) ([]byte, error), wantHeader string) {
	b.t.Helper()
	c, failed := config.Read(environ, readFile)
	if failed != nil {
		b.t.Fatalf("%s: the server refuses it: %v", what, failed.Problems)
	}
	if len(c.Unknown) > 0 {
		for _, name := range c.Unknown {
			if name != postgresPassword {
				b.t.Errorf("%s: %s is not a setting", what, name)
			}
		}
	}
	if c.ClientIPHeader != wantHeader {
		b.t.Errorf("%s: the client IP header is %q, want %q", what, c.ClientIPHeader, wantHeader)
	}
}

func (b *built) memoryLimit(what string, environ []string) {
	b.t.Helper()
	if limit, _ := named(environ, goMemoryLimit); limit != "400MiB" {
		b.t.Errorf("%s: %s is %q", what, goMemoryLimit, limit)
	}
}

func (b *built) reader(prefix, suffix string, byFile map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		key := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
		if value, ok := byFile[key]; ok && strings.HasPrefix(path, prefix) {
			return []byte(value), nil
		}
		return nil, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
}

func (b *built) systemd(dir string, byFile map[string]string) {
	b.t.Helper()
	environ := dotenv(b.content(dir + "emailauthn.env"))
	units := b.content(dir + "emailauthn.service")
	if drop, ok := b.files[dir+"credentials.conf"]; ok {
		units += drop.Content
		if !strings.Contains(drop.Content, "[Service]\nLoadCredential=") {
			b.t.Errorf("credentials.conf has no [Service] section:\n%s", drop.Content)
		}
	}
	for _, match := range unitEnvironment.FindAllStringSubmatch(units, -1) {
		environ = append(environ, match[1]+"="+match[2])
		if !strings.Contains(units, "LoadCredential="+strings.TrimPrefix(match[2], "%d/")+":") {
			b.t.Errorf("%s names a credential the unit does not load", match[0])
		}
	}
	b.accept(dir+"emailauthn.service", environ, b.reader("%d/", "", byFile), forwardedFor)
	if listen, _ := named(environ, listenName); listen != loopbackListen {
		b.t.Errorf("systemd listens on %q", listen)
	}
	commands := b.commands()
	for path := range b.files {
		if name, ok := strings.CutPrefix(path, dir); ok && (dir != "" || !strings.Contains(name, "/")) && name != readmePath && !strings.Contains(commands, " "+path+" /etc/") {
			b.t.Errorf("no step installs %s:\n%s", path, commands)
		}
	}
}

func (b *built) commands() string {
	var commands []string
	for _, step := range b.build.Steps {
		commands = append(commands, step.Commands...)
	}
	return strings.Join(commands, "\n")
}

func (b *built) runs(commands ...string) {
	b.t.Helper()
	rest := b.commands()
	for _, command := range commands {
		_, after, ok := strings.Cut(rest, command)
		if !ok {
			b.t.Errorf("the steps do not run %q, in the order %q:\n%s", command, commands, b.commands())
			return
		}
		rest = after
	}
}

func TestBuild(t *testing.T) {
	s, sign := testService(t)
	all := combinations(sign)
	if len(all) < 500 {
		t.Fatalf("%d combinations", len(all))
	}
	for _, tc := range all {
		t.Run(tc.name, func(t *testing.T) {
			build, err := s.Build(tc.draft)
			if err != nil {
				t.Fatal(err)
			}
			if len(build.Problems) > 0 {
				t.Fatalf("problems: %+v", build.Problems)
			}
			b := &built{t: t, build: build, files: map[string]File{}}
			for _, file := range build.Files {
				if _, twice := b.files[file.Path]; twice || file.Content == "" || file.Description == "" {
					t.Errorf("%s: twice, empty, or undescribed", file.Path)
				}
				b.files[file.Path] = file
			}
			byName, byFile := b.secrets()
			guarded := map[string]string{"the bootstrap token": build.BootstrapToken}
			for _, value := range build.Variables {
				if value.Secret && !value.Pending {
					guarded[value.Name] = value.Value
				}
				if value.Secret != (settingsByName()[value.Name].Secret || value.Name == postgresPassword) {
					t.Errorf("%s: secret is %v", value.Name, value.Secret)
				}
			}
			for _, file := range build.Files {
				for name, value := range guarded {
					if value != "" && !file.Secret && strings.Contains(file.Content, value) {
						t.Errorf("%s holds %s and is not marked secret", file.Path, name)
					}
				}
				for _, line := range strings.Split(file.Content, "\n") {
					if strings.HasSuffix(line, " ") && file.Path != readmePath {
						t.Errorf("%s: trailing space in %q", file.Path, line)
					}
				}
				if strings.Contains(file.Content, latestImage) || (file.Path != terraformPath && strings.Contains(file.Content, "example.com") && !strings.HasPrefix(file.Path, "helm/emailauthn/") && file.Path != readmePath && !strings.HasPrefix(file.Path, "cloudrun/")) {
					t.Errorf("%s still holds a template's placeholder:\n%s", file.Path, file.Content)
				}
			}
			if (build.BootstrapToken != "") != tc.draft.BootstrapToken {
				t.Errorf("bootstrap token %q", build.BootstrapToken)
			}
			if tc.draft.BootstrapToken {
				provider := dotenv(b.content(providerPath))
				token, _ := named(provider, "EMAILAUTHN_TOKEN")
				endpoint, _ := named(provider, "EMAILAUTHN_ENDPOINT")
				if token != build.BootstrapToken || !strings.HasSuffix(endpoint, "/api") || b.content(terraformPath) != starterTerraform {
					t.Errorf("the Terraform provider's environment: %v", provider)
				}
			}
			reader, err := zip.NewReader(bytes.NewReader(build.Archive), int64(len(build.Archive)))
			if err != nil || len(reader.File) != len(build.Files) || !strings.HasSuffix(build.ArchiveName, ".zip") {
				t.Fatalf("the archive %q: %v", build.ArchiveName, err)
			}
			for _, entry := range reader.File {
				if wantSecret := b.files[entry.Name].Secret; (entry.Mode().Perm() == 0o600) != wantSecret {
					t.Errorf("%s has mode %v in the archive", entry.Name, entry.Mode())
				}
			}
			if !strings.Contains(b.content(readmePath), "## Next steps") || len(build.Steps) < 3 {
				t.Errorf("the next steps: %+v", build.Steps)
			}
			draft := tc.draft
			switch {
			case draft.Mode == ModeLocal:
				environ := composeEnviron(b.content(composePath), dotenv(b.content(dotenvPath)))
				b.accept(dotenvPath, environ, nil, "")
				if mode, _ := named(environ, modeName); mode != config.LocalMode || len(build.Files) > 5 {
					t.Errorf("local mode builds %d files with EMAILAUTHN_MODE=%q", len(build.Files), mode)
				}
			case draft.Path != PathIaC && draft.Runtime != RuntimeSystemd:
				compose := b.content(composePath)
				environ := composeEnviron(compose, dotenv(b.content(dotenvPath)))
				b.accept(dotenvPath, environ, nil, forwardedFor)
				external := draft.Database == DatabaseExternal
				if strings.Contains(compose, "postgres") == external || strings.Contains(compose, "EMAILAUTHN_MODE") {
					t.Errorf("compose.yaml for an external database (%v):\n%s", external, compose)
				}
				caddy := draft.TLS == TLSCaddy
				if _, ok := b.files[caddyfilePath]; ok != caddy || strings.Contains(compose, "caddy_data:/data") != caddy || strings.Contains(compose, `"127.0.0.1:8080:8080"`) == caddy {
					t.Errorf("compose.yaml with Caddy (%v):\n%s", caddy, compose)
				}
				if caddy && b.content(caddyfilePath) != "auth.acme.test {\n\treverse_proxy emailauthn:8080\n}\n" {
					t.Errorf("Caddyfile:\n%s", b.content(caddyfilePath))
				}
			case draft.Path != PathIaC:
				b.systemd("", byFile)
				for key, value := range byFile {
					if b.content("credentials/"+key) != value {
						t.Errorf("credentials/%s does not hold its secret", key)
					}
				}
				if draft.TLS == TLSCaddy && !strings.Contains(b.content(caddyfilePath), "reverse_proxy "+loopbackListen) {
					t.Errorf("Caddyfile:\n%s", b.content(caddyfilePath))
				}
			default:
				b.iac(draft, byName, byFile)
			}
		})
	}
}

func (b *built) iac(draft Draft, byName, byFile map[string]string) {
	t := b.t
	t.Helper()
	variables := dotenv(b.content(variablesPath))
	secrets := dotenv(b.content(secretsPath))
	for _, value := range b.build.Variables {
		got, ok := named(secrets, value.Name)
		switch {
		case !value.Secret && ok, value.Secret && !ok:
			t.Errorf("%s: in secrets.env is %v", value.Name, ok)
		case value.Secret && value.Pending && got != "", value.Secret && !value.Pending && got != value.Value:
			t.Errorf("%s: secrets.env does not hold it as built", value.Name)
		}
	}
	filled := slices.Clone(variables)
	for name, value := range byName {
		filled = append(filled, name+"="+value)
	}
	if byName[postgresPassword] == "" {
		b.accept(variablesPath+" and "+secretsPath, filled, nil, forwardedFor)
	}
	want := map[string]bool{variablesPath: true, secretsPath: true, readmePath: true}
	for _, target := range Targets() {
		if !slices.Contains(draft.Targets, target.Kind) {
			continue
		}
		for _, path := range target.Paths {
			want[path] = true
		}
	}
	for path := range b.files {
		directory := path[:strings.LastIndex(path, "/")+1]
		switch {
		case want[path], want[directory], strings.HasPrefix(path, "helm/emailauthn/"), strings.HasPrefix(path, "terraform/"), strings.HasSuffix(path, caddyfilePath) && draft.TLS == TLSCaddy:
		default:
			t.Errorf("%s was built and not asked for", path)
		}
	}
	for path := range want {
		if _, ok := b.files[path]; !ok && !strings.HasSuffix(path, "/") && path != "systemd/credentials.conf" {
			t.Errorf("%s was asked for and not built", path)
		}
	}
	for _, kind := range draft.Targets {
		switch kind {
		case TargetCompose:
			compose := b.content("compose/compose.yaml")
			b.accept("compose/.env", composeEnviron(compose, filled), nil, forwardedFor)
		case TargetSystemd:
			b.systemd("systemd/", byFile)
		case TargetHelm:
			values := b.content("helm/values.yaml")
			for _, fragment := range []string{"publicUrl: " + testURL, "  - admin@acme.test\n  - second@acme.test", "existingSecret: emailauthn", "tlsSecretName: auth-acme-test-tls", "EMAILAUTHN_SYSTEM_EMAIL_KIND: "} {
				if !strings.Contains(values, fragment) {
					t.Errorf("helm/values.yaml lacks %q:\n%s", fragment, values)
				}
			}
			for _, owned := range []string{publicURL, admins, licenseFree, licenseTrialStart, clientIPHeader, logLevel, logFormat, databaseURL, encryptionKeys} {
				if strings.Contains(values, "  "+owned+":") {
					t.Errorf("helm/values.yaml sets %s, which the chart owns:\n%s", owned, values)
				}
			}
			for name := range byName {
				if !builtIn(name) && !strings.Contains(values, "    "+name+": "+secretFile(name)) {
					t.Errorf("helm/values.yaml does not name the secret file of %s", name)
				}
			}
			if _, ok := b.files["helm/emailauthn/Chart.yaml"]; !ok {
				t.Error("the chart was not built")
			}
			b.runs("kubectl create namespace emailauthn", "helm install emailauthn")
		case TargetKustomize:
			var environ []string
			for line := range strings.Lines(b.content(overlayDir + "/emailauthn.env")) {
				if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
					environ = append(environ, line)
				}
			}
			environ = append(environ, pairs(yamlPair, b.content("kubernetes/base/deployment.yaml"))...)
			b.accept(overlayDir, environ, b.reader(kubernetesMount+"/", "", byFile), forwardedFor)
			if !strings.Contains(b.content(overlayDir+"/ingress.yaml"), "- host: auth.acme.test") || !strings.Contains(b.content(overlayDir+"/kustomization.yaml"), `newTag: "`) {
				t.Error("the overlay's ingress or image tag")
			}
			b.runs("kubectl create namespace emailauthn", "kubectl apply -k "+overlayDir)
		case TargetRender:
			render := b.content("render/render.yaml")
			environ := pairs(yamlPair, render)
			for name, value := range byName {
				if !strings.Contains(render, "- key: "+name+"\n") {
					t.Errorf("render.yaml does not name %s", name)
				}
				environ = append(environ, name+"="+value)
			}
			b.accept("render/render.yaml", environ, nil, "CF-Connecting-IP")
			b.memoryLimit("render/render.yaml", environ)
			if _, given := named(variables, databaseURL); strings.Contains(render, "databases:") != strings.Contains(render, "fromDatabase:") || given {
				t.Errorf("render.yaml's database:\n%s", render)
			}
		case TargetFly:
			environ := pairs(tomlPair, b.content("fly/fly.toml"))
			for name, value := range byName {
				environ = append(environ, name+"="+value)
			}
			b.accept("fly/fly.toml", environ, nil, "Fly-Client-IP")
			b.memoryLimit("fly/fly.toml", environ)
		case TargetCloudRun:
			service := b.content("cloudrun/service.yaml")
			environ := pairs(yamlPair, service)
			b.accept("cloudrun/service.yaml", environ, b.reader(cloudRunMount+"/", "/value", byFile), forwardedFor)
			b.memoryLimit("cloudrun/service.yaml", environ)
			for key := range byFile {
				if strings.Count(service, "name: "+key+"\n") != 2 || !strings.Contains(service, "secretName: emailauthn-"+key+"\n") {
					t.Errorf("cloudrun/service.yaml does not mount %s", key)
				}
			}
			b.runs("gcloud run services replace cloudrun/service.yaml", "gcloud run services add-iam-policy-binding emailauthn --region=REGION --member=allUsers --role=roles/run.invoker")
		}
	}
}

func TestBuildKeepsWhatItIsGiven(t *testing.T) {
	s, _ := testService(t)
	key := random{}.encryptionKey()
	draft := Draft{Mode: ModeProduction, PostgresPassword: "kept-password", Variables: production(map[string]string{encryptionKeys: key})}
	first, err := s.Build(draft)
	if err != nil || len(first.Problems) > 0 {
		t.Fatal(err, first.Problems)
	}
	for _, value := range first.Variables {
		if value.Generated {
			t.Errorf("%s was generated over what the draft gave", value.Name)
		}
	}
	if environ := dotenv(first.Files[1].Content); !slices.Contains(environ, encryptionKeys+"="+key) || !slices.Contains(environ, postgresPassword+"=kept-password") {
		t.Errorf(".env: %v", environ)
	}
	draft = Draft{Mode: ModeProduction, BootstrapToken: true, Variables: production(nil)}
	one, _ := s.Build(draft)
	two, _ := s.Build(draft)
	if one.BootstrapToken == two.BootstrapToken || one.BootstrapToken == "" || bytes.Equal(one.Archive, two.Archive) {
		t.Error("two builds share their generated secrets")
	}
}

func TestDescribe(t *testing.T) {
	s, _ := testService(t)
	d := s.Describe()
	if d.Version == "" || d.Image != imageName+":"+d.Version || d.Today != "2026-12-12" || len(d.Settings) != len(config.Variables) || len(d.Licenses) != 3 || len(d.Targets) != len(targetOrder) {
		t.Errorf("described %+v", d)
	}
	if d.Draft.Mode != "" || d.Draft.Variables == nil || d.LoadedFrom != "" || d.TrialLastDay != "2027-01-11" {
		t.Errorf("the draft to start from: %+v, a Free Trial through %q", d.Draft, d.TrialLastDay)
	}
	now := func() time.Time { return testNow }
	trials := map[string]struct {
		dotenv  string
		lastDay string
	}{
		"a started trial":     {dotenv: "EMAILAUTHN_LICENSE_FREE=free-trial\nEMAILAUTHN_LICENSE_TRIAL_START=2026-11-01\n", lastDay: "2026-12-01"},
		"a trial and a key":   {dotenv: "EMAILAUTHN_LICENSE_FREE=free-trial\nEMAILAUTHN_LICENSE_TRIAL_START=2026-11-01\nEMAILAUTHN_LICENSE_KEY=EMAILAUTHN-1.a.b\n", lastDay: "2027-01-11"},
		"community":           {dotenv: "EMAILAUTHN_LICENSE_FREE=community\nEMAILAUTHN_LICENSE_TRIAL_START=2026-11-01\n", lastDay: "2027-01-11"},
		"a start that is not": {dotenv: "EMAILAUTHN_LICENSE_FREE=free-trial\nEMAILAUTHN_LICENSE_TRIAL_START=soon\n", lastDay: ""},
	}
	for name, tc := range trials {
		if got := New(Options{Loaded: Load(".env", tc.dotenv), Now: now}).Describe().TrialLastDay; got != tc.lastDay {
			t.Errorf("%s: a Free Trial through %q, want %q", name, got, tc.lastDay)
		}
	}
	loaded := New(Options{Loaded: Load(".env", "EMAILAUTHN_MODE=local\nTZ=UTC\n")}).Describe()
	if loaded.Draft.Mode != ModeLocal || loaded.LoadedFrom != ".env" || !slices.Equal(loaded.Ignored, []string{"TZ"}) {
		t.Errorf("the loaded draft: %+v", loaded)
	}
	for i, target := range d.Targets {
		if target.Kind != targetOrder[i] || target.Title == "" || target.Summary == "" || len(target.Paths) == 0 {
			t.Errorf("target %+v", target)
		}
	}
}

func TestLoad(t *testing.T) {
	text := "# a comment\nexport EMAILAUTHN_PUBLIC_URL=https://auth.acme.test # where\nEMAILAUTHN_ADMINS='a@acme.test, b@acme.test'\nEMAILAUTHN_MODE=\n" +
		"POSTGRES_PASSWORD=\"p\\\"w\"\n#EMAILAUTHN_LICENSE_KEY=off\nEMAILAUTHN_LICENSE_FREE=community\nEMAILAUTHN_ENCRYPTION_KEYS_FILE=/run/secrets/keys\nTZ=UTC\nEMAILAUTHN_OLD_SETTING=1\nEMAILAUTHN_LOG_LEVEL=\n"
	loaded := Load(".env", text)
	want := Draft{Mode: ModeProduction, Path: PathManual, Runtime: RuntimeCompose, TLS: TLSProxy, Database: DatabaseCompose, PostgresPassword: `p"w`, Variables: map[string]string{
		publicURL: testURL, admins: "a@acme.test, b@acme.test", licenseFree: "community", encryptionKeys + "_FILE": "/run/secrets/keys",
	}}
	if fmt.Sprint(loaded.Draft) != fmt.Sprint(want) || !slices.Equal(loaded.Ignored, []string{"TZ", "EMAILAUTHN_OLD_SETTING"}) || loaded.From != ".env" {
		t.Errorf("loaded %+v, ignored %v", loaded.Draft, loaded.Ignored)
	}
	local := Load("-", "EMAILAUTHN_MODE=local\nEMAILAUTHN_DATABASE_URL="+testDatabase+"\n")
	if local.Draft.Mode != ModeLocal || local.Draft.Path != "" || local.Draft.Variables[databaseURL] != testDatabase {
		t.Errorf("local: %+v", local.Draft)
	}
	if external := Load("x", "EMAILAUTHN_DATABASE_URL="+testDatabase); external.Draft.Database != DatabaseExternal {
		t.Errorf("external: %+v", external.Draft)
	}
}

func TestDotenvRoundTrip(t *testing.T) {
	tests := map[string]string{
		"plain":           "re_abc123",
		"empty":           "",
		"a space":         "a b",
		"a hash":          "a #b",
		"a dollar":        "pa$$word${HOME}",
		"a single quote":  "it's",
		"both quotes":     `it's "quoted" $x \ y` + "`z`",
		"an equals sign":  "a=b==",
		"a URL":           "postgres://u:p@h:5432/d?sslmode=require",
		"leading spaces":  "  padded  ",
		"a base64 secret": "wBFs0s6ZcPdEF/GKB6oFpXniAetypfMlOrve2pu5Sps=",
	}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			values, _ := parseDotenv("X=" + quoteDotenv(value) + "\n")
			if values["X"] != value {
				t.Errorf("%q came back as %q through %s", value, values["X"], quoteDotenv(value))
			}
		})
	}
}

func TestDoc(t *testing.T) {
	d := parseDoc("x.yaml", "a:\n  b:\n    c: 1\n    d: 2\n\n  # about e\n  e: 3\nf:\n  - g: 4\n")
	if _, _, err := d.find("a", "b", "c"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.find("a", "c"); err == nil {
		t.Error("found a.c")
	}
	if err := d.remove("a", "b"); err != nil || d.String() != "a:\n\n  # about e\n  e: 3\nf:\n  - g: 4\n" {
		t.Errorf("%v:\n%s", err, d)
	}
	if err := d.setScalar("5", "a", "e"); err != nil || !strings.Contains(d.String(), "  e: 5\n") {
		t.Errorf("%v:\n%s", err, d)
	}
	if lines, err := d.entry(4, 6, "g"); err != nil || !slices.Equal(lines, []string{"- g: 4"}) {
		t.Errorf("%v: %q", err, lines)
	}
	if _, err := d.entry(0, 4, "g"); err == nil {
		t.Error("found g outside its block")
	}
	if err := d.replace("nothing", "x"); err == nil {
		t.Error("replaced what is not there")
	}
	for value, want := range map[string]string{"smtp": "smtp", "587": `"587"`, "true": `"true"`, "": `""`, "https://a.test": "https://a.test", "a: b": `"a: b"`, "you@a.test": "you@a.test", "2026-12-12": `"2026-12-12"`} {
		if got := yamlString(value); got != want {
			t.Errorf("yamlString(%q) = %s, want %s", value, got, want)
		}
	}
}
