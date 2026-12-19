package branding

import (
	"net/url"
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
)

const (
	SampleLink   = "/?sample-link"
	sampleDigits = "4938172056"

	sampleAddress           = "ana@example.com"
	sampleProvider          = "Google"
	samplePasskey           = "MacBook Pro"
	sampleRecoveryCodesLeft = 7
	sampleBrowser           = "Safari"
	sampleOS                = "macOS"
	sampleIPAddress         = "203.0.113.7"
)

func SampleCode(project sqlc.Project) string {
	return sampleDigits[:project.CodeLength]
}

func SampleSecurityNotice(kind string) emailtmpl.SecurityNotice {
	n := emailtmpl.SecurityNotice{
		Kind:      kind,
		Email:     identity.MaskEmail(sampleAddress),
		Provider:  sampleProvider,
		Browser:   sampleBrowser,
		OS:        sampleOS,
		IPAddress: sampleIPAddress,
	}
	switch kind {
	case emailtmpl.PasskeyAdded, emailtmpl.PasskeyRemoved:
		n.Passkey = samplePasskey
	case emailtmpl.RecoveryCodeUsed:
		left := sampleRecoveryCodesLeft
		n.RecoveryCodesLeft = &left
	}
	return n
}

func Color(raw string) (string, error) {
	color := strings.ToLower(strings.TrimSpace(raw))
	if !emailtmpl.ValidColor(color) {
		return "", apierr.InvalidArgument("the brand color %q must be #rrggbb", raw)
	}
	if !emailtmpl.BrandColorLegible(color) {
		return "", apierr.InvalidArgument("the brand color %s is too close to white to see on the email's white card", color)
	}
	return color, nil
}

func HTTPSURI(raw, path string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if u, err := url.Parse(raw); err == nil && u.User != nil {
		return "", apierr.InvalidArgument("%s cannot carry a username or password", field.Label(path))
	}
	if !identity.HTTPSLink(raw) || len(raw) > redirect.MaxLength {
		return "", apierr.InvalidArgument("%s must be an https URL", field.Label(path))
	}
	return raw, nil
}

func Locale(renderer *emailtmpl.Renderer, raw string) (string, error) {
	if raw == "" {
		return emailtmpl.DefaultLocale, nil
	}
	if !slices.Contains(renderer.Locales(), raw) {
		return "", apierr.InvalidArgument("locale %q is not one of %s", raw, strings.Join(renderer.Locales(), ", "))
	}
	return raw, nil
}

type CopySource interface {
	GetSubject() string
	GetPreheader() string
	GetHeading() string
	GetBody() string
	GetLinkBody() string
	GetCodeCaption() string
	GetButtonLabel() string
	GetLinkCaption() string
	GetLinkFallback() string
	GetExpiryNote() string
	GetSafetyNote() string
}

func Copy(c CopySource) emailtmpl.Copy {
	return emailtmpl.Copy{
		Subject:      strings.TrimSpace(c.GetSubject()),
		Preheader:    strings.TrimSpace(c.GetPreheader()),
		Heading:      strings.TrimSpace(c.GetHeading()),
		Body:         strings.TrimSpace(c.GetBody()),
		LinkBody:     strings.TrimSpace(c.GetLinkBody()),
		CodeCaption:  strings.TrimSpace(c.GetCodeCaption()),
		ButtonLabel:  strings.TrimSpace(c.GetButtonLabel()),
		LinkCaption:  strings.TrimSpace(c.GetLinkCaption()),
		LinkFallback: strings.TrimSpace(c.GetLinkFallback()),
		ExpiryNote:   strings.TrimSpace(c.GetExpiryNote()),
		SafetyNote:   strings.TrimSpace(c.GetSafetyNote()),
	}
}
