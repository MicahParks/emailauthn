package identity

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	PurposeInvitation     = "invitation"
	PurposeSecurityNotice = "security_notice"
	noticePreset          = "notice"
)

func (s *Service) SendNotice(ctx context.Context, system sqlc.Project, to, purpose string, n emailtmpl.Notice) error {
	branding, _, err := s.Branding(ctx, system.ID)
	if err != nil {
		return err
	}
	n.Branding = branding
	rendered, err := s.renderer.RenderNotice(n)
	if err != nil {
		return err
	}
	err = s.SendEmail(ctx, system, Email{
		To:       to,
		Purpose:  purpose,
		Preset:   noticePreset,
		Locale:   n.Locale,
		Link:     n.Link,
		Rendered: rendered,
	})
	if err != nil {
		return fmt.Errorf("send notice: %w", err)
	}
	return nil
}

func MaskEmail(address string) string {
	local, domain, found := strings.Cut(address, "@")
	if !found || local == "" {
		return "•••"
	}
	_, size := utf8.DecodeRuneInString(local)
	return local[:size] + "•••@" + domain
}

var userAgentSystems = []struct{ token, name string }{
	{"iPhone", "iOS"},
	{"iPod", "iOS"},
	{"iPad", "iPadOS"},
	{"Android", "Android"},
	{"CrOS", "ChromeOS"},
	{"Windows", "Windows"},
	{"Macintosh", "macOS"},
	{"Mac OS X", "macOS"},
	{"Linux", "Linux"},
	{"X11", "Linux"},
}

var userAgentBrowsers = []struct{ token, name string }{
	{"Edg/", "Edge"},
	{"EdgA/", "Edge"},
	{"EdgiOS/", "Edge"},
	{"OPR/", "Opera"},
	{"OPT/", "Opera"},
	{"SamsungBrowser/", "Samsung Internet"},
	{"Firefox/", "Firefox"},
	{"FxiOS/", "Firefox"},
	{"CriOS/", "Chrome"},
	{"Chrome/", "Chrome"},
	{"Chromium/", "Chrome"},
	{"Version/", "Safari"},
}

func userAgentDevice(userAgent string) (browser, system string) {
	for _, known := range userAgentSystems {
		if strings.Contains(userAgent, known.token) {
			system = known.name
			break
		}
	}
	if !strings.HasPrefix(userAgent, "Mozilla/") {
		return "", system
	}
	for _, known := range userAgentBrowsers {
		if strings.Contains(userAgent, known.token) {
			if known.name == "Safari" && !strings.Contains(userAgent, "Safari/") {
				continue
			}
			return known.name, system
		}
	}
	return "", system
}

func HTTPSLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

func SupportLink(raw string) string {
	if !HTTPSLink(raw) {
		return ""
	}
	return raw
}

func noticeOrigin(c Caller) (browser, system, ip string) {
	browser, system = userAgentDevice(c.Origin.UserAgent)
	if c.Trusted && browser == "" {
		return "", "", ""
	}
	if c.Origin.IP != nil {
		ip = c.Origin.IP.String()
	}
	return browser, system, ip
}

func byStaff(c Caller) bool {
	switch c.Origin.Actor.Kind {
	case securitylog.ActorAccount, securitylog.ActorPersonalToken, securitylog.ActorBootstrapToken:
		return !c.Project.System
	}
	return false
}

func noticeEnabled(policy sqlc.SignInPolicy, kind string) bool {
	if kind == emailtmpl.NewDevice {
		return policy.NewDeviceNotices
	}
	return policy.SecurityNotices
}

func (s *Service) queueSecurityNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, to, locale string, n emailtmpl.SecurityNotice) (*Outbound, error) {
	if to == "" {
		return nil, nil
	}
	policy, err := s.Policy(ctx, q, c.Project.ID)
	if err != nil {
		return nil, err
	}
	if !noticeEnabled(policy, n.Kind) {
		return nil, nil
	}
	if !c.Project.System {
		suppressed, err := q.IsSuppressed(ctx, sqlc.IsSuppressedParams{ProjectID: c.Project.ID, Email: to})
		if err != nil {
			return nil, fmt.Errorf("check suppression list: %w", err)
		}
		if suppressed {
			return nil, nil
		}
	}
	branding, row, err := s.branding(ctx, q, c.Project.ID)
	if err != nil {
		return nil, err
	}
	n.Locale, n.Branding, n.When, n.SupportURL = locale, branding, s.now(), SupportLink(row.SupportUri)
	n.Browser, n.OS, n.IPAddress = noticeOrigin(c)
	n.ByAdministrator = byStaff(c)
	rendered, err := s.renderer.RenderSecurityNotice(n)
	if err != nil {
		return nil, err
	}
	return s.queue(ctx, q, c.Project, sqlc.CreateEmailMessageParams{
		ID:        uuid.NewV7(),
		ProjectID: c.Project.ID,
		EndUserID: &user.ID,
		ToAddress: to,
		Purpose:   PurposeSecurityNotice,
		Preset:    noticePreset,
		Locale:    s.renderer.ResolveLocale(locale),
	}, rendered, "", "", &user, &c)
}

func (s *Service) QueuePasswordChangedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.PasswordChanged})
}

func (s *Service) QueuePasswordRemovedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.PasswordRemoved})
}

func (s *Service) QueueEmailAddedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, address string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.EmailAdded, Email: MaskEmail(address)})
}

func (s *Service) QueueEmailRemovedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, address string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.EmailRemoved, Email: MaskEmail(address)})
}

func (s *Service) QueuePrimaryEmailChangedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, previous, current string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, previous, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.PrimaryEmailChanged, Email: MaskEmail(current)})
}

func (s *Service) QueueEmailChangedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, previous, current string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, previous, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.EmailChanged, Email: MaskEmail(current)})
}

func (s *Service) QueueTOTPEnrolledNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.TOTPEnrolled})
}

func (s *Service) QueueTOTPRemovedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.TOTPRemoved})
}

func (s *Service) QueueRecoveryCodeUsedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string, remaining int) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.RecoveryCodeUsed, RecoveryCodesLeft: &remaining})
}

func (s *Service) QueueRecoveryCodesRegeneratedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.RecoveryCodesRegenerated})
}

func (s *Service) QueuePasskeyAddedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, displayName string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.PasskeyAdded, Passkey: displayName})
}

func (s *Service) QueuePasskeyRemovedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, displayName string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.PasskeyRemoved, Passkey: displayName})
}

func (s *Service) QueueSocialLinkedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, provider string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.SocialLinked, Provider: provider})
}

func (s *Service) QueueSocialUnlinkedNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, provider string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.SocialUnlinked, Provider: provider})
}

func (s *Service) QueueNewDeviceNotice(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale string) (*Outbound, error) {
	return s.queueSecurityNotice(ctx, q, c, user, user.Email, locale, emailtmpl.SecurityNotice{Kind: emailtmpl.NewDevice})
}

func (s *Service) QueueInvitationEmail(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, locale, link string) (*Outbound, error) {
	if !c.Project.System {
		suppressed, err := q.IsSuppressed(ctx, sqlc.IsSuppressedParams{ProjectID: c.Project.ID, Email: user.Email})
		if err != nil {
			return nil, fmt.Errorf("check suppression list: %w", err)
		}
		if suppressed {
			return nil, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED,
				"%s is on this project's suppression list after a bounce or a complaint", user.Email)
		}
	}
	branding, _, err := s.branding(ctx, q, c.Project.ID)
	if err != nil {
		return nil, err
	}
	templateCopy, err := s.templateCopy(ctx, q, c.Project.ID, locale, PurposeInvitation)
	if err != nil {
		return nil, err
	}
	rendered, err := s.renderer.Render(emailtmpl.Message{
		Preset:   emailtmpl.LinkOnly,
		Locale:   locale,
		Copy:     templateCopy,
		Branding: branding,
		Link:     link,
	})
	if err != nil {
		return nil, err
	}
	return s.queue(ctx, q, c.Project, sqlc.CreateEmailMessageParams{
		ID:        uuid.NewV7(),
		ProjectID: c.Project.ID,
		EndUserID: &user.ID,
		ToAddress: user.Email,
		Purpose:   PurposeInvitation,
		Preset:    string(emailtmpl.LinkOnly),
		Locale:    s.renderer.ResolveLocale(locale),
	}, rendered, "", link, &user, &c)
}
