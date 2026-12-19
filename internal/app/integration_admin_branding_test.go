//go:build integration

package app_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminBranding(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	name := w.project + "/branding"
	copyName := w.project + "/templateCopies/en.sign_in"
	brandings := func(c *connect.Client) adminv1connect.BrandingServiceClient {
		return adminv1connect.NewBrandingServiceClient(c)
	}
	owner := brandings(callers.bootstrap)

	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := brandings(c).GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
		"update": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := brandings(c).UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
				Branding:   adminv1.Branding_builder{Name: proto.String(name), FooterText: proto.String("By " + label)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"footer_text"}},
			}.Build())
			return err
		}},
		"upload logo": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := brandings(c).UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{
				Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_DARK.Enum(), Content: logoPNG(t, 400, 96),
			}.Build())
			return err
		}},
		"delete logo": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := brandings(c).DeleteLogo(h.ctx, adminv1.DeleteLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_DARK.Enum()}.Build())
			return err
		}},
		"list copies": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := brandings(c).ListTemplateCopies(h.ctx, adminv1.ListTemplateCopiesRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"update copy": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := brandings(c).UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{
				TemplateCopy: adminv1.TemplateCopy_builder{Name: proto.String(copyName), Heading: proto.String("Hello from " + label)}.Build(),
			}.Build())
			return err
		}},
		"delete copy": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := brandings(c).DeleteTemplateCopy(h.ctx, adminv1.DeleteTemplateCopyRequest_builder{Name: proto.String(copyName)}.Build())
			return err
		}},
	})
	h.wantActors("branding.updated", callers, adminRole)

	updated, err := owner.UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
		Branding: adminv1.Branding_builder{
			Name:        proto.String(name),
			ProductName: proto.String("Acme"),
			TermsUri:    proto.String("https://acme.example.com/terms"),
			PrivacyUri:  proto.String("https://acme.example.com/privacy"),
			SupportUri:  proto.String("https://acme.example.com/help"),
		}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_name", "terms_uri", "privacy_uri", "support_uri"}},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if b := updated.GetBranding(); b.GetProductName() != "Acme" || b.GetTermsUri() != "https://acme.example.com/terms" || b.GetSupportUri() != "https://acme.example.com/help" {
		t.Fatalf("updated %v", b)
	}

	refusals := map[string]*adminv1.UpdateBrandingRequest{
		"an http terms link": adminv1.UpdateBrandingRequest_builder{
			Branding:   adminv1.Branding_builder{Name: proto.String(name), TermsUri: proto.String("http://acme.example.com/terms")}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"terms_uri"}},
		}.Build(),
		"a support link with a password": adminv1.UpdateBrandingRequest_builder{
			Branding:   adminv1.Branding_builder{Name: proto.String(name), SupportUri: proto.String("https://help:hunter2@acme.example.com/help")}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"support_uri"}},
		}.Build(),
		"a white brand color": adminv1.UpdateBrandingRequest_builder{
			Branding:   adminv1.Branding_builder{Name: proto.String(name), BrandColor: proto.String("#ffffff")}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"brand_color"}},
		}.Build(),
		"the sign-in policy's default_preset": adminv1.UpdateBrandingRequest_builder{
			Branding:   adminv1.Branding_builder{Name: proto.String(name)}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"default_preset"}},
		}.Build(),
	}
	for label, req := range refusals {
		t.Run(label, func(t *testing.T) {
			_, err := owner.UpdateBranding(h.ctx, req)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}

	icons := map[string]struct {
		content []byte
		ok      bool
	}{
		"a square PNG":    {content: logoPNG(t, 64, 64), ok: true},
		"a wide PNG":      {content: logoPNG(t, 128, 64)},
		"a tiny PNG":      {content: logoPNG(t, 16, 16)},
		"not an image":    {content: []byte("<svg/>")},
		"an oversize PNG": {content: logoPNG(t, 600, 600)},
	}
	for label, tc := range icons {
		t.Run(label, func(t *testing.T) {
			got, err := owner.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_ICON.Enum(), Content: tc.content}.Build())
			if !tc.ok {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
				return
			}
			if err != nil || !strings.Contains(got.GetBranding().GetIconUri(), "/assets/logo/") {
				t.Fatalf("uploaded %v (%v), want an icon URI", got.GetBranding(), err)
			}
		})
	}
	config, err := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), "").config.GetProjectConfig(h.ctx, &emailauthnv1.GetProjectConfigRequest{})
	if err != nil || config.GetProjectConfig().GetIconUri() == "" {
		t.Fatalf("the project config's icon = %q (%v), want the uploaded icon", config.GetProjectConfig().GetIconUri(), err)
	}

	copies, err := owner.ListTemplateCopies(h.ctx, adminv1.ListTemplateCopiesRequest_builder{Parent: proto.String(w.project), Locale: proto.String("en")}.Build())
	if err != nil || len(copies.GetTemplateCopies()) == 0 || len(copies.GetTemplateCopies()) != len(copies.GetDefaultCopies()) {
		t.Fatalf("listed %d copies and %d defaults (%v)", len(copies.GetTemplateCopies()), len(copies.GetDefaultCopies()), err)
	}
	_, err = owner.ListTemplateCopies(h.ctx, adminv1.ListTemplateCopiesRequest_builder{Parent: proto.String(w.project), Locale: proto.String("xx")}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
}

func TestAdminLogoHashes(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	c := h.bearer(bootstrapToken)
	brandings := adminv1connect.NewBrandingServiceClient(c)
	name := w.project + "/branding"
	sum := func(content []byte) string {
		digest := sha256.Sum256(content)
		return hex.EncodeToString(digest[:])
	}

	none, err := brandings.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || none.GetBranding().GetLogoSha256() != "" || none.GetBranding().GetLogoDarkSha256() != "" || none.GetBranding().GetIconSha256() != "" {
		t.Fatalf("got %v (%v), want no hashes without logos", none.GetBranding(), err)
	}
	light, dark, icon := logoPNG(t, 300, 60), logoPNG(t, 320, 64), logoPNG(t, 64, 64)
	upload := func(variant adminv1.LogoVariant, content []byte) *adminv1.Branding {
		t.Helper()
		r, err := brandings.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{Name: proto.String(name), Variant: variant.Enum(), Content: content}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return r.GetBranding()
	}
	upload(adminv1.LogoVariant_LOGO_VARIANT_DARK, dark)
	onlyDark, err := brandings.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || onlyDark.GetBranding().GetLogoSha256() != "" || onlyDark.GetBranding().GetLogoDarkSha256() != sum(dark) {
		t.Fatalf("got %v (%v), want only the dark logo's hash", onlyDark.GetBranding(), err)
	}
	upload(adminv1.LogoVariant_LOGO_VARIANT_LIGHT, light)
	b := upload(adminv1.LogoVariant_LOGO_VARIANT_ICON, icon)
	if b.GetLogoSha256() != sum(light) || b.GetLogoDarkSha256() != sum(dark) || b.GetIconSha256() != sum(icon) {
		t.Fatalf("hashes %s %s %s, want each logo's SHA-256", b.GetLogoSha256(), b.GetLogoDarkSha256(), b.GetIconSha256())
	}
	_, err = brandings.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_ICON.Enum(), Content: icon, ContentType: proto.String("image/jpeg")}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = brandings.DeleteLogo(h.ctx, adminv1.DeleteLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_ICON.Enum(), Etag: proto.String(onlyDark.GetBranding().GetEtag())}.Build())
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("removing the icon with a stale etag got %v, want aborted", err)
	}
	removed, err := brandings.DeleteLogo(h.ctx, adminv1.DeleteLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_ICON.Enum(), Etag: proto.String(b.GetEtag())}.Build())
	if err != nil || removed.GetBranding().GetIconSha256() != "" || removed.GetBranding().GetIconUri() != "" {
		t.Fatalf("removing the icon got %v (%v)", removed.GetBranding(), err)
	}

	clients := adminv1connect.NewOidcClientServiceClient(c)
	created, err := clients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
		Parent: proto.String(w.project),
		OidcClient: adminv1.OidcClient_builder{
			DisplayName:  proto.String("Web"),
			Kind:         adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL.Enum(),
			RedirectUris: []string{"https://app.example.com/callback"},
		}.Build(),
	}.Build())
	if err != nil || created.GetOidcClient().GetLogoSha256() != "" {
		t.Fatalf("created %v (%v), want no logo hash", created.GetOidcClient(), err)
	}
	logo := logoPNG(t, 48, 48)
	uploaded, err := clients.UploadOidcClientLogo(h.ctx, adminv1.UploadOidcClientLogoRequest_builder{Name: proto.String(created.GetOidcClient().GetName()), Content: logo}.Build())
	if err != nil || uploaded.GetOidcClient().GetLogoSha256() != sum(logo) || uploaded.GetOidcClient().GetEtag() == created.GetOidcClient().GetEtag() {
		t.Fatalf("uploaded %v (%v), want the logo's SHA-256 and a new etag", uploaded.GetOidcClient(), err)
	}
	listed, err := clients.ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(listed.GetOidcClients()) != 1 || listed.GetOidcClients()[0].GetLogoSha256() != sum(logo) {
		t.Fatalf("listed %v (%v)", listed.GetOidcClients(), err)
	}
}
