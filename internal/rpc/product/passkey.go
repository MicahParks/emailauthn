package product

import (
	"context"

	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type PasskeyServer struct {
	Passkeys *webauthn.Service
}

var _ emailauthnv1connect.PasskeyServiceHandler = (*PasskeyServer)(nil)

func (s *PasskeyServer) BeginPasskeyRegistration(ctx context.Context, req *emailauthnv1.BeginPasskeyRegistrationRequest) (*emailauthnv1.BeginPasskeyRegistrationResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	reg, options, err := s.Passkeys.BeginRegistration(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.BeginPasskeyRegistrationResponse_builder{
		Registration:    proto.String(resource.Format(resource.PasskeyRegistration, reg.ProjectID, reg.UserID, reg.ID)),
		CreationOptions: proto.String(options),
	}.Build(), nil
}

func (s *PasskeyServer) FinishPasskeyRegistration(ctx context.Context, req *emailauthnv1.FinishPasskeyRegistrationRequest) (*emailauthnv1.FinishPasskeyRegistrationResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.PasskeyRegistration, "registration", req.GetRegistration())
	if err != nil {
		return nil, err
	}
	if req.GetCredential() == "" {
		return nil, apierr.InvalidArgument("credential is required")
	}
	p, codes, err := s.Passkeys.FinishRegistration(ctx, caller, ids[0].UUID, ids[1].UUID, req.GetCredential(), req.GetDisplayName())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.FinishPasskeyRegistrationResponse_builder{Passkey: wire.Passkey(p), RecoveryCodes: codes}.Build(), nil
}

func (s *PasskeyServer) ListPasskeys(ctx context.Context, req *emailauthnv1.ListPasskeysRequest) (*emailauthnv1.ListPasskeysResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	rows, err := s.Passkeys.List(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	out := make([]*emailauthnv1.Passkey, len(rows))
	for i, row := range rows {
		out[i] = wire.Passkey(row)
	}
	return emailauthnv1.ListPasskeysResponse_builder{Passkeys: out}.Build(), nil
}

func (s *PasskeyServer) UpdatePasskey(ctx context.Context, req *emailauthnv1.UpdatePasskeyRequest) (*emailauthnv1.UpdatePasskeyResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Passkey, "passkey.name", req.GetPasskey().GetName())
	if err != nil {
		return nil, err
	}
	if err := field.RequireMask(req.GetUpdateMask().GetPaths(), "display_name"); err != nil {
		return nil, err
	}
	p, err := s.Passkeys.Rename(ctx, caller, ids[0].UUID, ids[1].UUID, req.GetPasskey().GetDisplayName())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.UpdatePasskeyResponse_builder{Passkey: wire.Passkey(p)}.Build(), nil
}

func (s *PasskeyServer) DeletePasskey(ctx context.Context, req *emailauthnv1.DeletePasskeyRequest) (*emailauthnv1.DeletePasskeyResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Passkey, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	if err := s.Passkeys.Delete(ctx, caller, ids[0].UUID, ids[1].UUID, req.GetForce()); err != nil {
		return nil, err
	}
	return &emailauthnv1.DeletePasskeyResponse{}, nil
}
