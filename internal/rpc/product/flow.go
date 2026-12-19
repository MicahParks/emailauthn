package product

import (
	"context"

	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type FlowServer struct {
	Identities *identity.Service
	Engine     *flow.Engine
}

var _ emailauthnv1connect.FlowServiceHandler = (*FlowServer)(nil)

func (s *FlowServer) flowID(c identity.Caller, name string) (resource.ID, error) {
	ids, err := named(c, resource.Flow, "name", name)
	if err != nil {
		return resource.ID{}, err
	}
	return ids[0], nil
}

func (s *FlowServer) signInResult(ctx context.Context, in *flow.SignIn) (*emailauthnv1.SignInResult, error) {
	if in == nil {
		return nil, nil
	}
	user, err := s.Identities.UserView(ctx, in.User)
	if err != nil {
		return nil, err
	}
	return in.Proto(user), nil
}

func (s *FlowServer) CreateFlow(ctx context.Context, req *emailauthnv1.CreateFlowRequest) (*emailauthnv1.CreateFlowResponse, error) {
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	p := flow.CreateParams{
		Intent:       wire.EnumText(req.GetIntent()),
		Email:        req.GetEmail(),
		MinAAL:       req.GetMinAal(),
		Locale:       req.GetLocale(),
		CaptchaToken: req.GetCaptchaToken(),
		SkipSession:  req.GetSkipSession(),
		RequestID:    req.GetRequestId(),

		OfferEnrollment: req.GetOfferEnrollment(),
	}
	if req.HasSendEmail() {
		opts := flow.SendEmailFrom(req.GetSendEmail())
		p.SendEmail = &opts
	}
	if req.GetUser() != "" {
		ids, err := named(caller, resource.User, "user", req.GetUser())
		if err != nil {
			return nil, err
		}
		p.UserID = &ids[0].UUID
	}
	if req.GetSession() != "" {
		ids, err := named(caller, resource.UserSession, "session", req.GetSession())
		if err != nil {
			return nil, err
		}
		if p.UserID != nil && ids[0].UUID != *p.UserID {
			return nil, apierr.InvalidArgument("session does not belong to user")
		}
		p.UserID, p.SessionID = &ids[0].UUID, &ids[1].UUID
	}
	if (p.Intent == flow.IntentVerifyEmail || p.Intent == flow.IntentChangeEmail || p.Intent == flow.IntentLinkIdentity) && caller.User != nil {
		if err := s.Identities.RequireRecent(ctx, s.Identities.DB().Queries, caller); err != nil {
			return nil, err
		}
	}
	r, err := s.Engine.Create(ctx, caller, flow.SurfaceAPI, flow.Binding{}, p)
	if err != nil {
		return nil, err
	}
	out := emailauthnv1.CreateFlowResponse_builder{
		Flow:      r.Proto(s.Identities.Now()),
		FlowToken: proto.String(r.Token),
	}.Build()
	if r.Code != "" {
		out.SetCode(r.Code)
	}
	if r.Link != "" {
		out.SetLink(r.Link)
	}
	return out, nil
}

func (s *FlowServer) GetFlow(ctx context.Context, req *emailauthnv1.GetFlowRequest) (*emailauthnv1.GetFlowResponse, error) {
	caller := callerFrom(ctx)
	id, err := s.flowID(caller, req.GetName())
	if err != nil {
		return nil, err
	}
	r, err := s.Engine.Get(ctx, caller, flow.SurfaceAPI, id.UUID, flow.Binding{Token: req.GetFlowToken()})
	if err != nil {
		return nil, err
	}
	return emailauthnv1.GetFlowResponse_builder{Flow: r.Proto(s.Identities.Now())}.Build(), nil
}

func (s *FlowServer) AdvanceFlow(ctx context.Context, req *emailauthnv1.AdvanceFlowRequest) (*emailauthnv1.AdvanceFlowResponse, error) {
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	id, err := s.flowID(caller, req.GetName())
	if err != nil {
		return nil, err
	}
	in, err := flow.ActionFrom(req)
	if err != nil {
		return nil, err
	}
	in.CaptchaToken = req.GetCaptchaToken()
	r, err := s.Engine.Advance(ctx, caller, flow.SurfaceAPI, id.UUID, flow.Binding{Token: req.GetFlowToken()}, in)
	if err != nil {
		return nil, err
	}
	result, err := s.signInResult(ctx, r.SignIn)
	if err != nil {
		return nil, err
	}
	out := emailauthnv1.AdvanceFlowResponse_builder{
		Flow:           r.Proto(s.Identities.Now()),
		Result:         result,
		TotpEnrollment: r.TotpEnrollment,
		RecoveryCodes:  r.RecoveryCodes,
	}.Build()
	if r.Code != "" {
		out.SetCode(r.Code)
	}
	if r.Link != "" {
		out.SetLink(r.Link)
	}
	if r.AuthorizationURI != "" {
		out.SetAuthorizationUri(r.AuthorizationURI)
	}
	return out, nil
}

func (s *FlowServer) VerifyEmailLink(ctx context.Context, req *emailauthnv1.VerifyEmailLinkRequest) (*emailauthnv1.VerifyEmailLinkResponse, error) {
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	b := flow.Binding{Token: req.GetFlowToken()}
	if req.GetFlow() != "" {
		if !caller.Trusted {
			return nil, apierr.InvalidArgument("flow is for the secret key; a browser sends flow_token")
		}
		id, err := s.flowID(caller, req.GetFlow())
		if err != nil {
			return nil, err
		}
		b.Token = s.Engine.Token(id.UUID)
	} else if caller.Trusted {
		b.Token = "-"
	}
	r, err := s.Engine.VerifyLink(ctx, caller, flow.SurfaceAPI, req.GetLinkToken(), b, req.GetDecision())
	if err != nil {
		return nil, err
	}
	out := emailauthnv1.VerifyEmailLinkResponse_builder{Decided: proto.Bool(r.Decided)}.Build()
	if r.Own != nil {
		out.SetFlow(r.Own.Proto(s.Identities.Now()))
		if r.Own.SignIn != nil {
			result, err := s.signInResult(ctx, r.Own.SignIn)
			if err != nil {
				return nil, err
			}
			out.SetResult(result)
		}
	}
	if r.Approval != nil {
		out.SetApproval(wire.LinkApproval(r.Approval.Flow, r.Approval.Approvable))
	}
	return out, nil
}
