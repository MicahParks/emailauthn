package oidc

import (
	"context"
	"encoding/json"
	"net/http"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const (
	KindConfidential = "confidential"
	KindPublic       = "public"

	scopeOpenID  = "openid"
	scopeEmail   = "email"
	scopeProfile = "profile"
	scopeGroups  = "groups"
	scopeOffline = "offline_access"

	maxFormBytes = 64 << 10
)

var supportedScopes = []string{scopeOpenID, scopeEmail, scopeProfile, scopeGroups, scopeOffline}

func (p *Provider) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{project}/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /projects/{project}/authorize", p.authorize)
	mux.HandleFunc("POST /projects/{project}/authorize", p.authorize)
	mux.HandleFunc("POST /projects/{project}/token", p.token)
	mux.HandleFunc("OPTIONS /projects/{project}/token", preflight)
	mux.HandleFunc("GET /projects/{project}/userinfo", p.userinfo)
	mux.HandleFunc("POST /projects/{project}/userinfo", p.userinfo)
	mux.HandleFunc("OPTIONS /projects/{project}/userinfo", preflight)
	mux.HandleFunc("GET /projects/{project}/logout", p.logout)
	mux.HandleFunc("POST /projects/{project}/logout", p.logout)
	mux.HandleFunc("POST /projects/{project}/revoke", p.revoke)
	mux.HandleFunc("OPTIONS /projects/{project}/revoke", preflight)
	mux.HandleFunc("POST /projects/{project}/introspect", p.introspect)
	mux.HandleFunc("GET /projects/{project}/clients/{client}/logo", p.clientLogo)
}

func preflight(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Max-Age", "7200")
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (p *Provider) project(w http.ResponseWriter, r *http.Request) (sqlc.Project, bool) {
	id, err := resource.ParseID(r.PathValue("project"))
	if err != nil {
		http.NotFound(w, r)
		return sqlc.Project{}, false
	}
	project, err := p.Identities.Project(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return sqlc.Project{}, false
	}
	return project, true
}

func (p *Provider) origin(r *http.Request) securitylog.Origin {
	return securitylog.Origin{IP: clientip.From(r.Header, r.RemoteAddr, p.ClientIPHeader), UserAgent: r.UserAgent(), Source: securitylog.SourceOIDC}
}

func (p *Provider) client(ctx context.Context, project sqlc.Project, rawID string) (sqlc.OidcClient, bool) {
	id, err := resource.ParseID(rawID)
	if err != nil {
		return sqlc.OidcClient{}, false
	}
	client, err := p.DB.GetOidcClient(ctx, sqlc.GetOidcClientParams{ProjectID: project.ID, ID: id})
	if err != nil && !postgres.IsNotFound(err) {
		p.Logger.ErrorContext(ctx, "load an OpenID Connect client failed",
			"error", err,
		)
	}
	return client, err == nil
}

func (p *Provider) record(ctx context.Context, c identity.Caller, e securitylog.Event) {
	if err := securitylog.Write(ctx, p.DB.Queries, c.Event(e)); err != nil {
		p.Logger.ErrorContext(ctx, "record OpenID Connect event failed",
			"error", err,
		)
	}
}

func clientEvent(t emailauthnv1.EventType, client sqlc.OidcClient, reason apierr.Reason, detail map[string]any) securitylog.Event {
	return securitylog.Event{
		Type:     t,
		Failure:  reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED,
		Reason:   reason,
		ClientID: client.ID.String(),
		Target:   securitylog.Target{Type: "oidc_client", ID: new(client.ID), Label: client.DisplayName, Resource: resource.Format(resource.OidcClient, client.ProjectID, client.ID)},
		Detail:   detail,
	}
}

func (p *Provider) discovery(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	issuer := p.Identities.Issuer(project.ID)
	secretMethods := []string{"client_secret_basic", "client_secret_post"}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                         issuer,
		"authorization_endpoint":                         issuer + "/authorize",
		"token_endpoint":                                 issuer + "/token",
		"userinfo_endpoint":                              issuer + "/userinfo",
		"jwks_uri":                                       issuer + "/.well-known/jwks.json",
		"end_session_endpoint":                           issuer + "/logout",
		"revocation_endpoint":                            issuer + "/revoke",
		"introspection_endpoint":                         issuer + "/introspect",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query", "form_post"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"subject_types_supported":                        []string{"public"},
		"id_token_signing_alg_values_supported":          signing.Algorithms,
		"scopes_supported":                               supportedScopes,
		"claims_supported":                               []string{"iss", "sub", "aud", "exp", "iat", "auth_time", "nonce", "sid", "acr", "amr", "email", "email_verified", "name", "updated_at", "groups"},
		"acr_values_supported":                           []string{acrAAL1, acrAAL2},
		"prompt_values_supported":                        []string{promptNone, promptLogin, promptConsent, promptSelectAccount},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          append(secretMethods, "none"),
		"revocation_endpoint_auth_methods_supported":     append(secretMethods, "none"),
		"introspection_endpoint_auth_methods_supported":  secretMethods,
		"authorization_response_iss_parameter_supported": true,
		"claims_parameter_supported":                     false,
		"request_parameter_supported":                    false,
		"request_uri_parameter_supported":                false,
	})
}

func formValues(w http.ResponseWriter, r *http.Request) (map[string][]string, bool) {
	if r.Method != http.MethodPost {
		return r.URL.Query(), true
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		return nil, false
	}
	return r.PostForm, true
}

func single(values map[string][]string, name string) string {
	if v := values[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}
