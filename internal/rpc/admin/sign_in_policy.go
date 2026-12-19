package admin

import (
	"context"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/policy"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type SignInPolicyServer struct {
	Deps *Deps
}

var _ adminv1connect.SignInPolicyServiceHandler = (*SignInPolicyServer)(nil)

func (s *SignInPolicyServer) scope(ctx context.Context, field, name string, min Role, write bool) (Scope, error) {
	scope, _, err := s.Deps.Named(ctx, resource.SignInPolicy, field, name, min, write)
	return scope, err
}

func (s *SignInPolicyServer) wired(ctx context.Context, p sqlc.SignInPolicy, project sqlc.Project) (*adminv1.SignInPolicy, error) {
	origins, err := s.Deps.Policies.PasskeyOrigins(ctx, p, project, s.Deps.Identities.PasskeyRPID(true))
	if err != nil {
		return nil, err
	}
	return wire.SignInPolicy(p, origins), nil
}

func (s *SignInPolicyServer) GetSignInPolicy(ctx context.Context, req *adminv1.GetSignInPolicyRequest) (*adminv1.GetSignInPolicyResponse, error) {
	scope, err := s.scope(ctx, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	p, err := s.Deps.Policies.Get(ctx, scope.Project.ID)
	if err != nil {
		return nil, err
	}
	wired, err := s.wired(ctx, p, scope.Project)
	if err != nil {
		return nil, err
	}
	return adminv1.GetSignInPolicyResponse_builder{SignInPolicy: wired}.Build(), nil
}

func (s *SignInPolicyServer) UpdateSignInPolicy(ctx context.Context, req *adminv1.UpdateSignInPolicyRequest) (*adminv1.UpdateSignInPolicyResponse, error) {
	if !req.HasSignInPolicy() {
		return nil, apierr.InvalidArgument("sign_in_policy is required")
	}
	scope, err := s.scope(ctx, "sign_in_policy.name", req.GetSignInPolicy().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	change, err := policy.ChangeFromProto(req.GetSignInPolicy(), req.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	change.Check = etagCheck("sign-in policy", req.GetSignInPolicy().GetEtag())
	p, err := s.Deps.Policies.Update(ctx, scope.Identity(), scope.Actor(), change)
	if err != nil {
		return nil, err
	}
	wired, err := s.wired(ctx, p, scope.Project)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateSignInPolicyResponse_builder{SignInPolicy: wired}.Build(), nil
}

func (s *SignInPolicyServer) ResetSignInPolicy(ctx context.Context, req *adminv1.ResetSignInPolicyRequest) (*adminv1.ResetSignInPolicyResponse, error) {
	scope, err := s.scope(ctx, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	rpID := s.Deps.Identities.PasskeyRPID(scope.Project.System)
	p, err := s.Deps.Policies.Reset(ctx, scope.Identity(), scope.Actor(), etagCheck("sign-in policy", req.GetEtag()), rpID)
	if err != nil {
		return nil, err
	}
	wired, err := s.wired(ctx, p, scope.Project)
	if err != nil {
		return nil, err
	}
	return adminv1.ResetSignInPolicyResponse_builder{SignInPolicy: wired}.Build(), nil
}

func (s *SignInPolicyServer) GetPasskeyRelatedOrigins(ctx context.Context, req *adminv1.GetPasskeyRelatedOriginsRequest) (*adminv1.GetPasskeyRelatedOriginsResponse, error) {
	scope, err := s.scope(ctx, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	p, err := s.Deps.Policies.Get(ctx, scope.Project.ID)
	if err != nil {
		return nil, err
	}
	return adminv1.GetPasskeyRelatedOriginsResponse_builder{Content: proto.String(s.Deps.Policies.RelatedOrigins(p, scope.Project))}.Build(), nil
}
