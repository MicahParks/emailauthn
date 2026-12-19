package dashboard

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/internal/oauth"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/upstream"
)

type Deps struct {
	Logger     *slog.Logger
	Config     *config.Config
	DB         *postgres.DB
	Keys       *secret.Keyring
	Identities *identity.Service
	Licenses   *license.Store
	OAuth      *oauth.Server
	Renderer   *emailtmpl.Renderer
	Captcha    *captcha.Verifier
	HTTPClient *http.Client
	Sessions   *Sessions
	Upstream   *upstream.Service
	Admin      AdminHandlers
	Version    string

	systemOnce sync.Mutex
	system     *sqlc.Project
}

func (d *Deps) System(ctx context.Context) (sqlc.Project, error) {
	d.systemOnce.Lock()
	defer d.systemOnce.Unlock()
	if d.system != nil {
		return *d.system, nil
	}
	project, err := d.DB.GetSystemProject(ctx)
	if err != nil {
		return sqlc.Project{}, fmt.Errorf("load the system project: %w", err)
	}
	d.system = &project
	return project, nil
}
