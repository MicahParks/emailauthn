package emailtmpl

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"
)

//go:embed templates/*.gotmpl
var templateFiles embed.FS

//go:embed locales/*.json
var localeFiles embed.FS

const (
	DefaultLocale = "en"

	LogoMaxWidth          = 200
	LogoMaxHeight         = 48
	LogoRecommendedWidth  = 400
	LogoRecommendedHeight = 96
	LogoMaxBytes          = 512 << 10

	minBrandContrast = 1.2
)

var LogoContentTypes = []string{"image/png", "image/jpeg"}

type Preset string

const (
	CodeAndLink    Preset = "code_and_link"
	CodeOnly       Preset = "code_only"
	LinkOnly       Preset = "link_only"
	notice         Preset = "notice"
	securityNotice Preset = "security_notice"
)

const (
	purposeConfirmLink = "confirm_link"
	purposeInvitation  = "invitation"
)

const (
	PasswordChanged          = "password_changed"
	PasswordRemoved          = "password_removed"
	EmailAdded               = "email_added"
	EmailRemoved             = "email_removed"
	EmailChanged             = "email_changed"
	PrimaryEmailChanged      = "primary_email_changed"
	TOTPEnrolled             = "totp_enrolled"
	TOTPRemoved              = "totp_removed"
	RecoveryCodeUsed         = "recovery_code_used"
	RecoveryCodesRegenerated = "recovery_codes_regenerated"
	PasskeyAdded             = "passkey_added"
	PasskeyRemoved           = "passkey_removed"
	SocialLinked             = "social_linked"
	SocialUnlinked           = "social_unlinked"
	NewDevice                = "new_device"
)

var Purposes = []string{"sign_in", "sign_up", "verify_email", "reset_password", "reauthenticate", purposeConfirmLink, purposeInvitation}

var SecurityNotices = []string{
	PasswordChanged, PasswordRemoved, EmailAdded, EmailRemoved, EmailChanged, PrimaryEmailChanged, TOTPEnrolled,
	TOTPRemoved, RecoveryCodeUsed, RecoveryCodesRegenerated, PasskeyAdded, PasskeyRemoved, SocialLinked, SocialUnlinked, NewDevice,
}

var fixedPresets = map[string]Preset{purposeConfirmLink: CodeOnly, purposeInvitation: LinkOnly}

type Copy struct {
	Subject      string `json:"subject"`
	Preheader    string `json:"preheader"`
	Heading      string `json:"heading"`
	Body         string `json:"body"`
	LinkBody     string `json:"linkBody"`
	CodeCaption  string `json:"codeCaption"`
	ButtonLabel  string `json:"buttonLabel"`
	LinkCaption  string `json:"linkCaption"`
	LinkFallback string `json:"linkFallback"`
	ExpiryNote   string `json:"expiryNote"`
	SafetyNote   string `json:"safetyNote"`
}

func (c Copy) Merge(defaults Copy) Copy {
	pick := func(custom, fallback string) string {
		if blank(custom) || blank(fallback) {
			return fallback
		}
		return custom
	}
	return Copy{
		Subject:      pick(c.Subject, defaults.Subject),
		Preheader:    pick(c.Preheader, defaults.Preheader),
		Heading:      pick(c.Heading, defaults.Heading),
		Body:         pick(c.Body, defaults.Body),
		LinkBody:     pick(c.LinkBody, defaults.LinkBody),
		CodeCaption:  pick(c.CodeCaption, defaults.CodeCaption),
		ButtonLabel:  pick(c.ButtonLabel, defaults.ButtonLabel),
		LinkCaption:  pick(c.LinkCaption, defaults.LinkCaption),
		LinkFallback: pick(c.LinkFallback, defaults.LinkFallback),
		ExpiryNote:   pick(c.ExpiryNote, defaults.ExpiryNote),
		SafetyNote:   pick(c.SafetyNote, defaults.SafetyNote),
	}
}

func (c Copy) Without(defaults Copy) Copy {
	drop := func(custom, fallback string) string {
		if blank(fallback) || strings.TrimSpace(custom) == strings.TrimSpace(fallback) {
			return ""
		}
		return custom
	}
	return Copy{
		Subject:      drop(c.Subject, defaults.Subject),
		Preheader:    drop(c.Preheader, defaults.Preheader),
		Heading:      drop(c.Heading, defaults.Heading),
		Body:         drop(c.Body, defaults.Body),
		LinkBody:     drop(c.LinkBody, defaults.LinkBody),
		CodeCaption:  drop(c.CodeCaption, defaults.CodeCaption),
		ButtonLabel:  drop(c.ButtonLabel, defaults.ButtonLabel),
		LinkCaption:  drop(c.LinkCaption, defaults.LinkCaption),
		LinkFallback: drop(c.LinkFallback, defaults.LinkFallback),
		ExpiryNote:   drop(c.ExpiryNote, defaults.ExpiryNote),
		SafetyNote:   drop(c.SafetyNote, defaults.SafetyNote),
	}
}

func (c Copy) Empty() bool {
	return blank(c.Subject + c.Preheader + c.Heading + c.Body + c.LinkBody + c.CodeCaption +
		c.ButtonLabel + c.LinkCaption + c.LinkFallback + c.ExpiryNote + c.SafetyNote)
}

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}

func (c Copy) fits(fixed Preset) bool {
	always := []string{c.Subject, c.Preheader, c.Heading, c.SafetyNote}
	code := []string{c.Body, c.CodeCaption, c.ExpiryNote}
	link := []string{c.LinkBody, c.ButtonLabel, c.LinkFallback}
	filled := func(s string) bool { return !blank(s) }
	switch fixed {
	case CodeOnly:
		return !slices.ContainsFunc(slices.Concat(always, code), blank) && !slices.ContainsFunc(append(link, c.LinkCaption), filled)
	case LinkOnly:
		return !slices.ContainsFunc(slices.Concat(always, link), blank) && !slices.ContainsFunc(append(code, c.LinkCaption), filled)
	}
	return !slices.ContainsFunc(slices.Concat(always, code, link, []string{c.LinkCaption}), blank)
}

func (c Copy) preset(asked Preset) Preset {
	switch {
	case blank(c.ButtonLabel):
		return CodeOnly
	case blank(c.CodeCaption):
		return LinkOnly
	}
	return asked
}

type securityKindCopy struct {
	Subject string `json:"subject"`
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

type securityCopy struct {
	Reassurance       string                      `json:"reassurance"`
	Warning           string                      `json:"warning"`
	WarningSupport    string                      `json:"warningSupport"`
	SupportLabel      string                      `json:"supportLabel"`
	Administrator     string                      `json:"administrator"`
	AdminWarning      string                      `json:"administratorWarning"`
	AdminSupport      string                      `json:"administratorSupport"`
	When              string                      `json:"when"`
	Device            string                      `json:"device"`
	DeviceOn          string                      `json:"deviceOn"`
	IPAddress         string                      `json:"ipAddress"`
	Passkey           string                      `json:"passkey"`
	RecoveryCodesLeft string                      `json:"recoveryCodesLeft"`
	Kinds             map[string]securityKindCopy `json:"kinds"`
}

type localeCopy struct {
	Purposes       map[string]Copy `json:"purposes"`
	SecurityNotice securityCopy    `json:"securityNotice"`
}

func (l localeCopy) check() error {
	for _, purpose := range Purposes {
		if c, ok := l.Purposes[purpose]; !ok || !c.fits(fixedPresets[purpose]) {
			return fmt.Errorf("the copy for %s is missing a string, or has one its email never shows", purpose)
		}
	}
	if len(l.Purposes) != len(Purposes) {
		return fmt.Errorf("copy for %d purposes, want %d", len(l.Purposes), len(Purposes))
	}
	s := l.SecurityNotice
	if slices.ContainsFunc([]string{
		s.Reassurance, s.Warning, s.WarningSupport, s.SupportLabel, s.Administrator, s.AdminWarning, s.AdminSupport,
		s.When, s.Device, s.DeviceOn, s.IPAddress, s.Passkey, s.RecoveryCodesLeft,
	}, blank) {
		return errors.New("the security notices are missing a shared string")
	}
	if !strings.Contains(s.DeviceOn, "{browser}") || !strings.Contains(s.DeviceOn, "{os}") {
		return errors.New("deviceOn needs {browser} and {os}")
	}
	for _, kind := range SecurityNotices {
		if c, ok := s.Kinds[kind]; !ok || slices.ContainsFunc([]string{c.Subject, c.Heading, c.Body}, blank) {
			return fmt.Errorf("the %s notice is missing a string", kind)
		}
	}
	if len(s.Kinds) != len(SecurityNotices) {
		return fmt.Errorf("%d security notices, want %d", len(s.Kinds), len(SecurityNotices))
	}
	return nil
}

type Logo struct {
	URL    string
	Width  int
	Height int
}

type Branding struct {
	ProductName string
	BrandColor  string
	Logo        Logo
	LogoDarkURL string
	LogoLinkURL string
	FooterText  string
}

type Message struct {
	Preset   Preset
	Locale   string
	Copy     Copy
	Branding Branding
	Code     string
	Link     string
	Minutes  int
}

type Rendered struct {
	Subject string
	HTML    string
	Text    string
}

type Detail struct {
	Label string
	Value string
}

type view struct {
	Lang           string
	Subject        string
	Preheader      string
	ProductName    string
	LogoURL        string
	LogoDarkURL    string
	LogoWidth      string
	LogoHeight     string
	LogoLinkURL    string
	Heading        string
	Body           string
	Code           string
	CodeCaption    string
	Link           string
	ButtonLabel    string
	LinkCaption    string
	ExpiryNote     string
	SafetyNote     string
	Details        []Detail
	Reassurance    string
	Warning        string
	FooterText     string
	BrandColor     string
	BrandTextColor string
}

type Renderer struct {
	html         map[Preset]*template.Template
	text         *template.Template
	securityText *template.Template
	locales      map[string]localeCopy
	order        []string
}

const textTemplate = `{{ .Heading }}

{{ .Body }}
{{ if .Code }}
{{ .CodeCaption }}: {{ .Code }}
{{ end }}{{ if .Link }}
{{ .LinkCaption }}
{{ .Link }}
{{ end }}
{{ .ExpiryNote }}

{{ .SafetyNote }}
{{ if .FooterText }}
{{ .FooterText }}
{{ end }}`

const securityTextTemplate = `{{ .Heading }}

{{ .Body }}
{{ if .Details }}
{{ range .Details }}{{ .Label }}: {{ .Value }}
{{ end }}{{ end }}
{{ .Reassurance }}

{{ .Warning }}
{{ if .Link }}
{{ .ButtonLabel }}: {{ .Link }}
{{ end }}{{ if .FooterText }}
{{ .FooterText }}
{{ end }}`

func New() (*Renderer, error) {
	r := &Renderer{html: map[Preset]*template.Template{}, locales: map[string]localeCopy{}}
	for _, preset := range []Preset{CodeAndLink, CodeOnly, LinkOnly, notice, securityNotice} {
		raw, err := templateFiles.ReadFile("templates/" + string(preset) + ".gotmpl")
		if err != nil {
			return nil, fmt.Errorf("read %s template: %w", preset, err)
		}
		parsed, err := template.New(string(preset)).Option("missingkey=error").Parse(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse %s template: %w", preset, err)
		}
		r.html[preset] = parsed
	}
	var err error
	if r.text, err = template.New("text").Parse(textTemplate); err != nil {
		return nil, fmt.Errorf("parse text template: %w", err)
	}
	if r.securityText, err = template.New("security text").Parse(securityTextTemplate); err != nil {
		return nil, fmt.Errorf("parse security notice text template: %w", err)
	}
	entries, err := localeFiles.ReadDir("locales")
	if err != nil {
		return nil, fmt.Errorf("list locales: %w", err)
	}
	for _, entry := range entries {
		locale := strings.TrimSuffix(entry.Name(), ".json")
		raw, err := localeFiles.ReadFile("locales/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read locale %s: %w", locale, err)
		}
		var copies localeCopy
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&copies); err != nil {
			return nil, fmt.Errorf("parse locale %s: %w", locale, err)
		}
		if err := copies.check(); err != nil {
			return nil, fmt.Errorf("locale %s: %w", locale, err)
		}
		r.locales[locale] = copies
		r.order = append(r.order, locale)
	}
	if _, ok := r.locales[DefaultLocale]; !ok {
		return nil, fmt.Errorf("the default locale %s has no copy", DefaultLocale)
	}
	slices.Sort(r.order)
	return r, nil
}

func (r *Renderer) Locales() []string {
	return r.order
}

func (r *Renderer) ResolveLocale(tag string) string {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	for rest := tag; rest != ""; {
		for _, known := range r.order {
			if strings.EqualFold(known, rest) {
				return known
			}
		}
		cut := strings.LastIndex(rest, "-")
		if cut < 0 {
			break
		}
		rest = rest[:cut]
	}
	if language, _, _ := strings.Cut(tag, "-"); language != "" {
		for _, known := range r.order {
			if base, _, _ := strings.Cut(known, "-"); strings.EqualFold(base, language) {
				return known
			}
		}
	}
	return DefaultLocale
}

func (r *Renderer) DefaultCopy(locale, purpose string) Copy {
	return r.locales[r.ResolveLocale(locale)].Purposes[purpose]
}

func (r *Renderer) SecurityNoticeCopy(locale, kind string) Copy {
	c := r.locales[r.ResolveLocale(locale)].SecurityNotice.Kinds[kind]
	return Copy{Subject: c.Subject, Heading: c.Heading, Body: c.Body}
}

func (r *Renderer) Render(m Message) (Rendered, error) {
	m.Preset = m.Copy.preset(m.Preset)
	v, err := r.view(m)
	if err != nil {
		return Rendered{}, err
	}
	return r.execute(m.Preset, r.text, v)
}

type Notice struct {
	Locale      string
	Branding    Branding
	Subject     string
	Heading     string
	Body        string
	ButtonLabel string
	Link        string
	Note        string
}

func (r *Renderer) RenderNotice(n Notice) (Rendered, error) {
	v, err := r.view(Message{
		Preset:   notice,
		Locale:   n.Locale,
		Branding: n.Branding,
		Link:     n.Link,
		Copy: Copy{
			Subject:     n.Subject,
			Preheader:   n.Body,
			Heading:     n.Heading,
			Body:        n.Body,
			ButtonLabel: n.ButtonLabel,
			SafetyNote:  n.Note,
		},
	})
	if err != nil {
		return Rendered{}, err
	}
	return r.execute(notice, r.text, v)
}

type SecurityNotice struct {
	Kind              string
	Locale            string
	Branding          Branding
	Email             string
	Provider          string
	Passkey           string
	RecoveryCodesLeft *int
	When              time.Time
	Browser           string
	OS                string
	IPAddress         string
	SupportURL        string
	ByAdministrator   bool
}

const whenLayout = "2006-01-02 15:04 UTC"

func (r *Renderer) RenderSecurityNotice(n SecurityNotice) (Rendered, error) {
	shared := r.locales[r.ResolveLocale(n.Locale)].SecurityNotice
	c, ok := shared.Kinds[n.Kind]
	if !ok {
		return Rendered{}, fmt.Errorf("security notice %q does not exist", n.Kind)
	}
	fill := strings.NewReplacer("{product}", n.Branding.ProductName, "{email}", n.Email, "{provider}", n.Provider)
	body := fill.Replace(c.Body)
	v, err := r.view(Message{
		Preset:   securityNotice,
		Locale:   n.Locale,
		Branding: n.Branding,
		Link:     n.SupportURL,
		Copy:     Copy{Subject: fill.Replace(c.Subject), Preheader: body, Heading: fill.Replace(c.Heading), Body: body},
	})
	if err != nil {
		return Rendered{}, err
	}
	reassurance, warning, warningSupport := shared.Reassurance, shared.Warning, shared.WarningSupport
	if n.ByAdministrator {
		reassurance, warning, warningSupport = shared.Administrator, shared.AdminWarning, shared.AdminSupport
		n.Browser, n.OS, n.IPAddress = "", "", ""
	}
	v.Reassurance, v.Warning = fill.Replace(reassurance), fill.Replace(warning)
	if n.SupportURL != "" {
		v.Warning, v.ButtonLabel = fill.Replace(warningSupport), shared.SupportLabel
	}
	device := n.Browser + n.OS
	if n.Browser != "" && n.OS != "" {
		device = strings.NewReplacer("{browser}", n.Browser, "{os}", n.OS).Replace(shared.DeviceOn)
	}
	rows := []Detail{{shared.Passkey, n.Passkey}, {shared.Device, device}, {shared.IPAddress, n.IPAddress}}
	if n.RecoveryCodesLeft != nil {
		rows = slices.Insert(rows, 1, Detail{shared.RecoveryCodesLeft, strconv.Itoa(*n.RecoveryCodesLeft)})
	}
	if !n.When.IsZero() {
		rows = slices.Insert(rows, len(rows)-2, Detail{shared.When, n.When.UTC().Format(whenLayout)})
	}
	v.Details = slices.DeleteFunc(rows, func(d Detail) bool { return blank(d.Value) })
	return r.execute(securityNotice, r.securityText, v)
}

func (r *Renderer) execute(preset Preset, textPart *template.Template, v view) (Rendered, error) {
	var html, text bytes.Buffer
	if err := r.html[preset].Execute(&html, v); err != nil {
		return Rendered{}, fmt.Errorf("render %s email: %w", preset, err)
	}
	if err := textPart.Execute(&text, v); err != nil {
		return Rendered{}, fmt.Errorf("render %s email text: %w", preset, err)
	}
	return Rendered{Subject: v.Subject, HTML: html.String(), Text: collapseBlankLines(text.String())}, nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func ValidColor(c string) bool {
	return hexColor.MatchString(c)
}

func (r *Renderer) view(m Message) (view, error) {
	if !ValidColor(m.Branding.BrandColor) {
		return view{}, fmt.Errorf("brand color %q is not #rrggbb", m.Branding.BrandColor)
	}
	if _, ok := r.html[m.Preset]; !ok {
		return view{}, fmt.Errorf("email preset %q does not exist", m.Preset)
	}
	code, link := m.Code, m.Link
	body, linkCaption := m.Copy.Body, m.Copy.LinkCaption
	switch m.Preset {
	case CodeOnly:
		link = ""
	case LinkOnly:
		code = ""
		body, linkCaption = m.Copy.LinkBody, m.Copy.LinkFallback
	}
	fill := strings.NewReplacer(
		"{product}", m.Branding.ProductName,
		"{minutes}", strconv.Itoa(m.Minutes),
	)
	subject := strings.ReplaceAll(fill.Replace(m.Copy.Subject), "{code}", code)
	width, height := FitLogo(m.Branding.Logo.Width, m.Branding.Logo.Height)
	dark := m.Branding.LogoDarkURL
	if dark == "" {
		dark = m.Branding.Logo.URL
	}
	return view{
		Lang:           r.ResolveLocale(m.Locale),
		Subject:        oneLine(subject),
		Preheader:      oneLine(fill.Replace(m.Copy.Preheader)),
		ProductName:    m.Branding.ProductName,
		LogoURL:        m.Branding.Logo.URL,
		LogoDarkURL:    dark,
		LogoWidth:      strconv.Itoa(width),
		LogoHeight:     strconv.Itoa(height),
		LogoLinkURL:    m.Branding.LogoLinkURL,
		Heading:        fill.Replace(m.Copy.Heading),
		Body:           fill.Replace(body),
		Code:           code,
		CodeCaption:    fill.Replace(m.Copy.CodeCaption),
		Link:           link,
		ButtonLabel:    fill.Replace(m.Copy.ButtonLabel),
		LinkCaption:    fill.Replace(linkCaption),
		ExpiryNote:     fill.Replace(m.Copy.ExpiryNote),
		SafetyNote:     fill.Replace(m.Copy.SafetyNote),
		FooterText:     m.Branding.FooterText,
		BrandColor:     m.Branding.BrandColor,
		BrandTextColor: ContrastColor(m.Branding.BrandColor),
	}, nil
}

func FitLogo(width, height int) (int, int) {
	if width <= 0 || height <= 0 {
		return 0, 0
	}
	scale := min(float64(LogoMaxWidth)/float64(width), float64(LogoMaxHeight)/float64(height), 1)
	return max(int(float64(width)*scale+0.5), 1), max(int(float64(height)*scale+0.5), 1)
}

func luminance(hex string) float64 {
	channel := func(i int) float64 {
		n, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		c := float64(n) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(1) + 0.7152*channel(3) + 0.0722*channel(5)
}

func ContrastColor(hex string) string {
	lum := luminance(hex)
	if (lum+0.05)/0.05 >= 1.05/(lum+0.05) {
		return "#111827"
	}
	return "#ffffff"
}

func BrandColorLegible(hex string) bool {
	return ValidColor(hex) && 1.05/(luminance(hex)+0.05) >= minBrandContrast
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

var blankRun = regexp.MustCompile(`\n{3,}`)

func collapseBlankLines(s string) string {
	return strings.TrimSpace(blankRun.ReplaceAllString(s, "\n\n")) + "\n"
}
