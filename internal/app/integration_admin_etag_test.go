//go:build integration

package app_test

import (
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

type etagged struct {
	get    func() (string, error)
	update func(etag string) (string, error)
	remove func(etag string) error
}

func mask(paths ...string) *fieldmaskpb.FieldMask {
	return &fieldmaskpb.FieldMask{Paths: paths}
}

func wantStale(t *testing.T, err error) {
	t.Helper()
	wantReason(t, err, connect.CodeAborted, emailauthnv1.ErrorReason_ERROR_REASON_ETAG_MISMATCH)
}

func checkEtags(t *testing.T, r etagged) {
	t.Helper()
	first, err := r.get()
	if err != nil || first == "" {
		t.Fatalf("get: etag %q (%v)", first, err)
	}
	_, err = r.update(`"stale"`)
	wantStale(t, err)
	second, err := r.update(first)
	if err != nil {
		t.Fatalf("an update with the current etag: %v", err)
	}
	if second == first {
		t.Fatalf("the etag stayed %s after an update", first)
	}
	if got, err := r.get(); err != nil || got != second {
		t.Fatalf("get after the update: etag %q (%v), want %q", got, err, second)
	}
	_, err = r.update(first)
	wantStale(t, err)
	if _, err := r.update(""); err != nil {
		t.Fatalf("an update without an etag: %v", err)
	}
	if r.remove == nil {
		return
	}
	current, err := r.get()
	if err != nil {
		t.Fatal(err)
	}
	wantStale(t, r.remove(first))
	if err := r.remove(current); err != nil {
		t.Fatalf("a delete with the current etag: %v", err)
	}
}

func TestAdminEtags(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	c := h.bearer(bootstrapToken)
	project := w.project
	n := 0
	next := func() int {
		n++
		return n
	}

	policies := adminv1connect.NewSignInPolicyServiceClient(c)
	brandings := adminv1connect.NewBrandingServiceClient(c)
	abuse := adminv1connect.NewAbuseRulesServiceClient(c)
	providers := adminv1connect.NewEmailProviderServiceClient(c)
	hooks := adminv1connect.NewWebhookServiceClient(c)
	groups := adminv1connect.NewProjectGroupServiceClient(c)
	clients := adminv1connect.NewOidcClientServiceClient(c)
	members := adminv1connect.NewMemberServiceClient(c)

	providerName := project + "/emailProvider"
	h.setAdminProvider(c, providerName)
	hook, err := hooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri:        proto.String("https://hooks.example.com/etag"),
			EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	hookName := hook.GetWebhookEndpoint().GetName()
	group, err := groups.CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(project),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Support")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	groupName := group.GetGroup().GetName()
	client, err := clients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
		Parent: proto.String(project),
		OidcClient: adminv1.OidcClient_builder{
			DisplayName:  proto.String("Web"),
			Kind:         adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL.Enum(),
			RedirectUris: []string{"https://app.example.com/callback"},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	clientName := client.GetOidcClient().GetName()
	target := h.signedIn("target@example.com")
	h.join(target, project, developerRole)
	targetName := memberName(target, project)

	resources := map[string]etagged{
		"sign-in policy": {
			get: func() (string, error) {
				r, err := policies.GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(project + "/signInPolicy")}.Build())
				return r.GetSignInPolicy().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := policies.UpdateSignInPolicy(h.ctx, adminv1.UpdateSignInPolicyRequest_builder{
					SignInPolicy: adminv1.SignInPolicy_builder{Name: proto.String(project + "/signInPolicy"), PasswordMinLength: proto.Int32(int32(16 + next())), Etag: proto.String(etag)}.Build(),
					UpdateMask:   mask("password_min_length"),
				}.Build())
				return r.GetSignInPolicy().GetEtag(), err
			},
		},
		"branding": {
			get: func() (string, error) {
				r, err := brandings.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(project + "/branding")}.Build())
				return r.GetBranding().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := brandings.UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
					Branding:   adminv1.Branding_builder{Name: proto.String(project + "/branding"), FooterText: proto.String(fmt.Sprint("Footer ", next())), Etag: proto.String(etag)}.Build(),
					UpdateMask: mask("footer_text"),
				}.Build())
				return r.GetBranding().GetEtag(), err
			},
		},
		"abuse rules": {
			get: func() (string, error) {
				r, err := abuse.GetAbuseRules(h.ctx, adminv1.GetAbuseRulesRequest_builder{Name: proto.String(project + "/abuseRules")}.Build())
				return r.GetAbuseRules().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := abuse.UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
					AbuseRules: adminv1.AbuseRules_builder{Name: proto.String(project + "/abuseRules"), ChallengesPerIpPerHour: proto.Int32(int32(100 + next())), Etag: proto.String(etag)}.Build(),
					UpdateMask: mask("challenges_per_ip_per_hour"),
				}.Build())
				return r.GetAbuseRules().GetEtag(), err
			},
		},
		"email provider": {
			get: func() (string, error) {
				r, err := providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(providerName)}.Build())
				return r.GetEmailProvider().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				p := adminPostmark(providerName, "")
				p.SetFromName(fmt.Sprint("Acme ", next()))
				p.SetEtag(etag)
				r, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: p}.Build())
				return r.GetEmailProvider().GetEtag(), err
			},
			remove: func(etag string) error {
				_, err := providers.DeleteEmailProvider(h.ctx, adminv1.DeleteEmailProviderRequest_builder{Name: proto.String(providerName), Etag: proto.String(etag)}.Build())
				return err
			},
		},
		"webhook endpoint": {
			get: func() (string, error) {
				r, err := hooks.GetWebhookEndpoint(h.ctx, adminv1.GetWebhookEndpointRequest_builder{Name: proto.String(hookName)}.Build())
				return r.GetWebhookEndpoint().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := hooks.UpdateWebhookEndpoint(h.ctx, adminv1.UpdateWebhookEndpointRequest_builder{
					WebhookEndpoint: adminv1.WebhookEndpoint_builder{Name: proto.String(hookName), Uri: proto.String(fmt.Sprint("https://hooks.example.com/", next())), Etag: proto.String(etag)}.Build(),
					UpdateMask:      mask("uri"),
				}.Build())
				return r.GetWebhookEndpoint().GetEtag(), err
			},
			remove: func(etag string) error {
				_, err := hooks.DeleteWebhookEndpoint(h.ctx, adminv1.DeleteWebhookEndpointRequest_builder{Name: proto.String(hookName), Etag: proto.String(etag)}.Build())
				return err
			},
		},
		"group": {
			get: func() (string, error) {
				r, err := groups.GetProjectGroup(h.ctx, adminv1.GetProjectGroupRequest_builder{Name: proto.String(groupName)}.Build())
				return r.GetGroup().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := groups.UpdateProjectGroup(h.ctx, adminv1.UpdateProjectGroupRequest_builder{
					Group:      emailauthnv1.Group_builder{Name: proto.String(groupName), Description: proto.String(fmt.Sprint("Tier ", next())), Etag: proto.String(etag)}.Build(),
					UpdateMask: mask("description"),
				}.Build())
				return r.GetGroup().GetEtag(), err
			},
			remove: func(etag string) error {
				_, err := groups.DeleteProjectGroup(h.ctx, adminv1.DeleteProjectGroupRequest_builder{Name: proto.String(groupName), Etag: proto.String(etag)}.Build())
				return err
			},
		},
		"OIDC client": {
			get: func() (string, error) {
				r, err := clients.GetOidcClient(h.ctx, adminv1.GetOidcClientRequest_builder{Name: proto.String(clientName)}.Build())
				return r.GetOidcClient().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				r, err := clients.UpdateOidcClient(h.ctx, adminv1.UpdateOidcClientRequest_builder{
					OidcClient: adminv1.OidcClient_builder{Name: proto.String(clientName), DisplayName: proto.String(fmt.Sprint("Web ", next())), Etag: proto.String(etag)}.Build(),
					UpdateMask: mask("display_name"),
				}.Build())
				return r.GetOidcClient().GetEtag(), err
			},
			remove: func(etag string) error {
				_, err := clients.DeleteOidcClient(h.ctx, adminv1.DeleteOidcClientRequest_builder{Name: proto.String(clientName), Etag: proto.String(etag)}.Build())
				return err
			},
		},
		"member": {
			get: func() (string, error) {
				r, err := members.GetMember(h.ctx, adminv1.GetMemberRequest_builder{Name: proto.String(targetName)}.Build())
				return r.GetMember().GetEtag(), err
			},
			update: func(etag string) (string, error) {
				role := adminv1.MemberRole_MEMBER_ROLE_VIEWER
				if next()%2 == 0 {
					role = adminv1.MemberRole_MEMBER_ROLE_DEVELOPER
				}
				r, err := members.UpdateMember(h.ctx, adminv1.UpdateMemberRequest_builder{
					Member:     adminv1.Member_builder{Name: proto.String(targetName), Role: role.Enum(), Etag: proto.String(etag)}.Build(),
					UpdateMask: mask("role"),
				}.Build())
				return r.GetMember().GetEtag(), err
			},
			remove: func(etag string) error {
				_, err := members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(targetName), Etag: proto.String(etag)}.Build())
				return err
			},
		},
	}
	for name, r := range resources {
		t.Run(name, func(t *testing.T) { checkEtags(t, r) })
	}

	t.Run("an email provider that is gone", func(t *testing.T) {
		_, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: func() *adminv1.EmailProvider {
			p := adminPostmark(providerName, "pm-server-token")
			p.SetEtag(`"gone"`)
			return p
		}()}.Build())
		wantStale(t, err)
	})

	t.Run("logos and secrets change the etag", func(t *testing.T) {
		branding := func() string {
			r, err := brandings.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(project + "/branding")}.Build())
			if err != nil {
				t.Fatal(err)
			}
			return r.GetBranding().GetEtag()
		}
		before := branding()
		if _, err := brandings.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{
			Name: proto.String(project + "/branding"), Variant: adminv1.LogoVariant_LOGO_VARIANT_LIGHT.Enum(), Content: logoPNG(t, 200, 48),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		uploaded := branding()
		if _, err := brandings.DeleteLogo(h.ctx, adminv1.DeleteLogoRequest_builder{Name: proto.String(project + "/branding"), Variant: adminv1.LogoVariant_LOGO_VARIANT_LIGHT.Enum()}.Build()); err != nil {
			t.Fatal(err)
		}
		if removed := branding(); before == uploaded || uploaded == removed {
			t.Fatalf("branding etags %s, %s, %s: a logo upload and removal each change it", before, uploaded, removed)
		}

		hook, err := hooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
			Parent: proto.String(project),
			WebhookEndpoint: adminv1.WebhookEndpoint_builder{
				Uri:        proto.String("https://hooks.example.com/rotated"),
				EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
			}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		rotated, err := hooks.RotateWebhookEndpointSecret(h.ctx, adminv1.RotateWebhookEndpointSecretRequest_builder{Name: proto.String(hook.GetWebhookEndpoint().GetName())}.Build())
		if err != nil || rotated.GetWebhookEndpoint().GetEtag() == hook.GetWebhookEndpoint().GetEtag() {
			t.Fatalf("rotating the secret left the etag at %s (%v)", rotated.GetWebhookEndpoint().GetEtag(), err)
		}
	})
}

func TestAdminSocialProviderEtagAndHint(t *testing.T) {
	s := newSocialWorld(t)
	created := s.createProvider("acme")
	if hint := created.GetClientSecretHint(); hint != socialSecret[len(socialSecret)-4:] {
		t.Fatalf("the client secret hint is %q, want the last four characters", hint)
	}
	update := func(etag string) (string, error) {
		r, err := s.providers.UpdateSocialProvider(s.h.ctx, adminv1.UpdateSocialProviderRequest_builder{
			SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(created.GetName()), DisplayName: proto.String("Acme " + etag), Etag: proto.String(etag)}.Build(),
			UpdateMask:     mask("display_name"),
		}.Build())
		return r.GetSocialProvider().GetEtag(), err
	}
	checkEtags(t, etagged{
		get: func() (string, error) {
			r, err := s.providers.GetSocialProvider(s.h.ctx, adminv1.GetSocialProviderRequest_builder{Name: proto.String(created.GetName())}.Build())
			return r.GetSocialProvider().GetEtag(), err
		},
		update: update,
		remove: func(etag string) error {
			_, err := s.providers.DeleteSocialProvider(s.h.ctx, adminv1.DeleteSocialProviderRequest_builder{Name: proto.String(created.GetName()), Etag: proto.String(etag)}.Build())
			return err
		},
	})

	short := s.oidcProvider("short")
	short.SetClientSecret("eleven-char")
	made, err := s.providers.CreateSocialProvider(s.h.ctx, adminv1.CreateSocialProviderRequest_builder{Parent: proto.String(s.project), SocialProvider: short}.Build())
	if err != nil || made.GetSocialProvider().GetClientSecretHint() != "" || !made.GetSocialProvider().GetClientSecretSet() {
		t.Fatalf("a secret under 12 characters got hint %q (%v), want none", made.GetSocialProvider().GetClientSecretHint(), err)
	}
}
