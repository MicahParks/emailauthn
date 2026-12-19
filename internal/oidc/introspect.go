package oidc

import (
	"net/http"
	"strings"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const refreshTokenPrefix = "ea_rt_"

func (p *Provider) revoke(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	if err := parseForm(w, r); err != nil {
		p.writeTokenError(w, r, err)
		return
	}
	caller := identity.Caller{Project: project, Trusted: true, Origin: p.origin(r)}
	auth, err := p.authenticateClient(r, project)
	if err != nil {
		p.failToken(w, r, caller, auth, err)
		return
	}
	token := r.PostFormValue("token")
	if token == "" {
		p.writeTokenError(w, r, invalidRequest("token is required"))
		return
	}
	if strings.HasPrefix(token, refreshTokenPrefix) {
		if _, err := p.Identities.RevokeClientRefreshToken(r.Context(), caller, token, auth.client.ID); err != nil {
			p.writeTokenError(w, r, err)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(http.StatusOK)
}

func (p *Provider) introspect(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	if err := parseForm(w, r); err != nil {
		p.writeTokenError(w, r, err)
		return
	}
	caller := identity.Caller{Project: project, Trusted: true, Origin: p.origin(r)}
	auth, err := p.authenticateClient(r, project)
	if err != nil {
		p.failToken(w, r, caller, auth, err)
		return
	}
	if auth.client.Kind != KindConfidential || !auth.client.IntrospectionAllowed {
		p.failToken(w, r, caller, auth, &tokenError{
			status:      http.StatusForbidden,
			code:        "unauthorized_client",
			description: "this client may not introspect tokens; allow introspection on the client",
			reason:      emailauthnv1.ErrorReason_ERROR_REASON_OIDC_INTROSPECTION_NOT_ALLOWED,
		})
		return
	}
	token := r.PostFormValue("token")
	if token == "" {
		p.writeTokenError(w, r, invalidRequest("token is required"))
		return
	}
	inactive := map[string]any{"active": false}
	ctx := r.Context()
	if strings.HasPrefix(token, refreshTokenPrefix) {
		info, ok, err := p.Identities.InspectRefreshToken(ctx, caller, token, auth.client.ID)
		if err != nil {
			p.writeTokenError(w, r, err)
			return
		}
		if !ok || !info.Active {
			writeJSON(w, http.StatusOK, inactive)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"active":     true,
			"token_type": "refresh_token",
			"iss":        p.Identities.Issuer(project.ID),
			"sub":        info.User.ID.String(),
			"client_id":  auth.client.ID.String(),
			"scope":      info.Session.Scope,
			"sid":        info.Session.ID.String(),
			"iat":        info.Session.CreatedAt.Unix(),
			"exp":        info.Session.ExpiresAt.Unix(),
			"auth_time":  info.Session.AuthTime.Unix(),
		})
		return
	}
	keys, err := p.Identities.VerificationKeys(ctx, project.ID)
	if err != nil {
		p.writeTokenError(w, r, err)
		return
	}
	claims, err := signing.Verify(token, p.Identities.Issuer(project.ID), signing.TypeAccess, p.Identities.Now(), keys)
	if err != nil {
		writeJSON(w, http.StatusOK, inactive)
		return
	}
	if _, _, err := p.Identities.AuthenticateSession(ctx, caller, token); err != nil {
		if apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
			p.writeTokenError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, inactive)
		return
	}
	claims["active"] = true
	claims["token_type"] = "Bearer"
	writeJSON(w, http.StatusOK, claims)
}
