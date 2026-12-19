package identity

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"uuid"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/publicsuffix"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func (s *Service) Project(ctx context.Context, id uuid.UUID) (sqlc.Project, error) {
	project, err := s.db.GetProject(ctx, id)
	if err != nil {
		if postgres.IsNotFound(err) {
			return sqlc.Project{}, apierr.NotFound("project %s does not exist", id)
		}
		return sqlc.Project{}, fmt.Errorf("load project %s: %w", id, err)
	}
	return project, nil
}

func (s *Service) Policy(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID) (sqlc.SignInPolicy, error) {
	policy, err := q.GetSignInPolicy(ctx, projectID)
	if err != nil {
		return sqlc.SignInPolicy{}, fmt.Errorf("load sign-in policy: %w", err)
	}
	return policy, nil
}

func (s *Service) Issuer(projectID uuid.UUID) string {
	return s.apiURL + "/projects/" + projectID.String()
}

func NormalizeEmail(raw string) (string, error) {
	email, ok := mail.NormalizeAddress(raw)
	if !ok {
		return "", apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_INVALID, "%q is not an email address", raw)
	}
	return email, nil
}

func (s *Service) ProjectConfig(ctx context.Context, project sqlc.Project) (*emailauthnv1.ProjectConfig, error) {
	policy, err := s.Policy(ctx, s.db.Queries, project.ID)
	if err != nil {
		return nil, err
	}
	rules, err := s.db.GetAbuseRules(ctx, project.ID)
	if err != nil {
		return nil, fmt.Errorf("load abuse rules: %w", err)
	}
	branding, row, err := s.Branding(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	social, err := s.db.ListEnabledSocialProviders(ctx, project.ID)
	if err != nil {
		return nil, fmt.Errorf("list social providers: %w", err)
	}
	icon := ""
	logo, err := s.db.GetLogo(ctx, sqlc.GetLogoParams{ProjectID: project.ID, Variant: "icon"})
	switch {
	case err == nil:
		icon = s.LogoURL(project.ID, "icon", logo.Version)
	case !postgres.IsNotFound(err):
		return nil, fmt.Errorf("load icon: %w", err)
	}
	return wire.ProjectConfig(wire.ProjectConfigView{
		Project:        project,
		Policy:         policy,
		Rules:          rules,
		Branding:       row,
		BrandTextColor: emailtmpl.ContrastColor(branding.BrandColor),
		LogoURI:        branding.Logo.URL,
		LogoDarkURI:    branding.LogoDarkURL,
		IconURI:        icon,
		Locales:        s.renderer.Locales(),
		Social:         social,
	}), nil
}

func (s *Service) PasskeyRPID(system bool) string {
	u, err := url.Parse(s.apiURL)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if system || host == "localhost" || net.ParseIP(host) != nil {
		return host
	}
	site, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	return site
}
