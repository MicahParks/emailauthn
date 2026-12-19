//go:build realsoftware

package realsoftware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/internal/oidc/localinstance"
)

var products = []product{grafana, gitea, oauth2Proxy, openidClient, authjs, spring, aspnet}

func wantEmail(identity map[string]any, key string) error {
	if got, _ := identity[key].(string); !strings.EqualFold(got, endUser) {
		return fmt.Errorf("the product reports %s %q, want %s", key, got, endUser)
	}
	return nil
}

func lastLogout(b *browser) url.Values {
	if len(b.logouts) == 0 {
		return nil
	}
	return b.logouts[len(b.logouts)-1]
}

func logoutKind(b *browser) string {
	q := lastLogout(b)
	switch {
	case q == nil:
		return "local only: the product never sent the browser to end_session_endpoint"
	case q.Get("id_token_hint") != "":
		return "RP-initiated with id_token_hint"
	case slices.Contains(b.trail, confirmedOnHostedPage):
		return "RP-initiated without id_token_hint: the hosted page asked"
	default:
		return "RP-initiated without id_token_hint, refused"
	}
}

var grafana = product{
	name:     "grafana",
	services: []string{"grafana"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3661/login/generic_oauth"},
			PostLogoutRedirectURIs: []string{"http://localhost:3661/login"},
		}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"GRAFANA_CLIENT_ID": c.ID, "GRAFANA_CLIENT_SECRET": c.Secret}
	},
	ready: "http://localhost:3661/api/health",
	probe: "http://localhost:3661/login/generic_oauth",
	version: func(ctx context.Context, _ *run, b *browser) string {
		var health struct {
			Version string `json:"version"`
		}
		_, _ = b.json(ctx, "http://localhost:3661/api/health", &health)
		return "Grafana " + health.Version
	},
	signIn: func(ctx context.Context, _ *run, b *browser) (map[string]any, error) {
		if _, err := b.visit(ctx, "http://localhost:3661/login/generic_oauth"); err != nil {
			return nil, err
		}
		var user map[string]any
		if status, err := b.json(ctx, "http://localhost:3661/api/user", &user); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("/api/user answered %d (%v)", status, err)
		}
		var orgs []struct {
			Role string `json:"role"`
		}
		if _, err := b.json(ctx, "http://localhost:3661/api/user/orgs", &orgs); err != nil || len(orgs) == 0 {
			return user, fmt.Errorf("/api/user/orgs: %v %v", orgs, err)
		}
		identity := map[string]any{"email": user["email"], "login": user["login"], "name": user["name"], "role": orgs[0].Role}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if orgs[0].Role != "Admin" {
			return identity, fmt.Errorf("the groups claim mapped to the role %q, want Admin", orgs[0].Role)
		}
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		end, err := b.navigate(ctx, http.MethodGet, "http://localhost:3661/logout", nil, false)
		if err != nil {
			return "", err
		}
		if end.url.Host != "localhost:3661" || end.url.Path != "/login" {
			return "", fmt.Errorf("the sign-out ended on %s", redact(end.url))
		}
		if status, _ := b.json(ctx, "http://localhost:3661/api/user", nil); status != http.StatusUnauthorized {
			return "", fmt.Errorf("/api/user answered %d after signing out", status)
		}
		return logoutKind(b), nil
	},
}

var gitea = product{
	name:     "gitea",
	services: []string{"gitea"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3662/user/oauth2/example/callback"},
			PostLogoutRedirectURIs: []string{"http://localhost:3662/"},
		}
	},
	env:   func(*run, localinstance.Client) map[string]string { return nil },
	ready: "http://localhost:3662/api/healthz",
	probe: "http://localhost:3662/user/oauth2/example/callback",
	setup: func(ctx context.Context, r *run, c localinstance.Client) error {
		_, err := r.exec(ctx, nil, "-u", "git", "gitea", "gitea", "admin", "auth", "add-oauth",
			"--name", "example",
			"--provider", "openidConnect",
			"--key", c.ID,
			"--secret", c.Secret,
			"--auto-discover-url", r.issuer+"/.well-known/openid-configuration",
			"--scopes", "email",
			"--scopes", "profile",
			"--scopes", "groups",
			"--group-claim-name", "groups",
			"--admin-group", r.admins,
			"--skip-local-2fa",
		)
		return err
	},
	version: func(ctx context.Context, _ *run, b *browser) string {
		var v struct {
			Version string `json:"version"`
		}
		_, _ = b.json(ctx, "http://localhost:3662/api/v1/version", &v)
		return "Gitea " + v.Version
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		end, err := b.visit(ctx, "http://localhost:3662/user/oauth2/example")
		if err != nil {
			return nil, err
		}
		signedInAs := giteaSignedIn.FindStringSubmatch(end.text())
		if end.url.Host != "localhost:3662" || signedInAs == nil {
			return nil, fmt.Errorf("the sign-in ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
		}
		listed, err := r.exec(ctx, nil, "-u", "git", "gitea", "gitea", "admin", "user", "list")
		if err != nil {
			return nil, err
		}
		identity := map[string]any{"login": signedInAs[1], "site_admin_link": strings.Contains(end.text(), "Site Administration")}
		for _, line := range strings.Split(listed, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 5 && fields[1] == signedInAs[1] {
				identity["email"], identity["is_admin"] = fields[2], fields[4]
			}
		}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if identity["is_admin"] != "true" {
			return identity, errors.New("the groups claim did not make the user a site administrator")
		}
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		end, err := b.navigate(ctx, http.MethodGet, "http://localhost:3662/user/logout", nil, false)
		if err != nil {
			return "", err
		}
		if end.url.Host != "localhost:3662" {
			return "", fmt.Errorf("the sign-out ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
		}
		home, err := b.navigate(ctx, http.MethodGet, "http://localhost:3662/", nil, false)
		if err != nil {
			return "", err
		}
		if giteaSignedIn.MatchString(home.text()) {
			return "", errors.New("the home page still shows the user signed in")
		}
		return logoutKind(b), nil
	},
}

var giteaSignedIn = regexp.MustCompile(`Signed in as (\S+)`)

var oauth2Proxy = product{
	name:     "oauth2-proxy",
	services: []string{"oauth2-proxy", "upstream"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{RedirectURIs: []string{"http://localhost:3663/oauth2/callback"}}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"OAUTH2_PROXY_CLIENT_ID": c.ID, "OAUTH2_PROXY_CLIENT_SECRET": c.Secret, "OAUTH2_PROXY_COOKIE_SECRET": randomSecret(24)}
	},
	ready: "http://localhost:3663/ping",
	probe: "http://localhost:3663/oauth2/callback",
	version: func(ctx context.Context, r *run, _ *browser) string {
		out, err := r.exec(ctx, nil, "oauth2-proxy", "/bin/oauth2-proxy", "--version")
		if err != nil {
			return "oauth2-proxy ?"
		}
		fields := strings.Fields(out)
		if i := slices.Index(fields, "oauth2-proxy"); i >= 0 && i+1 < len(fields) {
			return "oauth2-proxy " + fields[i+1]
		}
		return out
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		end, err := b.visit(ctx, "http://localhost:3663/")
		if err != nil {
			return nil, err
		}
		if end.status != http.StatusOK || end.url.Host != "localhost:3663" {
			return nil, fmt.Errorf("the sign-in ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
		}
		var upstream map[string]any
		if status, err := b.json(ctx, "http://localhost:3663/", &upstream); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("the upstream answered %d (%v)", status, err)
		}
		if err := wantEmail(upstream, "email"); err != nil {
			return upstream, err
		}
		if groups, _ := upstream["groups"].(string); !strings.Contains(groups, r.admins) {
			return upstream, fmt.Errorf("the upstream got groups %q, want the admins group", groups)
		}
		return upstream, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		resp, err := b.send(ctx, http.MethodGet, "http://localhost:3663/oauth2/sign_out", nil)
		if err != nil {
			return "", err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			return "", fmt.Errorf("/oauth2/sign_out answered %d", resp.StatusCode)
		}
		if status, _ := b.json(ctx, "http://localhost:3663/oauth2/userinfo", nil); status != http.StatusUnauthorized {
			return "", fmt.Errorf("/oauth2/userinfo answered %d after signing out", status)
		}
		return "back-channel: --backend-logout-url calls end_session_endpoint with id_token_hint from the server", nil
	},
}

func groupsInclude(v any, id string) bool {
	groups, _ := v.([]any)
	return slices.Contains(groups, any(id))
}

func appVersion(ctx context.Context, b *browser, target string, keys ...string) string {
	var v map[string]string
	if _, err := b.json(ctx, target, &v); err != nil {
		return "?"
	}
	var parts []string
	for _, k := range keys {
		parts = append(parts, v[k])
	}
	return strings.Join(parts, " ")
}

var openidClient = product{
	name:     "openid-client",
	services: []string{"openid-client"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3665/callback"},
			PostLogoutRedirectURIs: []string{"http://localhost:3665/signed-out"},
			IntrospectionAllowed:   true,
		}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"OPENID_CLIENT_CLIENT_ID": c.ID, "OPENID_CLIENT_CLIENT_SECRET": c.Secret}
	},
	ready: "http://localhost:3665/healthz",
	probe: "http://localhost:3665/callback",
	version: func(ctx context.Context, _ *run, b *browser) string {
		return "openid-client " + appVersion(ctx, b, "http://localhost:3665/version", "openidClient") + " (Node " + appVersion(ctx, b, "http://localhost:3665/version", "node") + ")"
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		end, err := b.visit(ctx, "http://localhost:3665/login")
		if err != nil {
			return nil, err
		}
		var me struct {
			Claims        map[string]any `json:"claims"`
			Userinfo      map[string]any `json:"userinfo"`
			Introspection map[string]any `json:"introspection"`
			Alg           string         `json:"alg"`
		}
		if status, err := b.json(ctx, "http://localhost:3665/me", &me); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("/me answered %d (%v); the sign-in ended on %s %d: %s", status, err, redact(end.url), end.status, truncate(end.text(), 300))
		}
		identity := map[string]any{"email": me.Claims["email"], "name": me.Claims["name"], "userinfo_email": me.Userinfo["email"], "introspection_active": me.Introspection["active"], "alg": me.Alg}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if err := wantEmail(identity, "userinfo_email"); err != nil {
			return identity, err
		}
		if !groupsInclude(me.Claims["groups"], r.admins) || me.Introspection["active"] != true {
			return identity, fmt.Errorf("groups %v, introspection %v", me.Claims["groups"], me.Introspection)
		}
		var refreshed struct {
			Rotated bool           `json:"rotated"`
			Claims  map[string]any `json:"claims"`
		}
		if status, err := b.json(ctx, "http://localhost:3665/refresh", &refreshed); err != nil || status != http.StatusOK || !refreshed.Rotated {
			return identity, fmt.Errorf("refresh answered %d (%v), rotated %v", status, err, refreshed.Rotated)
		}
		identity["refresh_rotated"] = refreshed.Rotated
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		end, err := b.navigate(ctx, http.MethodPost, "http://localhost:3665/logout", url.Values{}, false)
		if err != nil {
			return "", err
		}
		if end.url.String() != "http://localhost:3665/signed-out?state="+queryOf(end.url.String()).Get("state") || queryOf(end.url.String()).Get("state") == "" {
			return "", fmt.Errorf("the sign-out ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
		}
		if status, _ := b.json(ctx, "http://localhost:3665/me", nil); status != http.StatusUnauthorized {
			return "", fmt.Errorf("/me answered %d after signing out", status)
		}
		return logoutKind(b), nil
	},
}

var authjs = product{
	name:     "authjs",
	services: []string{"authjs"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3666/auth/callback/example"},
			PostLogoutRedirectURIs: []string{"http://localhost:3666/signed-out"},
		}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"AUTHJS_CLIENT_ID": c.ID, "AUTHJS_CLIENT_SECRET": c.Secret, "AUTHJS_SECRET": randomSecret(32)}
	},
	ready: "http://localhost:3666/healthz",
	probe: "http://localhost:3666/auth/callback/example",
	version: func(ctx context.Context, _ *run, b *browser) string {
		return "@auth/express " + appVersion(ctx, b, "http://localhost:3666/version", "authExpress") + ", @auth/core " + appVersion(ctx, b, "http://localhost:3666/version", "authCore") + ", Express " + appVersion(ctx, b, "http://localhost:3666/version", "express")
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		var csrf struct {
			CSRFToken string `json:"csrfToken"`
		}
		if status, err := b.json(ctx, "http://localhost:3666/auth/csrf", &csrf); err != nil || status != http.StatusOK || csrf.CSRFToken == "" {
			return nil, fmt.Errorf("/auth/csrf answered %d (%v)", status, err)
		}
		end, err := b.navigate(ctx, http.MethodPost, "http://localhost:3666/auth/signin/example", url.Values{"csrfToken": {csrf.CSRFToken}, "callbackUrl": {"http://localhost:3666/me"}}, true)
		if err != nil {
			return nil, err
		}
		var session struct {
			User map[string]any `json:"user"`
		}
		if status, err := b.json(ctx, "http://localhost:3666/me", &session); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("/me answered %d (%v); the sign-in ended on %s %d: %s", status, err, redact(end.url), end.status, truncate(end.text(), 300))
		}
		identity := map[string]any{"email": session.User["email"], "name": session.User["name"], "groups": session.User["groups"]}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if !groupsInclude(session.User["groups"], r.admins) {
			return identity, fmt.Errorf("the session's groups are %v", session.User["groups"])
		}
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		end, err := b.navigate(ctx, http.MethodPost, "http://localhost:3666/logout", url.Values{}, false)
		if err != nil {
			return "", err
		}
		if end.url.Host != "localhost:3666" || end.url.Path != "/signed-out" {
			return "", fmt.Errorf("the sign-out ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
		}
		if status, _ := b.json(ctx, "http://localhost:3666/me", nil); status != http.StatusUnauthorized {
			return "", fmt.Errorf("/me answered %d after signing out", status)
		}
		return logoutKind(b), nil
	},
}

func wantAuthorize(b *browser, key, want string) error {
	if len(b.authorize) == 0 {
		return errors.New("the product never sent the browser to the authorization endpoint")
	}
	if got := b.authorize[0].Get(key); got != want {
		return fmt.Errorf("the authorization request sent %s %q, want %q", key, got, want)
	}
	return nil
}

func wantSignedOut(ctx context.Context, b *browser, end page, host, me string) error {
	if end.url.Host != host || end.url.Path != "/signed-out" {
		return fmt.Errorf("the sign-out ended on %s %d: %s", redact(end.url), end.status, truncate(end.text(), 300))
	}
	if status, _ := b.json(ctx, me, nil); status == http.StatusOK {
		return fmt.Errorf("%s answered %d after signing out", me, status)
	}
	return nil
}

var springCSRF = regexp.MustCompile(`name="_csrf"[^>]*value="([^"]+)"|value="([^"]+)"[^>]*name="_csrf"`)

var spring = product{
	name:     "spring",
	services: []string{"spring"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3667/login/oauth2/code/example"},
			PostLogoutRedirectURIs: []string{"http://localhost:3667/signed-out"},
		}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"SPRING_CLIENT_ID": c.ID, "SPRING_CLIENT_SECRET": c.Secret}
	},
	ready: "http://localhost:3667/healthz",
	probe: "http://localhost:3667/login/oauth2/code/example",
	unsupported: map[string]string{
		"EdDSA": "Spring Security's SignatureAlgorithm has no EdDSA, so OAuth 2.0 login cannot verify the ID token: invalid_id_token, Another algorithm expected",
	},
	version: func(ctx context.Context, _ *run, b *browser) string {
		target := "http://localhost:3667/version"
		return "Spring Boot " + appVersion(ctx, b, target, "springBoot") + ", Spring Security " + appVersion(ctx, b, target, "springSecurity") + " (Java " + appVersion(ctx, b, target, "java") + ")"
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		end, err := b.visit(ctx, "http://localhost:3667/oauth2/authorization/example")
		if err != nil {
			return nil, err
		}
		var me struct {
			Email       string   `json:"email"`
			Name        string   `json:"name"`
			Authorities []string `json:"authorities"`
			Alg         string   `json:"alg"`
		}
		if status, err := b.json(ctx, "http://localhost:3667/me", &me); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("/me answered %d (%v); the sign-in ended on %s %d: %s", status, err, redact(end.url), end.status, truncate(end.text(), 300))
		}
		identity := map[string]any{"email": me.Email, "name": me.Name, "authorities": me.Authorities, "alg": me.Alg}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if !slices.Contains(me.Authorities, "ROLE_ADMIN") || !slices.Contains(me.Authorities, "GROUP_"+r.admins) {
			return identity, fmt.Errorf("the authorities mapper gave %v, want ROLE_ADMIN and GROUP_%s", me.Authorities, r.admins)
		}
		if status, err := b.json(ctx, "http://localhost:3667/admin", nil); err != nil || status != http.StatusOK {
			return identity, fmt.Errorf("/admin, which requires ROLE_ADMIN, answered %d (%v)", status, err)
		}
		if err := wantAuthorize(b, "code_challenge_method", "S256"); err != nil {
			return identity, err
		}
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		confirm, err := b.navigate(ctx, http.MethodGet, "http://localhost:3667/logout", nil, false)
		if err != nil {
			return "", err
		}
		m := springCSRF.FindStringSubmatch(string(confirm.body))
		if m == nil {
			return "", fmt.Errorf("GET /logout answered %d without a CSRF token: %s", confirm.status, truncate(confirm.text(), 300))
		}
		token := m[1] + m[2]
		end, err := b.navigate(ctx, http.MethodPost, "http://localhost:3667/logout", url.Values{"_csrf": {token}}, false)
		if err != nil {
			return "", err
		}
		if err := wantSignedOut(ctx, b, end, "localhost:3667", "http://localhost:3667/me"); err != nil {
			return "", err
		}
		return logoutKind(b), nil
	},
}

var aspnet = product{
	name:     "aspnet",
	services: []string{"aspnet"},
	client: func(*run) localinstance.ClientSpec {
		return localinstance.ClientSpec{
			RedirectURIs:           []string{"http://localhost:3668/signin-oidc"},
			PostLogoutRedirectURIs: []string{"http://localhost:3668/signout-callback-oidc"},
		}
	},
	env: func(_ *run, c localinstance.Client) map[string]string {
		return map[string]string{"ASPNET_CLIENT_ID": c.ID, "ASPNET_CLIENT_SECRET": c.Secret}
	},
	ready: "http://localhost:3668/healthz",
	probe: "http://localhost:3668/signin-oidc",
	unsupported: map[string]string{
		"EdDSA": "Microsoft.IdentityModel reads no OKP key from the JWKS, so the handler cannot verify the ID token: IDX10503",
	},
	version: func(ctx context.Context, _ *run, b *browser) string {
		target := "http://localhost:3668/version"
		return "ASP.NET Core " + appVersion(ctx, b, target, "aspnetCore") + " (.NET " + appVersion(ctx, b, target, "dotnet") + ")"
	},
	signIn: func(ctx context.Context, r *run, b *browser) (map[string]any, error) {
		end, err := b.visit(ctx, "http://localhost:3668/login")
		if err != nil {
			return nil, err
		}
		var me struct {
			Email            string   `json:"email"`
			Name             string   `json:"name"`
			Groups           []string `json:"groups"`
			IsAdmin          bool     `json:"isAdmin"`
			SavedIDToken     bool     `json:"savedIdToken"`
			SavedAccessToken bool     `json:"savedAccessToken"`
			Alg              string   `json:"alg"`
		}
		if status, err := b.json(ctx, "http://localhost:3668/me", &me); err != nil || status != http.StatusOK {
			return nil, fmt.Errorf("/me answered %d (%v); the sign-in ended on %s %d: %s", status, err, redact(end.url), end.status, truncate(end.text(), 300))
		}
		identity := map[string]any{"email": me.Email, "name": me.Name, "groups": me.Groups, "is_admin": me.IsAdmin, "alg": me.Alg}
		if err := wantEmail(identity, "email"); err != nil {
			return identity, err
		}
		if !me.IsAdmin || !slices.Contains(me.Groups, r.admins) {
			return identity, fmt.Errorf("groups %v, IsInRole(admins) %v", me.Groups, me.IsAdmin)
		}
		if !me.SavedIDToken || !me.SavedAccessToken {
			return identity, fmt.Errorf("SaveTokens kept the ID token %v and the access token %v", me.SavedIDToken, me.SavedAccessToken)
		}
		if status, err := b.json(ctx, "http://localhost:3668/admin", nil); err != nil || status != http.StatusOK {
			return identity, fmt.Errorf("/admin, which requires the admins group, answered %d (%v)", status, err)
		}
		if err := wantAuthorize(b, "response_mode", "form_post"); err != nil {
			return identity, err
		}
		if err := wantAuthorize(b, "code_challenge_method", "S256"); err != nil {
			return identity, err
		}
		return identity, nil
	},
	signOut: func(ctx context.Context, _ *run, b *browser) (string, error) {
		end, err := b.navigate(ctx, http.MethodPost, "http://localhost:3668/logout", url.Values{}, false)
		if err != nil {
			return "", err
		}
		if err := wantSignedOut(ctx, b, end, "localhost:3668", "http://localhost:3668/me"); err != nil {
			return "", err
		}
		return logoutKind(b), nil
	},
}
