package product

import (
	"context"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type TotpServer struct {
	Totp *totp.Service
}

var _ emailauthnv1connect.TotpServiceHandler = (*TotpServer)(nil)

func NewTotpServer(identities *identity.Service) *TotpServer {
	return &TotpServer{Totp: totp.New(identities)}
}

func (s *TotpServer) BeginTotpEnrollment(ctx context.Context, req *emailauthnv1.BeginTotpEnrollmentRequest) (*emailauthnv1.BeginTotpEnrollmentResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	e, err := s.Totp.BeginEnrollment(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.BeginTotpEnrollmentResponse_builder{Enrollment: wire.TotpEnrollment(e.Secret, e.URI, e.ExpiresAt)}.Build(), nil
}

func (s *TotpServer) ConfirmTotpEnrollment(ctx context.Context, req *emailauthnv1.ConfirmTotpEnrollmentRequest) (*emailauthnv1.ConfirmTotpEnrollmentResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	if req.GetCode() == "" {
		return nil, apierr.InvalidArgument("code is required")
	}
	factor, codes, err := s.Totp.ConfirmEnrollment(ctx, caller, ids[0].UUID, req.GetCode())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.ConfirmTotpEnrollmentResponse_builder{TotpFactor: wire.TotpFactor(factor), RecoveryCodes: codes}.Build(), nil
}

func (s *TotpServer) DeleteTotpFactor(ctx context.Context, req *emailauthnv1.DeleteTotpFactorRequest) (*emailauthnv1.DeleteTotpFactorResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.UserTotpFactor, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	if err := s.Totp.Remove(ctx, caller, ids[0].UUID); err != nil {
		return nil, err
	}
	return &emailauthnv1.DeleteTotpFactorResponse{}, nil
}

func (s *TotpServer) RegenerateRecoveryCodes(ctx context.Context, req *emailauthnv1.RegenerateRecoveryCodesRequest) (*emailauthnv1.RegenerateRecoveryCodesResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	codes, err := s.Totp.Regenerate(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RegenerateRecoveryCodesResponse_builder{RecoveryCodes: codes}.Build(), nil
}
