package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type Role = adminv1.MemberRole

const (
	Owner     = adminv1.MemberRole_MEMBER_ROLE_OWNER
	Admin     = adminv1.MemberRole_MEMBER_ROLE_ADMIN
	Developer = adminv1.MemberRole_MEMBER_ROLE_DEVELOPER
	Viewer    = adminv1.MemberRole_MEMBER_ROLE_VIEWER
)

const (
	bootstrapLabel = "bootstrap"
	signInOrToken  = "sign in, or send a personal access token as `Authorization: Bearer ea_pat_…`"
)

func rank(r Role) int {
	switch r {
	case Owner:
		return 4
	case Admin:
		return 3
	case Developer:
		return 2
	case Viewer:
		return 1
	default:
		return 0
	}
}

type Caller struct {
	Account  sqlc.Account
	Email    string
	Kind     securitylog.ActorKind
	Token    *sqlc.PersonalAccessToken
	ReadOnly bool
	Agent    string
	Origin   securitylog.Origin
}

func (c Caller) InstanceAdmin() bool {
	return c.Kind == securitylog.ActorBootstrapToken || c.Account.InstanceAdmin
}

func (c Caller) AccountID() *uuid.UUID {
	if c.Kind == securitylog.ActorBootstrapToken {
		return nil
	}
	id := c.Account.ID
	return &id
}

func (c Caller) Actor() securitylog.Actor {
	switch c.Kind {
	case securitylog.ActorBootstrapToken:
		return securitylog.Actor{Kind: c.Kind, Label: bootstrapLabel}
	case securitylog.ActorPersonalToken:
		id := c.Token.ID
		return securitylog.Actor{Kind: c.Kind, ID: &id, Label: fmt.Sprintf("%s via %s (%s…)", c.Email, c.Token.DisplayName, c.Token.Prefix)}
	default:
		id := c.Account.ID
		return securitylog.Actor{Kind: securitylog.ActorAccount, ID: &id, Label: c.Email, Agent: c.Agent}
	}
}

func (c Caller) Creator() string {
	switch c.Kind {
	case securitylog.ActorBootstrapToken:
		return bootstrapLabel
	case securitylog.ActorPersonalToken:
		return c.Token.DisplayName
	default:
		return c.Email
	}
}

func (c Caller) origin() securitylog.Origin {
	o := c.Origin
	o.Actor = c.Actor()
	return o
}

func (c Caller) key() string {
	if c.Kind == securitylog.ActorBootstrapToken {
		return bootstrapLabel
	}
	return resource.Format(resource.Account, c.Account.ID)
}

func (c Caller) writable() error {
	if c.ReadOnly {
		return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_READ_ONLY, "this token is read-only")
	}
	return nil
}

type Scope struct {
	Caller  Caller
	Project sqlc.Project
	Role    Role
}

func (s Scope) Identity() identity.Caller {
	return identity.Caller{Project: s.Project, Trusted: true, Origin: s.Caller.origin()}
}

func (s Scope) Actor() securitylog.Actor {
	return s.Caller.Actor()
}

func (s Scope) Name() string {
	return resource.Format(resource.Project, s.Project.ID)
}

func (s Scope) Require(min Role) error {
	if rank(s.Role) < rank(min) {
		return apierr.PermissionDenied("this needs the %s role; yours is %s", wire.EnumText(min), wire.EnumText(s.Role))
	}
	return nil
}

func (s Scope) Event(e securitylog.Event) securitylog.Event {
	e.Project = s.Project
	e.Origin = s.Caller.origin()
	return e
}

type callerKey struct{}

func callerFrom(ctx context.Context) (Caller, bool) {
	if caller, ok := ctx.Value(callerKey{}).(Caller); ok {
		return caller, true
	}
	p, ok := dashboard.PrincipalFrom(ctx)
	if !ok {
		return Caller{}, false
	}
	return Caller{
		Account: p.Account,
		Email:   p.Email,
		Kind:    securitylog.ActorAccount,
		Agent:   p.Agent,
		Origin:  p.Origin(),
	}, true
}

func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

func (d *Deps) Authenticate() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, ok := connect.CallInfoForServerContext(ctx)
			if !ok {
				return errors.New("no call info on the context")
			}
			header := info.RequestHeader()
			token, bearer := strings.CutPrefix(header.Get("Authorization"), "Bearer ")
			if !bearer {
				if _, ok := dashboard.PrincipalFrom(ctx); !ok {
					return apierr.Unauthenticated(signInOrToken)
				}
				return next(ctx, spec, stream)
			}
			origin := securitylog.Origin{
				IP:        clientip.From(header, info.PeerAddr, d.Config.ClientIPHeader),
				UserAgent: header.Get("User-Agent"),
				Source:    securitylog.SourceAdminAPI,
			}
			caller, err := d.authenticate(ctx, strings.TrimSpace(token), origin)
			if err != nil {
				return err
			}
			if caller.Kind == securitylog.ActorBootstrapToken {
				d.Logger.InfoContext(ctx, "bootstrap token used",
					"procedure", spec.Procedure,
					"ip", origin.IP,
				)
			}
			return next(WithCaller(ctx, caller), spec, stream)
		}
	}
}

func (d *Deps) authenticate(ctx context.Context, token string, origin securitylog.Origin) (Caller, error) {
	invalid := apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID,
		"send a personal access token as `Authorization: Bearer ea_pat_…`; this one is missing, revoked, or expired")
	if apikey.IsBootstrapToken(token) {
		if !apikey.MatchesBootstrapToken(token, d.Config.BootstrapToken) {
			return Caller{}, invalid
		}
		return Caller{Kind: securitylog.ActorBootstrapToken, Origin: origin}, nil
	}
	if !apikey.IsPersonalAccessToken(token) {
		return Caller{}, invalid
	}
	now := d.Identities.Now()
	row, err := d.DB.AuthenticatePersonalAccessToken(ctx, sqlc.AuthenticatePersonalAccessTokenParams{SecretHash: secret.Hash(token), Now: now})
	if postgres.IsNotFound(err) {
		return Caller{}, invalid
	}
	if err != nil {
		return Caller{}, fmt.Errorf("look up personal access token: %w", err)
	}
	pat := row.PersonalAccessToken
	if pat.LastUsedAt == nil || now.Sub(*pat.LastUsedAt) >= hour {
		if err := d.DB.TouchPersonalAccessToken(ctx, sqlc.TouchPersonalAccessTokenParams{ID: pat.ID, Now: now}); err != nil {
			return Caller{}, fmt.Errorf("record personal access token use: %w", err)
		}
	}
	return Caller{
		Account:  row.Account,
		Email:    row.Email,
		Kind:     securitylog.ActorPersonalToken,
		Token:    &pat,
		ReadOnly: pat.ReadOnly,
		Origin:   origin,
	}, nil
}

func (d *Deps) Caller(ctx context.Context) (Caller, error) {
	caller, ok := callerFrom(ctx)
	if !ok {
		return Caller{}, apierr.Unauthenticated(signInOrToken)
	}
	return caller, nil
}

func (d *Deps) InstanceAdmin(ctx context.Context, write bool) (Caller, error) {
	caller, err := d.Caller(ctx)
	if err != nil {
		return Caller{}, err
	}
	if !caller.InstanceAdmin() {
		return Caller{}, apierr.PermissionDenied("only an instance admin may do this")
	}
	if write {
		if err := caller.writable(); err != nil {
			return Caller{}, err
		}
	}
	return caller, nil
}

func (d *Deps) Read(ctx context.Context, project uuid.UUID, min Role) (Scope, error) {
	caller, err := d.Caller(ctx)
	if err != nil {
		return Scope{}, err
	}
	notFound := apierr.NotFound("project %s does not exist", project)
	row, err := d.DB.GetProject(ctx, project)
	if postgres.IsNotFound(err) || (err == nil && row.System) {
		return Scope{}, notFound
	}
	if err != nil {
		return Scope{}, fmt.Errorf("load project: %w", err)
	}
	scope := Scope{Caller: caller, Project: row, Role: Owner}
	if !caller.InstanceAdmin() {
		role, err := d.DB.GetProjectMemberRole(ctx, sqlc.GetProjectMemberRoleParams{ProjectID: project, AccountID: caller.Account.ID})
		if postgres.IsNotFound(err) {
			return Scope{}, notFound
		}
		if err != nil {
			return Scope{}, fmt.Errorf("load membership: %w", err)
		}
		scope.Role = wire.EnumOf[Role](role)
	}
	return scope, scope.Require(min)
}

func (d *Deps) Write(ctx context.Context, project uuid.UUID, min Role) (Scope, error) {
	scope, err := d.Read(ctx, project, min)
	if err != nil {
		return Scope{}, err
	}
	if err := scope.Caller.writable(); err != nil {
		return Scope{}, err
	}
	return scope, nil
}

func (d *Deps) Named(ctx context.Context, pattern, field, name string, min Role, write bool) (Scope, []resource.ID, error) {
	ids, err := resource.Parse(pattern, name)
	if err != nil {
		return Scope{}, nil, apierr.InvalidArgument("%s: %v", field, err)
	}
	authorize := d.Read
	if write {
		authorize = d.Write
	}
	scope, err := authorize(ctx, ids[0].UUID, min)
	return scope, ids, err
}

func (d *Deps) Record(ctx context.Context, q *sqlc.Queries, scope Scope, e securitylog.Event) error {
	return securitylog.Write(ctx, q, scope.Event(e))
}

func (d *Deps) RecordInstance(ctx context.Context, q *sqlc.Queries, caller Caller, e securitylog.Event) error {
	e.Project = sqlc.Project{}
	e.Origin = caller.origin()
	return securitylog.Write(ctx, q, e)
}
