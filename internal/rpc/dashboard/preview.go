package dashboard

import (
	"context"
	"strings"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/branding"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const darkMediaQuery = "(prefers-color-scheme: dark)"

type PreviewServer struct {
	*Deps
}

var _ dashboardv1connect.PreviewServiceHandler = (*PreviewServer)(nil)

func (s *PreviewServer) PreviewEmail(ctx context.Context, req *dashboardv1.PreviewEmailRequest) (*dashboardv1.PreviewEmailResponse, error) {
	scope, _, err := s.projectNamed(ctx, resource.Branding, req.GetName(), Viewer)
	if err != nil {
		return nil, err
	}
	locale, err := branding.Locale(s.Renderer, req.GetLocale())
	if err != nil {
		return nil, err
	}
	brand, saved, err := s.Identities.Branding(ctx, scope.Project.ID)
	if err != nil {
		return nil, err
	}
	if req.HasBranding() {
		draft := req.GetBranding()
		if draft.HasProductName() && strings.TrimSpace(draft.GetProductName()) != "" {
			brand.ProductName = strings.TrimSpace(draft.GetProductName())
		}
		if draft.HasBrandColor() {
			if brand.BrandColor, err = branding.Color(draft.GetBrandColor()); err != nil {
				return nil, err
			}
		}
		if draft.HasFooterText() {
			brand.FooterText = strings.TrimSpace(draft.GetFooterText())
		}
		if draft.HasLogoLinkUri() {
			if brand.LogoLinkURL, err = branding.HTTPSURI(draft.GetLogoLinkUri(), "branding.logo_link_uri"); err != nil {
				return nil, err
			}
		}
	}
	var rendered emailtmpl.Rendered
	if req.GetPurpose() == adminv1.EmailPurpose_EMAIL_PURPOSE_SECURITY_NOTICE {
		rendered, err = s.securityNotice(req, locale, brand, identity.SupportLink(saved.SupportUri))
	} else {
		rendered, err = s.challengeEmail(ctx, req, scope.Project, locale, brand)
	}
	if err != nil {
		return nil, err
	}
	html := rendered.HTML
	if req.GetTheme() == dashboardv1.EmailTheme_EMAIL_THEME_DARK {
		html = strings.ReplaceAll(html, darkMediaQuery, "all")
	} else {
		html = strings.ReplaceAll(html, darkMediaQuery, "not all")
	}
	return dashboardv1.PreviewEmailResponse_builder{
		Subject: proto.String(rendered.Subject),
		Html:    proto.String(html),
		Text:    proto.String(rendered.Text),
	}.Build(), nil
}

func (s *PreviewServer) challengeEmail(ctx context.Context, req *dashboardv1.PreviewEmailRequest, project sqlc.Project, locale string, brand emailtmpl.Branding) (emailtmpl.Rendered, error) {
	purpose := wire.EnumText(req.GetPurpose())
	if purpose == "" {
		purpose = emailtmpl.Purposes[0]
	}
	policy, err := s.Identities.Policy(ctx, s.DB.Queries, project.ID)
	if err != nil {
		return emailtmpl.Rendered{}, err
	}
	preset := policy.EmailPreset
	if text := wire.EnumText(req.GetBranding().GetDefaultPreset()); text != "" {
		preset = text
	}
	if text := wire.EnumText(req.GetPreset()); text != "" {
		preset = text
	}
	copyText, err := s.Identities.Copy(ctx, project.ID, locale, purpose)
	if err != nil {
		return emailtmpl.Rendered{}, err
	}
	if req.HasTemplateCopy() {
		copyText = branding.Copy(req.GetTemplateCopy()).Merge(s.Renderer.DefaultCopy(locale, purpose))
	}
	return s.Renderer.Render(emailtmpl.Message{
		Preset:   emailtmpl.Preset(preset),
		Locale:   locale,
		Copy:     copyText,
		Branding: brand,
		Code:     branding.SampleCode(project),
		Link:     s.Config.PublicURL + branding.SampleLink,
		Minutes:  int(project.ChallengeLifetime.Minutes()),
	})
}

func (s *PreviewServer) securityNotice(req *dashboardv1.PreviewEmailRequest, locale string, brand emailtmpl.Branding, support string) (emailtmpl.Rendered, error) {
	kind := wire.EnumText(req.GetSecurityNoticeKind())
	if kind == "" {
		kind = emailtmpl.SecurityNotices[0]
	}
	if draft := req.GetBranding(); draft.HasSupportUri() {
		var err error
		if support, err = branding.HTTPSURI(draft.GetSupportUri(), "branding.support_uri"); err != nil {
			return emailtmpl.Rendered{}, err
		}
	}
	n := branding.SampleSecurityNotice(kind)
	n.Locale, n.Branding, n.When, n.SupportURL = locale, brand, s.Identities.Now(), support
	return s.Renderer.RenderSecurityNotice(n)
}

func (s *PreviewServer) ListSecurityNoticeCopies(ctx context.Context, req *dashboardv1.ListSecurityNoticeCopiesRequest) (*dashboardv1.ListSecurityNoticeCopiesResponse, error) {
	if _, _, err := s.projectNamed(ctx, resource.Project, req.GetParent(), Viewer); err != nil {
		return nil, err
	}
	locale, err := branding.Locale(s.Renderer, req.GetLocale())
	if err != nil {
		return nil, err
	}
	copies := make([]*dashboardv1.SecurityNoticeCopy, len(emailtmpl.SecurityNotices))
	for i, kind := range emailtmpl.SecurityNotices {
		copies[i] = wire.SecurityNoticeCopy(kind, locale, s.Renderer.SecurityNoticeCopy(locale, kind))
	}
	return dashboardv1.ListSecurityNoticeCopiesResponse_builder{SecurityNoticeCopies: copies}.Build(), nil
}
