package admin

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/dnscheck"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/policy"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/upstream"
)

const hour = time.Hour

type Deps struct {
	Logger     *slog.Logger
	Config     *config.Config
	DB         *postgres.DB
	Identities *identity.Service
	Policies   *policy.Service
	Upstream   *upstream.Service
	Renderer   *emailtmpl.Renderer
	HTTPClient *http.Client
	Resolver   dnscheck.Resolver
}

func (d *Deps) System(ctx context.Context) (sqlc.Project, error) {
	project, err := d.DB.GetSystemProject(ctx)
	if err != nil {
		return sqlc.Project{}, fmt.Errorf("load the system project: %w", err)
	}
	return project, nil
}

type Servers struct {
	Projects             *ProjectServer
	Members              *MemberServer
	Accounts             *AccountServer
	PersonalAccessTokens *PersonalAccessTokenServer
	ApiKeys              *ApiKeyServer
	EmailProviders       *EmailProviderServer
	DomainChecks         *DomainCheckServer
	EmailMessages        *EmailMessageServer
	Branding             *BrandingServer
	SignInPolicies       *SignInPolicyServer
	AbuseRules           *AbuseRulesServer
	SocialProviders      *SocialProviderServer
	OidcClients          *OidcClientServer
	Webhooks             *WebhookServer
	SigningKeys          *SigningKeyServer
	ProjectUsers         *ProjectUserServer
	ProjectGroups        *ProjectGroupServer
	SecurityEvents       *SecurityEventServer
}

func New(d *Deps) *Servers {
	return &Servers{
		Projects:             &ProjectServer{Deps: d},
		Members:              &MemberServer{Deps: d},
		Accounts:             &AccountServer{Deps: d},
		PersonalAccessTokens: &PersonalAccessTokenServer{Deps: d},
		ApiKeys:              &ApiKeyServer{Deps: d},
		EmailProviders:       &EmailProviderServer{Deps: d},
		DomainChecks:         &DomainCheckServer{Deps: d},
		EmailMessages:        &EmailMessageServer{Deps: d},
		Branding:             &BrandingServer{Deps: d},
		SignInPolicies:       &SignInPolicyServer{Deps: d},
		AbuseRules:           &AbuseRulesServer{Deps: d},
		SocialProviders:      &SocialProviderServer{Deps: d, Upstream: d.Upstream},
		OidcClients:          &OidcClientServer{Deps: d},
		Webhooks:             &WebhookServer{Deps: d},
		SigningKeys:          &SigningKeyServer{Deps: d},
		ProjectUsers:         &ProjectUserServer{Deps: d},
		ProjectGroups:        &ProjectGroupServer{Deps: d},
		SecurityEvents:       &SecurityEventServer{Deps: d},
	}
}
