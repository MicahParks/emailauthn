package hosted

import (
	"context"
	"net/http"
	"net/url"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	hostedv1 "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1/hostedv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/oidc"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type browserKey struct{}

func Middleware(clientIPHeader string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := oidc.Browser{
			Request: r,
			Writer:  w,
			Origin:  securitylog.Origin{IP: clientip.From(r.Header, r.RemoteAddr, clientIPHeader), UserAgent: r.UserAgent(), Source: securitylog.SourceHosted},
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), browserKey{}, b)))
	})
}

func browserFrom(ctx context.Context) oidc.Browser {
	return ctx.Value(browserKey{}).(oidc.Browser)
}

type LoginServer struct {
	Provider *oidc.Provider
}

var _ hostedv1connect.LoginServiceHandler = (*LoginServer)(nil)

func loginID(name string) (uuid.UUID, error) {
	ids, err := resource.Parse(resource.Login, name)
	if err != nil {
		return uuid.UUID{}, apierr.InvalidArgument("name: %v", err)
	}
	return ids[0].UUID, nil
}

func returnOrigin(redirectURI string) string {
	u, err := url.Parse(redirectURI)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (s *LoginServer) login(view oidc.LoginView) *hostedv1.Login {
	now := s.Provider.Identities.Now()
	return hostedv1.Login_builder{
		Name:          proto.String(resource.Format(resource.Login, view.Login.ID)),
		ClientName:    proto.String(view.Client.DisplayName),
		ClientLogoUri: proto.String(view.ClientLogoURI),
		ReturnOrigin:  proto.String(returnOrigin(view.Login.RedirectUri)),
		Flow:          view.Flow.Proto(now),
		ProjectConfig: view.Config,
		ExpireTime:    timestamppb.New(view.Login.ExpiresAt),
		LoginHint:     proto.String(view.Login.LoginHint),
		StepUp:        proto.Bool(view.StepUp),
		ErrorMessage:  proto.String(view.ErrorMessage),
		Locale:        proto.String(view.Flow.Flow.Locale),

		ConfirmAddress:  proto.String(view.ConfirmAddress),
		ConfirmApproval: proto.Bool(view.ConfirmApproval),
	}.Build()
}

func completion(c oidc.Completion) *hostedv1.LoginCompletion {
	fields := make([]*hostedv1.FormField, len(c.FormFields))
	for i, f := range c.FormFields {
		fields[i] = hostedv1.FormField_builder{Name: proto.String(f.Name), Value: proto.String(f.Value)}.Build()
	}
	return hostedv1.LoginCompletion_builder{
		RedirectUri: proto.String(c.RedirectURI),
		FormAction:  proto.String(c.FormAction),
		FormFields:  fields,
	}.Build()
}

func (s *LoginServer) GetLogin(ctx context.Context, req *hostedv1.GetLoginRequest) (*hostedv1.GetLoginResponse, error) {
	id, err := loginID(req.GetName())
	if err != nil {
		return nil, err
	}
	view, err := s.Provider.Login(ctx, id, browserFrom(ctx))
	if err != nil {
		return nil, err
	}
	return hostedv1.GetLoginResponse_builder{Login: s.login(view)}.Build(), nil
}

func (s *LoginServer) AdvanceLogin(ctx context.Context, req *hostedv1.AdvanceLoginRequest) (*hostedv1.AdvanceLoginResponse, error) {
	id, err := loginID(req.GetName())
	if err != nil {
		return nil, err
	}
	in, err := flow.InputFrom(req.GetInput())
	if err != nil {
		return nil, err
	}
	in.CaptchaToken = req.GetCaptchaToken()
	b := browserFrom(ctx)
	view, err := s.Provider.Advance(ctx, id, b, in)
	if err != nil {
		return nil, err
	}
	out := hostedv1.AdvanceLoginResponse_builder{TotpEnrollment: view.Flow.TotpEnrollment, RecoveryCodes: view.Flow.RecoveryCodes}.Build()
	if view.Flow.AuthorizationURI != "" {
		out.SetAuthorizationUri(view.Flow.AuthorizationURI)
	}
	switch {
	case view.Flow.Flow.State != flow.StateCompleted || view.ConfirmApproval:
	case len(view.Flow.RecoveryCodes) > 0:
		denied, err := s.Provider.Complete(ctx, id, b)
		if err != nil {
			return nil, err
		}
		view.ErrorMessage = denied
	default:
		done, err := s.Provider.Continue(ctx, id, b, false)
		if err != nil {
			return nil, err
		}
		if done.RedirectURI != "" {
			out.SetAuthorizationUri(done.RedirectURI)
		}
		out.SetCompletion(completion(done))
		view.ErrorMessage = done.ErrorMessage
	}
	out.SetLogin(s.login(view))
	return out, nil
}

func (s *LoginServer) VerifyLoginLink(ctx context.Context, req *hostedv1.VerifyLoginLinkRequest) (*hostedv1.VerifyLoginLinkResponse, error) {
	view, result, config, err := s.Provider.VerifyLink(ctx, browserFrom(ctx), req.GetLinkToken(), req.GetDecision())
	if err != nil {
		return nil, err
	}
	out := hostedv1.VerifyLoginLinkResponse_builder{Decided: proto.Bool(result.Decided), ProjectConfig: config}.Build()
	if view != nil {
		out.SetLogin(s.login(*view))
		out.SetLocale(view.Flow.Flow.Locale)
	}
	if result.Approval != nil {
		out.SetApproval(wire.LinkApproval(result.Approval.Flow, result.Approval.Approvable))
		out.SetLocale(result.Approval.Flow.Locale)
	}
	return out, nil
}

func (s *LoginServer) ConfirmLogin(ctx context.Context, req *hostedv1.ConfirmLoginRequest) (*hostedv1.ConfirmLoginResponse, error) {
	id, err := loginID(req.GetName())
	if err != nil {
		return nil, err
	}
	done, err := s.Provider.Confirm(ctx, id, browserFrom(ctx))
	if err != nil {
		return nil, err
	}
	return hostedv1.ConfirmLoginResponse_builder{Completion: completion(done)}.Build(), nil
}

func (s *LoginServer) ContinueLogin(ctx context.Context, req *hostedv1.ContinueLoginRequest) (*hostedv1.ContinueLoginResponse, error) {
	id, err := loginID(req.GetName())
	if err != nil {
		return nil, err
	}
	done, err := s.Provider.Continue(ctx, id, browserFrom(ctx), req.GetConfirmed())
	if err != nil {
		return nil, err
	}
	return hostedv1.ContinueLoginResponse_builder{Completion: completion(done)}.Build(), nil
}

func (s *LoginServer) GetLogout(ctx context.Context, req *hostedv1.GetLogoutRequest) (*hostedv1.GetLogoutResponse, error) {
	view, err := s.Provider.Logout(ctx, req.GetName(), browserFrom(ctx))
	if err != nil {
		return nil, err
	}
	return hostedv1.GetLogoutResponse_builder{
		Logout: hostedv1.Logout_builder{
			Name:          proto.String(resource.Format(resource.Logout, view.Logout.ID)),
			ClientName:    proto.String(view.ClientName),
			ProjectConfig: view.Config,
			Locale:        proto.String(view.Locale),
		}.Build(),
	}.Build(), nil
}

func (s *LoginServer) ConfirmLogout(ctx context.Context, req *hostedv1.ConfirmLogoutRequest) (*hostedv1.ConfirmLogoutResponse, error) {
	target, err := s.Provider.ConfirmLogout(ctx, req.GetName(), browserFrom(ctx), req.GetConfirm())
	if err != nil {
		return nil, err
	}
	return hostedv1.ConfirmLogoutResponse_builder{RedirectUri: proto.String(target)}.Build(), nil
}
