package app

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1/hostedv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/delivery"
	"github.com/MicahParks/emailauthn/internal/dnscheck"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/httpapi"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/janitor"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/mcpserver"
	"github.com/MicahParks/emailauthn/internal/metrics"
	"github.com/MicahParks/emailauthn/internal/oauth"
	"github.com/MicahParks/emailauthn/internal/oidc"
	"github.com/MicahParks/emailauthn/internal/openapi"
	"github.com/MicahParks/emailauthn/internal/policy"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/reseal"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/admin"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
	"github.com/MicahParks/emailauthn/internal/rpc/hosted"
	"github.com/MicahParks/emailauthn/internal/rpc/product"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/upstream"
	"github.com/MicahParks/emailauthn/internal/web"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

type Options struct {
	Config       *config.Config
	Logger       *slog.Logger
	Version      string
	Commit       string
	DB           *postgres.DB
	SystemSender mail.Sender
	HTTPClient   *http.Client
	Now          func() time.Time

	Resolver         dnscheck.Resolver
	ClientMetadata   *http.Client
	LicensePublicKey ed25519.PublicKey
	Released         time.Time
	PasswordFloor    *time.Duration
}

type App struct {
	Handler    http.Handler
	Identities *identity.Service
	Dashboard  *dashboard.Deps
	Webhooks   *webhook.Worker
	Janitor    *janitor.Janitor
	Stdout     *securitylog.Stdout
	Reseal     func(ctx context.Context)
	Started    func(ctx context.Context) error
}

func (a *App) Run(ctx context.Context) {
	var workers sync.WaitGroup
	workers.Go(func() { a.Reseal(ctx) })
	workers.Go(func() { a.Webhooks.Run(ctx) })
	workers.Go(func() { a.Janitor.Run(ctx) })
	workers.Wait()
}

func (a *App) RunSinks(ctx context.Context) {
	if a.Stdout != nil {
		a.Stdout.Run(ctx)
	}
}

func New(ctx context.Context, o Options) (*App, error) {
	cfg, l := o.Config, o.Logger
	if err := o.DB.Migrate(ctx, l); err != nil {
		return nil, err
	}
	keys, err := cfg.Keyring()
	if err != nil {
		return nil, err
	}
	sealed, err := reseal.Check(ctx, o.DB, keys)
	if err != nil {
		return nil, err
	}
	renderer, err := emailtmpl.New()
	if err != nil {
		return nil, err
	}
	client := o.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	now := o.Now
	if now == nil {
		now = time.Now
	}
	social := upstream.New(upstream.Options{Client: client, AllowPrivateIssuers: cfg.Social.AllowPrivateIssuers, Now: now})
	licenses, err := openLicense(cfg, o.LicensePublicKey, o.Released, now)
	if err != nil {
		return nil, err
	}
	logLicense(ctx, l, licenses.Status())

	systemSender := o.SystemSender
	if systemSender == nil && !cfg.Local {
		systemSender, err = mail.NewSystem(ctx, cfg.SystemEmail, client)
		if err != nil {
			return nil, fmt.Errorf("system email: %w", err)
		}
	}
	captchaVerifier := &captcha.Verifier{Client: client}
	guard := abuse.NewGuard(keys, captchaVerifier)
	floor := identity.PasswordFloor
	if o.PasswordFloor != nil {
		floor = *o.PasswordFloor
	}
	identities := identity.New(identity.Options{
		Logger:        l,
		DB:            o.DB,
		Keys:          keys,
		Guard:         guard,
		Renderer:      renderer,
		HTTPClient:    client,
		SystemSender:  systemSender,
		Local:         cfg.Local,
		APIURL:        cfg.APIURL(),
		Now:           o.Now,
		PasswordFloor: floor,
	})
	if err := ensureSystemProject(ctx, o.DB, identities); err != nil {
		return nil, err
	}
	policies := policy.New(o.DB, cfg.PublicURL)
	if err := policies.ApplySystem(ctx, l, cfg.AdminMFA, cfg.AdminPassword); err != nil {
		return nil, err
	}
	if err := reconcileAdmins(ctx, l, o.DB, cfg.Admins); err != nil {
		return nil, err
	}
	if err := securitylog.ConfigureInstanceWebhook(ctx, o.DB.Queries, keys, cfg.SecurityEvents.WebhookURL, cfg.SecurityEvents.WebhookSecret); err != nil {
		return nil, err
	}
	var stdout *securitylog.Stdout
	if cfg.SecurityEvents.Stdout {
		stdout = securitylog.NewStdout(l, o.DB, os.Stdout)
	}
	licenseKind, licenseID := bootLicense(licenses.Status())
	boot := securitylog.Boot{
		Version:      o.Version,
		Fingerprints: cfg.Fingerprints(keys),
		Unchanged:    func(name, fingerprint string) bool { return cfg.Unchanged(keys, name, fingerprint) },
		License:      licenseKind,
		LicenseID:    licenseID,
	}

	adminDeps := &admin.Deps{
		Logger:     l,
		Config:     cfg,
		DB:         o.DB,
		Identities: identities,
		Policies:   policies,
		Upstream:   social,
		Renderer:   renderer,
		HTTPClient: client,
		Resolver:   o.Resolver,
	}
	servers := admin.New(adminDeps)
	deps := &dashboard.Deps{
		Logger:     l,
		Config:     cfg,
		DB:         o.DB,
		Keys:       keys,
		Identities: identities,
		Licenses:   licenses,
		Renderer:   renderer,
		Captcha:    captchaVerifier,
		HTTPClient: client,
		Upstream:   social,
		Admin:      dashboard.AdminHandlers{Accounts: servers.Accounts},
		Version:    o.Version,
	}
	deps.Sessions = &dashboard.Sessions{
		Identities:     identities,
		DB:             o.DB,
		System:         deps.System,
		PublicURL:      cfg.PublicURL,
		ClientIPHeader: cfg.ClientIPHeader,
	}
	metadataClient := o.ClientMetadata
	if metadataClient == nil {
		metadataClient = oauth.MetadataClient(cfg.MCP.AllowPrivateClients)
	}
	deps.OAuth = &oauth.Server{
		Logger:    l,
		DB:        o.DB,
		Keys:      keys,
		Clients:   oauth.NewClients(metadataClient, now),
		PublicURL: cfg.PublicURL,
		Enabled:   cfg.MCP.Enabled,
		Now:       now,
	}
	counters := metrics.New(o.Version, o.Commit)
	document, err := openapi.New(cfg.APIURL())
	if err != nil {
		return nil, err
	}
	agents, err := mcpserver.New(mcpserver.Options{
		Logger:         l,
		Metrics:        counters,
		Admin:          servers,
		OAuth:          deps.OAuth,
		Version:        o.Version,
		ClientIPHeader: cfg.ClientIPHeader,
		Local:          cfg.Local,
	})
	if err != nil {
		return nil, err
	}
	provider := &oidc.Provider{
		Logger:         l,
		DB:             o.DB,
		Identities:     identities,
		Engine:         flow.New(identities, flow.Hooks{}),
		PublicURL:      cfg.PublicURL,
		ClientIPHeader: cfg.ClientIPHeader,
	}
	inbound := &httpapi.Webhooks{
		Logger:     l,
		DB:         o.DB,
		Identities: identities,
		SNS:        &delivery.SNSVerifier{Client: client},
		Client:     client,
	}
	handler := httpapi.New(httpapi.Options{
		Logger:     l,
		DB:         o.DB,
		Identities: identities,
		Policies:   policies,
		Product: &product.Authenticator{
			DB:             o.DB,
			Identities:     identities,
			ClientIPHeader: cfg.ClientIPHeader,
		},
		Version:      o.Version,
		Commit:       o.Commit,
		Web:          web.FS(),
		Metrics:      counters,
		MetricsToken: cfg.MetricsToken,
		Groups: []httpapi.Group{
			{
				Interceptors: []connect.ServerInterceptor{dashboard.RequireAccount()},
				Middleware:   deps.Sessions.Middleware,
				Register:     deps.Register,
			},
			{
				Middleware: func(next http.Handler) http.Handler {
					return hosted.Middleware(cfg.ClientIPHeader, next)
				},
				Register: func(server *connect.Server) {
					hostedv1connect.RegisterLoginServiceHandler(server, &hosted.LoginServer{Provider: provider})
				},
			},
			{
				Interceptors: []connect.ServerInterceptor{adminDeps.Authenticate()},
				Middleware:   deps.Sessions.Middleware,
				Register:     servers.Register,
			},
		},
		Routes: []func(*http.ServeMux){
			provider.Register,
			inbound.Register,
			deps.OAuth.Register,
			document.Register,
			(&httpapi.Social{Logger: l, Identities: identities, Upstream: social}).Register,
		},
		Root: []func(*http.ServeMux){deps.OAuth.RegisterRoot, agents.Register},
	})
	return &App{
		Handler:    handler,
		Identities: identities,
		Dashboard:  deps,
		Webhooks: &webhook.Worker{
			Logger: l,
			DB:     o.DB,
			Keys:   keys,
			Client: webhook.NewClient(),
			Now:    now,
		},
		Janitor: &janitor.Janitor{Logger: l, DB: o.DB, Identities: identities, Now: now, SecurityEventRetentionDays: cfg.SecurityEvents.RetentionDays},
		Stdout:  stdout,
		Started: func(ctx context.Context) error { return securitylog.RecordBoot(ctx, o.DB, boot) },
		Reseal: func(ctx context.Context) {
			if err := reseal.Run(ctx, l, o.DB, keys, sealed); err != nil && ctx.Err() == nil {
				l.ErrorContext(ctx, "re-sealing under the current encryption key failed; it runs again at the next start",
					"error", err,
				)
			}
		},
	}, nil
}

func openLicense(cfg *config.Config, publicKey ed25519.PublicKey, released time.Time, now func() time.Time) (*license.Store, error) {
	choice, err := cfg.License.Choice()
	if err != nil {
		return nil, err
	}
	if released.IsZero() {
		released = license.Released()
	}
	licenses, err := license.Open(license.Options{Choice: choice, PublicKey: publicKey, Released: released, Now: now})
	if err != nil {
		return nil, fmt.Errorf("EMAILAUTHN_LICENSE_KEY: %w", err)
	}
	return licenses, nil
}

func bootLicense(status license.Status) (kind, id string) {
	switch status.State {
	case license.Unchosen:
		return "none", ""
	case license.CommunityLicensed:
		return string(license.Community), ""
	case license.FreeTrialLicensed, license.FreeTrialEnded:
		return string(license.FreeTrial), ""
	}
	return "key", status.License.GetId()
}

func logLicense(ctx context.Context, l *slog.Logger, status license.Status) {
	switch status.State {
	case license.Licensed:
		l.InfoContext(ctx, "licensed",
			"licensee", status.License.GetLicensee(),
		)
	case license.Unchosen:
		l.InfoContext(ctx, "no license set, which local mode allows: an instance that sends email needs EMAILAUTHN_LICENSE_FREE or EMAILAUTHN_LICENSE_KEY")
	case license.Revoked:
		l.WarnContext(ctx, "the license key was revoked: set another license",
			"licensee", status.License.GetLicensee(),
			"id", status.License.GetId(),
		)
	case license.FreeTrialEnded:
		l.WarnContext(ctx, "Free Trial has ended: set another license",
			"trialEnd", status.TrialEnd.Format(time.DateOnly),
		)
	case license.UpdatesEnded:
		l.WarnContext(ctx, "this build was released after the license key's updates ended: renew, or run an earlier version",
			"updateEnd", status.License.GetUpdateEndTime().AsTime().Format(time.DateOnly),
		)
	case license.CommunityLicensed:
		l.InfoContext(ctx, "free license",
			"license", string(license.Community),
		)
	case license.FreeTrialLicensed:
		l.InfoContext(ctx, "free license",
			"license", string(license.FreeTrial),
			"trialEnd", status.TrialEnd.Format(time.DateOnly),
		)
	}
}

func reconcileAdmins(ctx context.Context, l *slog.Logger, db *postgres.DB, admins []string) error {
	var changed []sqlc.ReconcileInstanceAdminsRow
	err := db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		changed, err = q.ReconcileInstanceAdmins(ctx, admins)
		if err != nil {
			return err
		}
		for _, account := range changed {
			err := securitylog.Write(ctx, q, securitylog.Event{
				Type:   emailauthnv1.EventType_EVENT_TYPE_ACCOUNT_UPDATED,
				Origin: securitylog.Origin{Source: securitylog.SourceSystem},
				Actor:  securitylog.Actor{Kind: securitylog.ActorSystem},
				Email:  account.Email,
				Target: securitylog.Target{Type: "account", ID: &account.ID, Label: account.Email, Resource: resource.Format(resource.Account, account.ID)},
				Detail: map[string]any{"fields": []string{"instance_admin"}, "instance_admin": account.InstanceAdmin},
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("reconcile instance admins with EMAILAUTHN_ADMINS: %w", err)
	}
	for _, account := range changed {
		l.InfoContext(ctx, "instance admin changed to match EMAILAUTHN_ADMINS",
			"email", account.Email,
			"instance_admin", account.InstanceAdmin,
		)
	}
	return nil
}

func ensureSystemProject(ctx context.Context, db *postgres.DB, identities *identity.Service) error {
	_, err := db.GetSystemProject(ctx)
	if err == nil {
		return nil
	}
	if !postgres.IsNotFound(err) {
		return fmt.Errorf("look for the system project: %w", err)
	}
	err = db.Tx(ctx, func(q *sqlc.Queries) error {
		_, err := project.Provision(ctx, q, identities, "EmailAuthn", true)
		return err
	})
	if err != nil && !postgres.IsUniqueViolation(err) {
		return fmt.Errorf("create the system project: %w", err)
	}
	return nil
}
