//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminBuiltServicesByToken(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	policies := func(c *connect.Client) adminv1connect.SignInPolicyServiceClient {
		return adminv1connect.NewSignInPolicyServiceClient(c)
	}
	groups := func(c *connect.Client) adminv1connect.ProjectGroupServiceClient {
		return adminv1connect.NewProjectGroupServiceClient(c)
	}
	providers := func(c *connect.Client) adminv1connect.SocialProviderServiceClient {
		return adminv1connect.NewSocialProviderServiceClient(c)
	}
	events := func(c *connect.Client) adminv1connect.SecurityEventServiceClient {
		return adminv1connect.NewSecurityEventServiceClient(c)
	}
	github, err := providers(w.owner.rpc()).CreateSocialProvider(h.ctx, adminv1.CreateSocialProviderRequest_builder{
		Parent: proto.String(w.project),
		SocialProvider: adminv1.SocialProvider_builder{
			Id:           proto.String("github"),
			Kind:         emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_GITHUB.Enum(),
			ClientId:     proto.String("client"),
			ClientSecret: proto.String("client-secret-value"),
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	length := int32(20)
	runGates(t, callers, map[string]gate{
		"get policy": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := policies(c).GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(w.project + "/signInPolicy")}.Build())
			return err
		}},
		"update policy": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			length++
			_, err := policies(c).UpdateSignInPolicy(h.ctx, adminv1.UpdateSignInPolicyRequest_builder{
				SignInPolicy: adminv1.SignInPolicy_builder{Name: proto.String(w.project + "/signInPolicy"), PasswordMinLength: proto.Int32(length)}.Build(),
				UpdateMask:   &fieldmaskpb.FieldMask{Paths: []string{"password_min_length"}},
			}.Build())
			return err
		}},
		"create group": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := groups(c).CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
				Parent: proto.String(w.project),
				Group:  emailauthnv1.Group_builder{DisplayName: proto.String(label)}.Build(),
			}.Build())
			return err
		}},
		"list social providers": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := providers(c).ListSocialProviders(h.ctx, adminv1.ListSocialProvidersRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"get social provider": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := providers(c).GetSocialProvider(h.ctx, adminv1.GetSocialProviderRequest_builder{Name: proto.String(github.GetSocialProvider().GetName())}.Build())
			return err
		}},
		"update social provider": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := providers(c).UpdateSocialProvider(h.ctx, adminv1.UpdateSocialProviderRequest_builder{
				SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(github.GetSocialProvider().GetName()), DisplayName: proto.String("GitHub " + label)}.Build(),
				UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
			}.Build())
			return err
		}},
		"list security events": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := events(c).ListSecurityEvents(h.ctx, adminv1.ListSecurityEventsRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"list instance events": {min: instanceRole, call: func(c *connect.Client, _ string) error {
			_, err := events(c).ListSecurityEvents(h.ctx, adminv1.ListSecurityEventsRequest_builder{Parent: proto.String("instance")}.Build())
			return err
		}},
	})
	h.wantActors("group.created", callers, developerRole)
	h.wantActors("sign_in_policy.updated", callers, adminRole)

	create := func(id, name string) (*adminv1.CreateProjectGroupResponse, error) {
		return groups(callers.bootstrap).CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
			Parent:    proto.String(w.project),
			RequestId: proto.String(id),
			Group:     emailauthnv1.Group_builder{DisplayName: proto.String(name)}.Build(),
		}.Build())
	}
	first, err := create("g1", "Support")
	if err != nil {
		t.Fatal(err)
	}
	second, err := create("g1", "Support")
	if err != nil || !proto.Equal(first, second) {
		t.Fatalf("a retried create returned %v (%v), want %v", second, err, first)
	}
	_, err = create("g1", "Sales")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = create("g2", "Support")
	wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS)
}
