package setup

import (
	"cmp"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/selfhost"
)

const (
	imageName        = selfhost.Image
	postgresImage    = "postgres:18"
	postgresPassword = "POSTGRES_PASSWORD"
	localURL         = "http://localhost:8080"
	localPassword    = "emailauthn"
	forwardedFor     = "X-Forwarded-For"
	generatePassword = "openssl rand -hex 24"
	pendingURL       = "postgres://emailauthn:password@postgres.example.com:5432/emailauthn"
	pendingWebhook   = "https://siem.example.com/emailauthn"
	pendingValue     = "supplied-by-your-own-secrets-manager"

	FieldMode             = "mode"
	FieldPath             = "path"
	FieldRuntime          = "runtime"
	FieldTLS              = "tls"
	FieldDatabase         = "database"
	FieldTargets          = "targets"
	FieldPostgresPassword = "postgres_password"
)

var (
	targetOrder  = []TargetKind{TargetCompose, TargetSystemd, TargetHelm, TargetKustomize, TargetRender, TargetFly, TargetCloudRun}
	urlSafe      = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	variableName = regexp.MustCompile(`EMAILAUTHN_[A-Z0-9_]*[A-Z0-9]`)
	providerKey  = map[string]string{
		"resend":   resendAPIKey,
		"mailgun":  mailgunAPIKey,
		"sendgrid": sendgridAPIKey,
		"postmark": postmarkServerToken,
	}
)

type generator interface {
	encryptionKey() string
	hex(n int) string
	bootstrapToken() (token, sum string)
}

type random struct{}

func (random) encryptionKey() string {
	return base64.StdEncoding.EncodeToString(secret.Bytes(32))
}

func (random) hex(n int) string {
	return hex.EncodeToString(secret.Bytes(n))
}

func (random) bootstrapToken() (token, sum string) {
	return apikey.GenerateBootstrapToken()
}

type plan struct {
	s        *Service
	draft    Draft
	outputs  []TargetKind
	values   []Value
	postgres *Value
	token    string
	problems []Problem
}

func (p *plan) problem(field, format string, args ...any) {
	p.problems = append(p.problems, Problem{Field: field, Text: fmt.Sprintf(format, args...)})
}

func (p *plan) local() bool {
	return p.draft.Mode == ModeLocal
}

func (p *plan) manual() bool {
	return p.draft.Mode == ModeProduction && p.draft.Path == PathManual
}

func (p *plan) iac() bool {
	return p.draft.Mode == ModeProduction && p.draft.Path == PathIaC
}

func (p *plan) has(kind TargetKind) bool {
	return slices.Contains(p.outputs, kind)
}

func (p *plan) composeOnly() bool {
	return len(p.outputs) == 1 && p.outputs[0] == TargetCompose
}

func (p *plan) composeDatabase() bool {
	return p.local() || p.draft.Database == DatabaseCompose
}

func (p *plan) caddy() bool {
	return p.draft.TLS == TLSCaddy
}

func (p *plan) get(name string) string {
	return p.draft.Variables[name]
}

func (p *plan) given(name string) bool {
	return p.get(name) != "" || p.get(name+config.FileSuffix) != ""
}

func (p *plan) host() string {
	u, err := url.Parse(p.get(publicURL))
	if err != nil || u.Host == "" {
		return "auth.example.com"
	}
	return u.Hostname()
}

func (p *plan) admin() string {
	first, _, _ := strings.Cut(p.get(admins), ",")
	if first = strings.TrimSpace(first); first != "" {
		return first
	}
	return config.LocalAdmin
}

func secretFile(name string) string {
	name = strings.TrimPrefix(name, "EMAILAUTHN_")
	name = strings.TrimPrefix(name, "SYSTEM_EMAIL_")
	return strings.ReplaceAll(strings.ToLower(name), "_", "-")
}

func (s *Service) newPlan(in Draft) *plan {
	p := &plan{s: s}
	p.normalize(in)
	p.resolve()
	if len(p.problems) == 0 {
		p.validate()
	}
	return p
}

func (p *plan) normalize(in Draft) {
	settings := settingsByName()
	d := Draft{Mode: in.Mode, Variables: map[string]string{}, BootstrapToken: in.BootstrapToken}
	p.draft = d
	for _, name := range slices.Sorted(maps.Keys(in.Variables)) {
		value := strings.TrimSpace(in.Variables[name])
		base, twin := strings.CutSuffix(name, config.FileSuffix)
		switch {
		case value == "" || name == modeName:
		case settings[name].Name == "" && (!twin || !settings[base].Secret):
			p.problem(name, "%s is not a setting of EmailAuthn %s", name, p.s.version)
		default:
			d.Variables[name] = value
		}
	}
	switch in.Mode {
	case ModeLocal:
		p.outputs = []TargetKind{TargetCompose}
	case ModeProduction:
		p.production(in, &d)
	default:
		p.problem(FieldMode, "choose local, to try EmailAuthn on this machine, or production, for an instance that sends email")
	}
	p.draft = d
	if !p.composeOnly() || p.iac() {
		for _, name := range slices.Sorted(maps.Keys(d.Variables)) {
			if base, twin := strings.CutSuffix(name, config.FileSuffix); twin {
				p.problem(name, "%s: these files name their own secret files; set %s itself, or leave it unset", name, base)
			}
		}
	}
}

func (p *plan) production(in Draft, d *Draft) {
	switch in.Path {
	case "", PathManual:
		d.Path = PathManual
		switch in.Runtime {
		case "", RuntimeCompose:
			d.Runtime = RuntimeCompose
			p.outputs = []TargetKind{TargetCompose}
		case RuntimeSystemd:
			d.Runtime = RuntimeSystemd
			p.outputs = []TargetKind{TargetSystemd}
		default:
			p.problem(FieldRuntime, "%q is not a runtime: compose or systemd", in.Runtime)
		}
	case PathIaC:
		d.Path = PathIaC
		for _, kind := range in.Targets {
			if !slices.Contains(targetOrder, kind) {
				p.problem(FieldTargets, "%q is not a target: compose, systemd, helm, kustomize, render, fly, or cloud_run", kind)
			}
		}
		for _, kind := range targetOrder {
			if slices.Contains(in.Targets, kind) {
				p.outputs = append(p.outputs, kind)
			}
		}
		d.Targets = p.outputs
	default:
		p.problem(FieldPath, "%q is not a path: manual or iac", in.Path)
	}
	switch in.TLS {
	case "", TLSProxy:
		d.TLS = TLSProxy
	case TLSCaddy:
		d.TLS = TLSCaddy
		if !p.has(TargetCompose) && !p.has(TargetSystemd) {
			p.problem(FieldTLS, "Caddy comes with the Compose file or the systemd unit: choose a reverse proxy you run")
		}
	default:
		p.problem(FieldTLS, "%q is not a TLS choice: proxy or caddy", in.TLS)
	}
	urlGiven := d.Variables[databaseURL] != "" || d.Variables[databaseURL+config.FileSuffix] != ""
	switch in.Database {
	case "":
		d.Database = DatabaseExternal
		if p.composeOnly() && !urlGiven {
			d.Database = DatabaseCompose
		}
	case DatabaseExternal:
		d.Database = DatabaseExternal
	case DatabaseCompose:
		d.Database = DatabaseCompose
		switch {
		case !p.composeOnly():
			p.problem(FieldDatabase, "PostgreSQL in the Compose file comes with the Compose file alone: choose a PostgreSQL you run")
		case urlGiven:
			p.problem(databaseURL, "%s is set, and PostgreSQL in the Compose file sets it itself: clear it, or choose a PostgreSQL you run", databaseURL)
		}
	default:
		p.problem(FieldDatabase, "%q is not a database choice: compose or external", in.Database)
	}
	if d.Database != DatabaseCompose {
		return
	}
	d.PostgresPassword = strings.TrimSpace(in.PostgresPassword)
	if d.PostgresPassword != "" && !urlSafe.MatchString(d.PostgresPassword) {
		p.problem(FieldPostgresPassword, "the PostgreSQL password goes into the database URL: use letters, digits, - and _ only, as `%s` makes", generatePassword)
	}
}

func (p *plan) pending(name string) bool {
	if !p.iac() || p.given(name) {
		return false
	}
	switch name {
	case databaseURL:
		return p.draft.Database == DatabaseExternal
	case smtpPassword:
		return p.get(emailKind) == "smtp" && p.get(smtpUsername) != ""
	case sesSecretAccessKey:
		return p.get(emailKind) == "ses" && p.get(sesAccessKeyID) != ""
	case "EMAILAUTHN_CAPTCHA_SECRET":
		provider := p.get("EMAILAUTHN_CAPTCHA_PROVIDER")
		return provider != "" && provider != "none"
	}
	return providerKey[p.get(emailKind)] == name
}

func (p *plan) resolve() {
	generated := map[string]bool{}
	generate := func(name, value string) {
		p.draft.Variables[name] = value
		generated[name] = true
	}
	switch p.draft.Mode {
	case ModeLocal:
		if !p.given(publicURL) {
			p.draft.Variables[publicURL] = localURL
		}
	case ModeProduction:
		if !p.given(encryptionKeys) {
			generate(encryptionKeys, p.s.secrets.encryptionKey())
		}
		if !p.given(clientIPHeader) {
			p.draft.Variables[clientIPHeader] = forwardedFor
		}
		if p.draft.Database == DatabaseCompose {
			p.postgres = &Value{Name: postgresPassword, Value: p.draft.PostgresPassword, Secret: true, Generate: generatePassword}
			if p.postgres.Value == "" {
				p.postgres.Value = p.s.secrets.hex(24)
				p.postgres.Generated = true
			}
		}
	}
	if p.get(licenseFree) == string(license.FreeTrial) && p.get(licenseKey) == "" && !p.given(licenseTrialStart) {
		generate(licenseTrialStart, p.s.Today())
	}
	if p.given(webhookURL) && !p.given(webhookSecret) {
		generate(webhookSecret, p.s.secrets.hex(32))
	}
	if p.draft.BootstrapToken {
		token, sum := p.s.secrets.bootstrapToken()
		p.token = token
		generate(bootstrapTokenSHA256, sum)
	}
	settings := settingsByName()
	for _, v := range config.Variables {
		setting := settings[v.Name]
		value := Value{Name: v.Name, Secret: v.Secret, Generate: setting.Generate}
		if v.Secret {
			value.File = secretFile(v.Name)
		}
		twin := v.Name + config.FileSuffix
		switch {
		case p.get(v.Name) != "":
			value.Value = p.get(v.Name)
			value.Generated = generated[v.Name]
		case v.Secret && p.get(twin) != "":
			value = Value{Name: twin, Value: p.get(twin)}
		case p.pending(v.Name):
			value.Pending = true
		default:
			continue
		}
		if !value.Pending && !value.Generated && value.Value == v.Default {
			continue
		}
		p.values = append(p.values, value)
	}
}

func composeURL(password string) string {
	return "postgres://emailauthn:" + password + "@postgres:5432/emailauthn"
}

func placeholder(name string, s *Service) string {
	switch name {
	case databaseURL:
		return pendingURL
	case encryptionKeys:
		return s.secrets.encryptionKey()
	case webhookURL:
		return pendingWebhook
	}
	return pendingValue
}

func (p *plan) environ() (environ []string, files map[string]string) {
	files = map[string]string{}
	if p.local() {
		environ = append(environ, modeName+"="+config.LocalMode)
	}
	for _, value := range p.values {
		base, twin := strings.CutSuffix(value.Name, config.FileSuffix)
		switch {
		case value.Pending:
			environ = append(environ, value.Name+"="+placeholder(value.Name, p.s))
		case twin:
			files[value.Value] = placeholder(base, p.s)
			environ = append(environ, value.Name+"="+value.Value)
		default:
			environ = append(environ, value.Name+"="+value.Value)
		}
	}
	if p.composeDatabase() && !p.given(databaseURL) {
		password := localPassword
		if p.postgres != nil {
			password = p.postgres.Value
		}
		environ = append(environ, databaseURL+"="+composeURL(password))
	}
	return environ, files
}

func field(text string) string {
	settings := settingsByName()
	for _, name := range variableName.FindAllString(text, -1) {
		if name = strings.TrimSuffix(name, config.FileSuffix); settings[name].Name != "" {
			return name
		}
	}
	return ""
}

func (p *plan) validate() {
	environ, files := p.environ()
	p.required(environ)
	if p.get(emailKind) == "" && !p.local() {
		p.problem(emailKind, "choose a provider")
	}
	own := map[string]bool{}
	for _, problem := range p.problems {
		own[problem.Field] = true
	}
	_, failed := config.Read(environ, func(path string) ([]byte, error) {
		if content, ok := files[path]; ok {
			return []byte(content), nil
		}
		return nil, fs.ErrNotExist
	})
	if failed != nil {
		for _, text := range failed.Problems {
			if name := field(text); !own[name] {
				p.problems = append(p.problems, Problem{Field: name, Text: text})
			}
		}
	}
	if key := p.get(licenseKey); key != "" {
		report, err := p.s.VerifyKey(key)
		switch {
		case err != nil:
			p.problem(licenseKey, "%s: %v", licenseKey, err)
		case report.State != KeyValid:
			p.problem(licenseKey, "%s: %s", licenseKey, report.Problem())
		}
	}
	if !p.given(licenseKey) && p.get(licenseFree) == string(license.FreeTrial) {
		if t, ok := p.s.trial(p.get(licenseTrialStart)); ok && t.ended {
			p.problem(licenseTrialStart, "%s", t.problem())
		}
	}
	slices.SortStableFunc(p.problems, func(a, b Problem) int {
		return cmp.Compare(variableIndex(a.Field), variableIndex(b.Field))
	})
}

func variableIndex(name string) int {
	if i := slices.IndexFunc(config.Variables, func(v config.Variable) bool { return v.Name == name }); i >= 0 {
		return i
	}
	return len(config.Variables)
}

func (p *plan) required(environ []string) {
	set := map[string]bool{}
	for _, pair := range environ {
		name, _, _ := strings.Cut(pair, "=")
		set[name] = true
	}
	settings := settingsByName()
	for _, v := range config.Variables {
		if v.Need == config.Optional || (v.Need == config.RequiredOutsideLocalMode && p.local()) {
			continue
		}
		if !set[v.Name] && !set[v.Name+config.FileSuffix] {
			p.problem(v.Name, "%s is required", settings[v.Name].Title)
		}
	}
}

func (s *Service) Validate(d Draft) []Problem {
	return s.newPlan(d).problems
}
