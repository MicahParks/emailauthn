package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func (s *Server) sameResource(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.ToLower(u.Scheme)+"://"+strings.ToLower(u.Host)+strings.TrimRight(u.Path, "/") == s.Resource() && u.RawQuery == "" && u.Fragment == ""
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	for name, values := range q {
		limit := maxParamLength
		if name == "state" {
			limit = maxStateLength
		}
		if len(values) > 1 || len(values[0]) > limit {
			http.Error(w, "an authorization parameter is repeated or too long", http.StatusBadRequest)
			return
		}
	}
	client, err := s.Clients.Get(ctx, q.Get("client_id"))
	if err != nil {
		var refused *ClientError
		if !errors.As(err, &refused) {
			s.Logger.ErrorContext(ctx, "load OAuth client failed",
				"error", err,
			)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if refused.Cause != nil {
			s.Logger.InfoContext(ctx, "OAuth client metadata document refused",
				"client_id", q.Get("client_id"),
				"error", refused.Cause,
			)
		}
		http.Error(w, refused.Message, http.StatusBadRequest)
		return
	}
	redirectURI := q.Get("redirect_uri")
	if !client.Allows(redirectURI) {
		http.Error(w, "redirect_uri is not listed in the client's metadata document", http.StatusBadRequest)
		return
	}
	if err := redirect.Validate(redirectURI); err != nil {
		http.Error(w, "redirect_uri "+err.Error(), http.StatusBadRequest)
		return
	}
	challenge := q.Get("code_challenge")
	problem := ""
	switch {
	case q.Get("response_type") != "code":
		problem = "only response_type=code is supported (unsupported_response_type)"
	case len(challenge) != challengeLength || q.Get("code_challenge_method") != "S256":
		problem = "PKCE is required: send an S256 code_challenge (invalid_request)"
	case q.Get("resource") != "" && !s.sameResource(q.Get("resource")):
		problem = "resource must be " + s.Resource() + " (invalid_target)"
	}
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	now := s.Now()
	created, err := s.DB.CreateOauthAuthorization(ctx, sqlc.CreateOauthAuthorizationParams{
		ClientID:      client.ID,
		ClientName:    client.Name,
		RedirectUri:   redirectURI,
		Scope:         strings.Join(GrantedScopes(q.Get("scope")), " "),
		State:         q.Get("state"),
		CodeChallenge: challenge,
		AuthMethod:    client.AuthMethod,
		CreatedAt:     now,
		ExpiresAt:     now.Add(authorizationLifetime),
	})
	if err != nil {
		s.Logger.ErrorContext(ctx, "create OAuth authorization failed",
			"error", err,
		)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, s.PublicURL+consentPath+"?"+url.Values{"request": {created.ID.String()}}.Encode(), http.StatusFound)
}

func gone() error {
	return apierr.NotFound("this request to connect has expired or was already answered; start again from the client")
}

func off() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, "the MCP server is off on this instance; EMAILAUTHN_MCP_ENABLED=true turns it on at the next start")
}

func (s *Server) Authorization(ctx context.Context, id uuid.UUID) (sqlc.OauthAuthorization, error) {
	if !s.Enabled {
		return sqlc.OauthAuthorization{}, off()
	}
	row, err := s.DB.GetOauthAuthorization(ctx, id)
	if postgres.IsNotFound(err) || (err == nil && (row.DecidedAt != nil || !row.ExpiresAt.After(s.Now()))) {
		return sqlc.OauthAuthorization{}, gone()
	}
	if err != nil {
		return sqlc.OauthAuthorization{}, fmt.Errorf("load OAuth authorization: %w", err)
	}
	return row, nil
}

func (s *Server) Approve(ctx context.Context, id, accountID uuid.UUID, scopes []string, record func(*sqlc.Queries, sqlc.OauthAuthorization) error) (string, error) {
	pending, err := s.Authorization(ctx, id)
	if err != nil {
		return "", err
	}
	granted := []string{ScopeRead}
	if slices.Contains(scopes, ScopeWrite) && slices.Contains(strings.Fields(pending.Scope), ScopeWrite) {
		granted = append(granted, ScopeWrite)
	}
	code := secret.Token(codeBytes)
	now := s.Now()
	var approved sqlc.OauthAuthorization
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		approved, err = q.ApproveOauthAuthorization(ctx, sqlc.ApproveOauthAuthorizationParams{
			ID:            id,
			AccountID:     &accountID,
			GrantedScope:  strings.Join(granted, " "),
			CodeHash:      secret.Hash(code),
			CodeExpiresAt: new(now.Add(codeLifetime)),
			Now:           &now,
		})
		if postgres.IsNotFound(err) {
			return gone()
		}
		if err != nil {
			return fmt.Errorf("approve OAuth authorization: %w", err)
		}
		return record(q, approved)
	})
	if err != nil {
		return "", err
	}
	return redirect.WithQuery(approved.RedirectUri, url.Values{"code": {code}, "state": {approved.State}, "iss": {s.Issuer()}})
}

func (s *Server) Deny(ctx context.Context, id uuid.UUID) (string, error) {
	if !s.Enabled {
		return "", off()
	}
	now := s.Now()
	denied, err := s.DB.DenyOauthAuthorization(ctx, sqlc.DenyOauthAuthorizationParams{ID: id, Now: &now})
	if postgres.IsNotFound(err) {
		return "", gone()
	}
	if err != nil {
		return "", fmt.Errorf("deny OAuth authorization: %w", err)
	}
	return redirect.WithQuery(denied.RedirectUri, url.Values{
		"error":             {"access_denied"},
		"error_description": {"the account declined to connect this client"},
		"state":             {denied.State},
		"iss":               {s.Issuer()},
	})
}
