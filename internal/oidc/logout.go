package oidc

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const logoutLifetime = 10 * time.Minute

var logoutParameters = []string{"id_token_hint", "client_id", "post_logout_redirect_uri", "state", "ui_locales"}

type LogoutView struct {
	Logout     sqlc.OidcLogout
	ClientName string
	Config     *emailauthnv1.ProjectConfig
	Locale     string
}

type hint struct {
	user    uuid.UUID
	session *uuid.UUID
	client  string
}

func (p *Provider) verifyHint(ctx context.Context, project sqlc.Project, raw string) (*hint, error) {
	keys, err := p.Identities.VerificationKeys(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	claims, err := signing.VerifyIgnoringExpiry(raw, p.Identities.Issuer(project.ID), signing.TypeIDToken, keys)
	if err != nil {
		return nil, nil
	}
	sub, _ := claims["sub"].(string)
	user, err := uuid.Parse(sub)
	if err != nil {
		return nil, nil
	}
	h := &hint{user: user}
	switch aud := claims["aud"].(type) {
	case string:
		h.client = aud
	case []any:
		if len(aud) == 1 {
			h.client, _ = aud[0].(string)
		}
	}
	if azp, ok := claims["azp"].(string); ok {
		h.client = azp
	}
	if sid, ok := claims["sid"].(string); ok {
		if id, err := uuid.Parse(sid); err == nil {
			h.session = &id
		}
	}
	return h, nil
}

func (p *Provider) logout(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	values, ok := formValues(w, r)
	uiLocales := single(values, "ui_locales")
	if !ok {
		p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, textSignOutUnreadable, "")
		return
	}
	for _, name := range logoutParameters {
		if v := values[name]; len(v) > 1 || (len(v) == 1 && len(v[0]) > maxParamLength*2) {
			p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, textSignOutRepeated, name)
			return
		}
	}
	var h *hint
	if raw := single(values, "id_token_hint"); raw != "" {
		var err error
		if h, err = p.verifyHint(ctx, project, raw); err != nil {
			p.Logger.ErrorContext(ctx, "verify id_token_hint failed",
				"error", err,
			)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	clientID := single(values, "client_id")
	if h != nil && clientID != "" && h.client != clientID {
		p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ID_TOKEN_HINT_INVALID, textHintClientMismatch, "")
		return
	}
	if clientID == "" && h != nil {
		clientID = h.client
	}
	var client *sqlc.OidcClient
	if clientID != "" {
		found, ok := p.client(ctx, project, clientID)
		if !ok {
			p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CLIENT_UNKNOWN, textClientUnknown, "")
			return
		}
		client = &found
	}
	returnURI := single(values, "post_logout_redirect_uri")
	switch {
	case returnURI == "":
	case client == nil && single(values, "id_token_hint") != "":
		p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ID_TOKEN_HINT_INVALID, textHintInvalid, "")
		return
	case client == nil:
		p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_POST_LOGOUT_URI_MISMATCH, textReturnWithoutClient, "")
		return
	case !slices.Contains(client.PostLogoutRedirectUris, returnURI):
		p.logoutErrorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_POST_LOGOUT_URI_MISMATCH, textPostLogoutMismatch, "")
		return
	}
	state := single(values, "state")
	caller := identity.Caller{Project: project, Origin: p.origin(r)}
	if h == nil {
		if err := p.confirmLogout(w, r, project, client, returnURI, state, uiLocales); err != nil {
			p.Logger.ErrorContext(ctx, "start logout confirmation failed",
				"error", err,
			)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return
	}
	if err := p.endHinted(ctx, w, r, caller, client, h); err != nil {
		p.Logger.ErrorContext(ctx, "logout failed",
			"error", err,
		)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if returnURI == "" {
		p.signedOutPage(w, r, project, uiLocales)
		return
	}
	target, err := redirect.WithQuery(returnURI, url.Values{"state": {state}})
	if err != nil {
		http.Error(w, "the post-logout redirect URI is not valid", http.StatusBadRequest)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

func (p *Provider) confirmLogout(w http.ResponseWriter, r *http.Request, project sqlc.Project, client *sqlc.OidcClient, returnURI, state, uiLocales string) error {
	cookieHash := flow.CookieHash(flow.EnsureCookie(w, r, p.Secure()))
	now := p.Identities.Now()
	params := sqlc.CreateOidcLogoutParams{
		ID:                    uuid.NewV7(),
		ProjectID:             project.ID,
		PostLogoutRedirectUri: returnURI,
		State:                 state,
		UiLocales:             uiLocales,
		BrowserHash:           cookieHash,
		CreatedAt:             now,
		ExpiresAt:             now.Add(logoutLifetime),
	}
	if client != nil {
		params.OidcClientID = &client.ID
	}
	row, err := p.DB.CreateOidcLogout(r.Context(), params)
	if err != nil {
		return fmt.Errorf("create logout: %w", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, p.PublicURL+hostedLogout+"?"+url.Values{"logout": {row.ID.String()}}.Encode(), http.StatusFound)
	return nil
}

func (p *Provider) endHinted(ctx context.Context, w http.ResponseWriter, r *http.Request, caller identity.Caller, client *sqlc.OidcClient, h *hint) error {
	live, err := p.browserSession(ctx, r, caller.Project)
	if err != nil {
		return err
	}
	ended := []uuid.UUID{}
	if live != nil && live.row.EndUserID == h.user {
		ended = append(ended, live.row.ID)
	}
	if h.session != nil {
		session, err := p.DB.GetSession(ctx, sqlc.GetSessionParams{ProjectID: caller.Project.ID, ID: *h.session})
		switch {
		case err == nil && session.EndUserID == h.user && session.BrowserSessionID != nil && !slices.Contains(ended, *session.BrowserSessionID):
			ended = append(ended, *session.BrowserSessionID)
		case err != nil && !postgres.IsNotFound(err):
			return fmt.Errorf("load hinted session: %w", err)
		}
	}
	if live != nil && live.row.EndUserID == h.user {
		http.SetCookie(w, p.ssoCookie(caller.Project.ID, "", time.Time{}))
	}
	return p.end(ctx, caller, client, h.user, ended, "id_token_hint")
}

func (p *Provider) end(ctx context.Context, caller identity.Caller, client *sqlc.OidcClient, userID uuid.UUID, browsers []uuid.UUID, via string) error {
	return p.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var sessions int64
		for _, id := range browsers {
			n, err := p.endBrowserSession(ctx, q, id)
			if err != nil {
				return err
			}
			sessions += n
		}
		user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: caller.Project.ID, ID: userID})
		if postgres.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		e := securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_OIDC_LOGOUT,
			User:   &user,
			Detail: map[string]any{"via": via, "browser_sessions": len(browsers), "sessions": sessions},
		}
		if client != nil {
			e.ClientID = client.ID.String()
			e.Target = securitylog.Target{Type: "oidc_client", ID: new(client.ID), Label: client.DisplayName, Resource: resource.Format(resource.OidcClient, client.ProjectID, client.ID)}
		}
		return securitylog.Write(ctx, q, caller.Event(e))
	})
}

func logoutID(name string) (uuid.UUID, error) {
	ids, err := resource.Parse(resource.Logout, name)
	if err != nil {
		return uuid.UUID{}, apierr.InvalidArgument("name: %v", err)
	}
	return ids[0].UUID, nil
}

func (p *Provider) loadLogout(ctx context.Context, name string, b Browser) (sqlc.GetOidcLogoutRow, sqlc.Project, error) {
	gone := apierr.New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND, "this sign-out does not exist in this browser; go back to the application and sign out again")
	id, err := logoutID(name)
	if err != nil {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, err
	}
	row, err := p.DB.GetOidcLogout(ctx, id)
	if postgres.IsNotFound(err) {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, gone
	}
	if err != nil {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, fmt.Errorf("load logout: %w", err)
	}
	cookieHash := p.bindingHash(b.Request)
	if len(cookieHash) == 0 || string(cookieHash) != string(row.OidcLogout.BrowserHash) {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, gone
	}
	if !p.Identities.Now().Before(row.OidcLogout.ExpiresAt) {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
			"this sign-out expired; go back to the application and sign out again")
	}
	project, err := p.Identities.Project(ctx, row.OidcLogout.ProjectID)
	if err != nil {
		return sqlc.GetOidcLogoutRow{}, sqlc.Project{}, err
	}
	return row, project, nil
}

func (p *Provider) Logout(ctx context.Context, name string, b Browser) (LogoutView, error) {
	row, project, err := p.loadLogout(ctx, name, b)
	if err != nil {
		return LogoutView{}, err
	}
	if row.OidcLogout.CompletedAt != nil {
		return LogoutView{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED, "this sign-out was already answered")
	}
	config, err := p.Identities.ProjectConfig(ctx, project)
	if err != nil {
		return LogoutView{}, err
	}
	return LogoutView{Logout: row.OidcLogout, ClientName: row.ClientDisplayName, Config: config, Locale: p.locale(b.Request, row.OidcLogout.UiLocales)}, nil
}

func (p *Provider) ConfirmLogout(ctx context.Context, name string, b Browser, confirm bool) (string, error) {
	row, project, err := p.loadLogout(ctx, name, b)
	if err != nil {
		return "", err
	}
	logout := row.OidcLogout
	done, err := p.DB.CompleteOidcLogout(ctx, sqlc.CompleteOidcLogoutParams{ID: logout.ID, CompletedAt: new(p.Identities.Now())})
	if err != nil {
		return "", fmt.Errorf("complete logout: %w", err)
	}
	if done == 0 {
		return "", apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED, "this sign-out was already answered")
	}
	if !confirm {
		return "", nil
	}
	live, err := p.browserSession(ctx, b.Request, project)
	if err != nil {
		return "", err
	}
	if live != nil {
		var client *sqlc.OidcClient
		if logout.OidcClientID != nil {
			found, err := p.DB.GetOidcClient(ctx, sqlc.GetOidcClientParams{ProjectID: project.ID, ID: *logout.OidcClientID})
			if err == nil {
				client = &found
			}
		}
		if err := p.end(ctx, p.caller(project, b.Origin), client, live.user.ID, []uuid.UUID{live.row.ID}, "confirmation"); err != nil {
			return "", err
		}
		if b.Writer != nil {
			http.SetCookie(b.Writer, p.ssoCookie(project.ID, "", time.Time{}))
		}
	}
	if logout.PostLogoutRedirectUri == "" {
		return "", nil
	}
	return redirect.WithQuery(logout.PostLogoutRedirectUri, url.Values{"state": {logout.State}})
}
