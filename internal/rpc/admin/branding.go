package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"unicode/utf8"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/branding"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxFooterText  = 300
	maxCopyString  = 600
	maxCopySubject = 150
	maxLogoPixels  = 4000
	minIconPixels  = 32
	maxIconPixels  = 512
)

type BrandingServer struct {
	adminv1connect.UnimplementedBrandingServiceHandler
	Deps *Deps
}

var _ adminv1connect.BrandingServiceHandler = (*BrandingServer)(nil)

func (s *BrandingServer) branding(ctx context.Context, scope Scope) (*adminv1.Branding, error) {
	rendered, row, err := s.Deps.Identities.Branding(ctx, scope.Project.ID)
	if err != nil {
		return nil, err
	}
	versions, err := s.Deps.DB.ListLogoVersions(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list logos: %w", err)
	}
	logos := wire.BrandingLogos{SHA256: map[string][]byte{}}
	for _, v := range versions {
		logos.SHA256[v.Variant] = v.Sha256
		if v.Variant == "icon" {
			logos.IconURI = s.Deps.Identities.LogoURL(scope.Project.ID, "icon", v.Version)
		}
	}
	return wire.AdminBranding(row, rendered, logos), nil
}

func lockBranding(ctx context.Context, q *sqlc.Queries, scope Scope, etag string) (sqlc.Branding, error) {
	current, err := q.GetBrandingForUpdate(ctx, scope.Project.ID)
	if err != nil {
		return sqlc.Branding{}, fmt.Errorf("lock branding: %w", err)
	}
	return current, checkEtag("branding", etag, current.UpdatedAt)
}

func touchBranding(ctx context.Context, q *sqlc.Queries, scope Scope) error {
	if _, err := q.UpdateBranding(ctx, sqlc.UpdateBrandingParams{ProjectID: scope.Project.ID}); err != nil {
		return fmt.Errorf("touch branding: %w", err)
	}
	return nil
}

func (s *BrandingServer) GetBranding(ctx context.Context, req *adminv1.GetBrandingRequest) (*adminv1.GetBrandingResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Branding, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	out, err := s.branding(ctx, scope)
	if err != nil {
		return nil, err
	}
	return adminv1.GetBrandingResponse_builder{Branding: out, LogoRequirements: wire.AdminLogoRequirements()}.Build(), nil
}

func brandingFields(in *adminv1.Branding, paths []string) (sqlc.UpdateBrandingParams, error) {
	var params sqlc.UpdateBrandingParams
	uri := func(raw, path string) (*string, error) {
		value, err := branding.HTTPSURI(raw, path)
		return &value, err
	}
	for _, path := range paths {
		var err error
		switch path {
		case "product_name":
			var name string
			name, err = field.RequiredDisplayName(in.GetProductName(), path)
			params.ProductName = &name
		case "brand_color":
			var color string
			color, err = branding.Color(in.GetBrandColor())
			params.BrandColor = &color
		case "logo_link_uri":
			params.LogoLinkUri, err = uri(in.GetLogoLinkUri(), path)
		case "terms_uri":
			params.TermsUri, err = uri(in.GetTermsUri(), path)
		case "privacy_uri":
			params.PrivacyUri, err = uri(in.GetPrivacyUri(), path)
		case "support_uri":
			params.SupportUri, err = uri(in.GetSupportUri(), path)
		case "footer_text":
			footer := strings.TrimSpace(in.GetFooterText())
			if utf8.RuneCountInString(footer) > maxFooterText {
				err = apierr.InvalidArgument("the footer text is longer than %d characters", maxFooterText)
			}
			params.FooterText = &footer
		}
		if err != nil {
			return params, err
		}
	}
	return params, nil
}

func (s *BrandingServer) UpdateBranding(ctx context.Context, req *adminv1.UpdateBrandingRequest) (*adminv1.UpdateBrandingResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Branding, "branding.name", req.GetBranding().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, "product_name", "brand_color", "logo_link_uri", "footer_text", "terms_uri", "privacy_uri", "support_uri"); err != nil {
		return nil, err
	}
	params, err := brandingFields(req.GetBranding(), paths)
	if err != nil {
		return nil, err
	}
	params.ProjectID = scope.Project.ID
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockBranding(ctx, q, scope, req.GetBranding().GetEtag()); err != nil {
			return err
		}
		if _, err := q.UpdateBranding(ctx, params); err != nil {
			return fmt.Errorf("update branding: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: brandingTarget(scope, "branding", ""),
			Detail: map[string]any{"fields": paths},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.branding(ctx, scope)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateBrandingResponse_builder{Branding: out}.Build(), nil
}

func (s *BrandingServer) ResetBranding(ctx context.Context, req *adminv1.ResetBrandingRequest) (*adminv1.ResetBrandingResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Branding, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		project, err := q.GetProject(ctx, scope.Project.ID)
		if err != nil {
			return fmt.Errorf("load project: %w", err)
		}
		if _, err := lockBranding(ctx, q, scope, req.GetEtag()); err != nil {
			return err
		}
		if _, err := q.ResetBranding(ctx, sqlc.ResetBrandingParams{ProjectID: scope.Project.ID, ProductName: project.DisplayName}); err != nil {
			return fmt.Errorf("reset branding: %w", err)
		}
		logos, err := q.DeleteLogos(ctx, scope.Project.ID)
		if err != nil {
			return fmt.Errorf("delete logos: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: brandingTarget(scope, "branding", ""),
			Detail: map[string]any{"change": "reset", "logos_removed": logos},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.branding(ctx, scope)
	if err != nil {
		return nil, err
	}
	return adminv1.ResetBrandingResponse_builder{Branding: out}.Build(), nil
}

func brandingTarget(scope Scope, kind, label string) securitylog.Target {
	return securitylog.Target{Type: kind, Label: label, Resource: resource.Format(resource.Branding, scope.Project.ID)}
}

func logoVariant(v adminv1.LogoVariant) (string, error) {
	switch v {
	case adminv1.LogoVariant_LOGO_VARIANT_LIGHT:
		return "light", nil
	case adminv1.LogoVariant_LOGO_VARIANT_DARK:
		return "dark", nil
	case adminv1.LogoVariant_LOGO_VARIANT_ICON:
		return "icon", nil
	}
	return "", apierr.InvalidArgument("variant is required: light, dark, or icon")
}

type logoImage struct {
	contentType   string
	width, height int
}

func checkLogo(variant string, content []byte) (logoImage, error) {
	if len(content) == 0 || len(content) > emailtmpl.LogoMaxBytes {
		return logoImage{}, apierr.InvalidArgument("a logo is at most %d KB", emailtmpl.LogoMaxBytes>>10)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return logoImage{}, apierr.InvalidArgument("the file is not a PNG or JPEG image; email clients do not show SVG or WebP")
	}
	img := logoImage{contentType: "image/" + format, width: cfg.Width, height: cfg.Height}
	if !slices.Contains(emailtmpl.LogoContentTypes, img.contentType) {
		return logoImage{}, apierr.InvalidArgument("the file is %s; a logo is a PNG or JPEG", format)
	}
	if variant == "icon" {
		if img.contentType != "image/png" || img.width != img.height || img.width < minIconPixels || img.width > maxIconPixels {
			return logoImage{}, apierr.InvalidArgument("an icon is a square PNG of %d to %d pixels; this is a %d×%d %s", minIconPixels, maxIconPixels, img.width, img.height, format)
		}
		return img, nil
	}
	if img.width > maxLogoPixels || img.height > maxLogoPixels {
		return logoImage{}, apierr.InvalidArgument("the image is %d×%d; a logo is at most %d pixels on a side", img.width, img.height, maxLogoPixels)
	}
	return img, nil
}

func (s *BrandingServer) UploadLogo(ctx context.Context, req *adminv1.UploadLogoRequest) (*adminv1.UploadLogoResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Branding, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	variant, err := logoVariant(req.GetVariant())
	if err != nil {
		return nil, err
	}
	img, err := checkLogo(variant, req.GetContent())
	if err != nil {
		return nil, err
	}
	if declared := strings.TrimSpace(req.GetContentType()); declared != "" && declared != img.contentType {
		return nil, apierr.InvalidArgument("content_type is %s, but the content is %s", declared, img.contentType)
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockBranding(ctx, q, scope, req.GetEtag()); err != nil {
			return err
		}
		if err := q.UpsertLogo(ctx, sqlc.UpsertLogoParams{
			ProjectID: scope.Project.ID, Variant: variant, Content: req.GetContent(), ContentType: img.contentType,
			Width: int32(img.width), Height: int32(img.height),
		}); err != nil {
			return fmt.Errorf("store logo: %w", err)
		}
		if err := touchBranding(ctx, q, scope); err != nil {
			return err
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: brandingTarget(scope, "logo", variant),
			Detail: map[string]any{"logo": variant, "change": "uploaded", "width": img.width, "height": img.height},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.branding(ctx, scope)
	if err != nil {
		return nil, err
	}
	return adminv1.UploadLogoResponse_builder{Branding: out}.Build(), nil
}

func (s *BrandingServer) DeleteLogo(ctx context.Context, req *adminv1.DeleteLogoRequest) (*adminv1.DeleteLogoResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Branding, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	variant, err := logoVariant(req.GetVariant())
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockBranding(ctx, q, scope, req.GetEtag()); err != nil {
			return err
		}
		if err := q.DeleteLogo(ctx, sqlc.DeleteLogoParams{ProjectID: scope.Project.ID, Variant: variant}); err != nil {
			return fmt.Errorf("delete logo: %w", err)
		}
		if err := touchBranding(ctx, q, scope); err != nil {
			return err
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: brandingTarget(scope, "logo", variant),
			Detail: map[string]any{"logo": variant, "change": "removed"},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.branding(ctx, scope)
	if err != nil {
		return nil, err
	}
	return adminv1.DeleteLogoResponse_builder{Branding: out}.Build(), nil
}

func (s *BrandingServer) ListTemplateCopies(ctx context.Context, req *adminv1.ListTemplateCopiesRequest) (*adminv1.ListTemplateCopiesResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	locale, err := branding.Locale(s.Deps.Renderer, req.GetLocale())
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListTemplateCopies(ctx, sqlc.ListTemplateCopiesParams{ProjectID: scope.Project.ID, Locale: locale})
	if err != nil {
		return nil, fmt.Errorf("list template copies: %w", err)
	}
	custom := map[string]emailtmpl.Copy{}
	for _, row := range rows {
		var stored emailtmpl.Copy
		if err := json.Unmarshal(row.Strings, &stored); err != nil {
			return nil, fmt.Errorf("decode template copy: %w", err)
		}
		custom[row.Purpose] = stored
	}
	copies := make([]*adminv1.TemplateCopy, len(emailtmpl.Purposes))
	builtIn := make([]*adminv1.TemplateCopy, len(emailtmpl.Purposes))
	for i, purpose := range emailtmpl.Purposes {
		name := copyName(scope, locale, purpose)
		defaults := s.Deps.Renderer.DefaultCopy(locale, purpose)
		stored := custom[purpose].Without(defaults)
		copies[i] = wire.AdminTemplateCopy(name, locale, purpose, stored.Merge(defaults), !stored.Empty())
		builtIn[i] = wire.AdminTemplateCopy(name, locale, purpose, defaults, false)
	}
	return adminv1.ListTemplateCopiesResponse_builder{
		TemplateCopies: copies,
		Locales:        s.Deps.Renderer.Locales(),
		DefaultCopies:  builtIn,
	}.Build(), nil
}

func copyName(scope Scope, locale, purpose string) string {
	return resource.Format(resource.TemplateCopy, scope.Project.ID, locale+"."+purpose)
}

func (s *BrandingServer) copyKey(name string) (locale, purpose string, err error) {
	locale, purpose, found := strings.Cut(name, ".")
	if !found || !slices.Contains(emailtmpl.Purposes, purpose) {
		return "", "", apierr.InvalidArgument("a template copy is named {locale}.{purpose}, such as en.sign_in")
	}
	locale, err = branding.Locale(s.Deps.Renderer, locale)
	return locale, purpose, err
}

func copyTarget(scope Scope, locale, purpose string) securitylog.Target {
	return securitylog.Target{Type: "template_copy", Label: locale + " " + purpose, Resource: copyName(scope, locale, purpose)}
}

func (s *BrandingServer) UpdateTemplateCopy(ctx context.Context, req *adminv1.UpdateTemplateCopyRequest) (*adminv1.UpdateTemplateCopyResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.TemplateCopy, "template_copy.name", req.GetTemplateCopy().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	locale, purpose, err := s.copyKey(ids[1].Text)
	if err != nil {
		return nil, err
	}
	custom := branding.Copy(req.GetTemplateCopy())
	if utf8.RuneCountInString(custom.Subject) > maxCopySubject {
		return nil, apierr.InvalidArgument("the subject is longer than %d characters", maxCopySubject)
	}
	for path, value := range map[string]string{
		"preheader": custom.Preheader, "heading": custom.Heading, "body": custom.Body, "link_body": custom.LinkBody,
		"code_caption": custom.CodeCaption, "button_label": custom.ButtonLabel, "link_caption": custom.LinkCaption,
		"link_fallback": custom.LinkFallback, "expiry_note": custom.ExpiryNote, "safety_note": custom.SafetyNote,
	} {
		if utf8.RuneCountInString(value) > maxCopyString {
			return nil, apierr.InvalidArgument("%s is longer than %d characters", field.Label(path), maxCopyString)
		}
	}
	defaults := s.Deps.Renderer.DefaultCopy(locale, purpose)
	custom = custom.Without(defaults)
	raw, err := json.Marshal(custom)
	if err != nil {
		return nil, fmt.Errorf("encode template copy: %w", err)
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if custom.Empty() {
			if err := q.DeleteTemplateCopy(ctx, sqlc.DeleteTemplateCopyParams{ProjectID: scope.Project.ID, Locale: locale, Purpose: purpose}); err != nil {
				return fmt.Errorf("delete template copy: %w", err)
			}
		} else if _, err := q.UpsertTemplateCopy(ctx, sqlc.UpsertTemplateCopyParams{ProjectID: scope.Project.ID, Locale: locale, Purpose: purpose, Strings: raw}); err != nil {
			return fmt.Errorf("store template copy: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: copyTarget(scope, locale, purpose),
			Detail: map[string]any{"locale": locale, "purpose": purpose, "change": "updated"},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateTemplateCopyResponse_builder{
		TemplateCopy: wire.AdminTemplateCopy(copyName(scope, locale, purpose), locale, purpose, custom.Merge(defaults), !custom.Empty()),
	}.Build(), nil
}

func (s *BrandingServer) DeleteTemplateCopy(ctx context.Context, req *adminv1.DeleteTemplateCopyRequest) (*adminv1.DeleteTemplateCopyResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.TemplateCopy, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	locale, purpose, err := s.copyKey(ids[1].Text)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if err := q.DeleteTemplateCopy(ctx, sqlc.DeleteTemplateCopyParams{ProjectID: scope.Project.ID, Locale: locale, Purpose: purpose}); err != nil {
			return fmt.Errorf("delete template copy: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_BRANDING_UPDATED,
			Target: copyTarget(scope, locale, purpose),
			Detail: map[string]any{"locale": locale, "purpose": purpose, "change": "reset"},
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteTemplateCopyResponse{}, nil
}
