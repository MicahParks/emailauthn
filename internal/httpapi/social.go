package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/upstream"
)

const (
	flowResultSize   = 32
	testResultFor    = 5 * time.Minute
	maxCallbackBody  = 64 << 10
	maxProviderError = 300
)

var providerErrorCode = regexp.MustCompile(`^[a-z0-9_.-]{1,64}$`)

type Social struct {
	Logger     *slog.Logger
	Identities *identity.Service
	Upstream   *upstream.Service
}

func (s *Social) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{project}/social/{provider}/callback", s.callback)
	mux.HandleFunc("POST /projects/{project}/social/{provider}/callback", s.callback)
}

func (s *Social) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	r.Body = http.MaxBytesReader(w, r.Body, maxCallbackBody)
	if err := r.ParseForm(); err != nil {
		stateInvalid(w)
		return
	}
	projectID, err := resource.ParseID(r.PathValue("project"))
	state := r.FormValue("state")
	if err != nil || state == "" {
		stateInvalid(w)
		return
	}
	db := s.Identities.DB()
	f, err := db.ClaimFlowByUpstreamState(ctx, secret.Hash(state))
	if err != nil {
		if !postgres.IsNotFound(err) {
			s.Logger.ErrorContext(ctx, "claim the social state failed",
				"error", err,
			)
		}
		stateInvalid(w)
		return
	}
	now := s.Identities.Now()
	if f.ProjectID != projectID || f.SocialProviderID == nil || f.State != "active" || !now.Before(f.ExpiresAt) || len(f.UpstreamSecretSealed) == 0 {
		stateInvalid(w)
		return
	}
	row, err := db.GetSocialProviderByID(ctx, sqlc.GetSocialProviderByIDParams{ProjectID: projectID, ID: *f.SocialProviderID})
	if err != nil || row.Slug != r.PathValue("provider") {
		stateInvalid(w)
		return
	}
	test := f.Intent == "link_identity" && f.UserID == nil
	outcome := s.exchange(ctx, r, f, row, test)
	if test {
		stored, err := db.StoreSocialProviderTestResult(ctx, sqlc.StoreSocialProviderTestResultParams{
			ID:               f.ID,
			Previous:         f.UpstreamSecretSealed,
			UpstreamIdentity: outcome.JSON(),
			CompletedAt:      &now,
			ExpiresAt:        now.Add(testResultFor),
		})
		if err != nil || stored == 0 {
			s.failed(ctx, w, err)
			return
		}
		http.Redirect(w, r, f.UpstreamReturnUri, http.StatusSeeOther)
		return
	}
	result := secret.Token(flowResultSize)
	stored, err := db.StoreFlowUpstreamResult(ctx, sqlc.StoreFlowUpstreamResultParams{
		ID:                 f.ID,
		Previous:           f.UpstreamSecretSealed,
		UpstreamIdentity:   outcome.JSON(),
		UpstreamResultHash: secret.Hash(result),
	})
	if err != nil || stored == 0 {
		s.failed(ctx, w, err)
		return
	}
	target, err := redirect.WithQuery(f.UpstreamReturnUri, url.Values{"flow_result": {result}})
	if err != nil {
		s.failed(ctx, w, err)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Social) exchange(ctx context.Context, r *http.Request, f sqlc.Flow, row sqlc.SocialProvider, test bool) upstream.Outcome {
	outcome := upstream.Outcome{ProviderID: row.ID, Provider: row.Slug}
	if code := r.FormValue("error"); code != "" {
		outcome.Error = "invalid_request"
		if providerErrorCode.MatchString(code) {
			outcome.Error = code
		}
		if test {
			outcome.ErrorDescription = truncate(r.FormValue("error_description"), maxProviderError)
		}
		return outcome
	}
	id, err := s.identity(ctx, r, f, row)
	if err != nil {
		s.Logger.WarnContext(ctx, "social provider sign-in failed",
			"project", row.ProjectID,
			"provider", row.Slug,
			"error", err,
		)
		outcome.Error = upstream.ErrorCode(err)
		if test {
			outcome.ErrorDescription = truncate(err.Error(), maxProviderError)
		}
		return outcome
	}
	outcome.Subject, outcome.Email, outcome.EmailVerified = id.Subject, id.Email, id.EmailVerified
	if test {
		outcome.Claims = id.Claims
	}
	return outcome
}

func (s *Social) identity(ctx context.Context, r *http.Request, f sqlc.Flow, row sqlc.SocialProvider) (upstream.Identity, error) {
	keys := s.Identities.Keys()
	sealed, err := keys.Open(secret.PurposeUpstreamFlow, f.UpstreamSecretSealed)
	if err != nil {
		return upstream.Identity{}, err
	}
	secrets, err := upstream.ParseSecrets(sealed)
	if err != nil {
		return upstream.Identity{}, err
	}
	p, err := upstream.Open(keys, row)
	if err != nil {
		return upstream.Identity{}, err
	}
	callback := upstream.CallbackURI(s.Identities.Issuer(row.ProjectID), row.Slug)
	return s.Upstream.Exchange(ctx, p, callback, r.FormValue("code"), secrets)
}

func (s *Social) failed(ctx context.Context, w http.ResponseWriter, err error) {
	if err != nil {
		s.Logger.ErrorContext(ctx, "store the social result failed",
			"error", err,
		)
	}
	stateInvalid(w)
}

func truncate(text string, n int) string {
	if len(text) <= n {
		return text
	}
	return text[:n]
}

const stateInvalidPage = `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Sign-in expired</title></head>
<body style="font-family: system-ui, sans-serif; max-width: 32rem; margin: 4rem auto; padding: 0 1rem; line-height: 1.5">
<h1 style="font-size: 1.25rem">This sign-in can't continue</h1>
<p>It expired, was already used, or was started somewhere else. Go back to the app and sign in again.</p>
<p style="color: #666; font-size: 0.875rem">SOCIAL_STATE_INVALID</p>
</body>
</html>
`

func stateInvalid(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(stateInvalidPage))
}
