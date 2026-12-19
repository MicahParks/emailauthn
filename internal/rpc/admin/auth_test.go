package admin

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func TestRank(t *testing.T) {
	tests := map[string]struct {
		role Role
		want int
	}{
		"owner":       {role: Owner, want: 4},
		"admin":       {role: Admin, want: 3},
		"developer":   {role: Developer, want: 2},
		"viewer":      {role: Viewer, want: 1},
		"unspecified": {role: 0, want: 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := rank(tc.role); got != tc.want {
				t.Fatalf("rank(%v) = %d, want %d", tc.role, got, tc.want)
			}
		})
	}
}

func TestCaller(t *testing.T) {
	account, token := uuid.New(), uuid.New()
	tests := map[string]struct {
		caller        Caller
		actor         securitylog.Actor
		creator       string
		instanceAdmin bool
	}{
		"an account": {
			caller:  Caller{Account: sqlc.Account{ID: account}, Email: "owner@example.com", Kind: securitylog.ActorAccount, Agent: "cli"},
			actor:   securitylog.Actor{Kind: securitylog.ActorAccount, ID: &account, Label: "owner@example.com", Agent: "cli"},
			creator: "owner@example.com",
		},
		"a personal access token": {
			caller:  Caller{Account: sqlc.Account{ID: account}, Email: "owner@example.com", Kind: securitylog.ActorPersonalToken, Token: &sqlc.PersonalAccessToken{ID: token, DisplayName: "ci", Prefix: "ea_pat_AbC1"}},
			actor:   securitylog.Actor{Kind: securitylog.ActorPersonalToken, ID: &token, Label: "owner@example.com via ci (ea_pat_AbC1…)"},
			creator: "ci",
		},
		"the bootstrap token": {
			caller:        Caller{Kind: securitylog.ActorBootstrapToken},
			actor:         securitylog.Actor{Kind: securitylog.ActorBootstrapToken, Label: "bootstrap"},
			creator:       "bootstrap",
			instanceAdmin: true,
		},
		"an instance admin": {
			caller:        Caller{Account: sqlc.Account{ID: account, InstanceAdmin: true}, Email: "owner@example.com", Kind: securitylog.ActorAccount},
			actor:         securitylog.Actor{Kind: securitylog.ActorAccount, ID: &account, Label: "owner@example.com"},
			creator:       "owner@example.com",
			instanceAdmin: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			project := sqlc.Project{ID: uuid.New()}
			scope := Scope{Caller: tc.caller, Project: project, Role: Owner}
			got := scope.Actor()
			if got.Kind != tc.actor.Kind || got.Label != tc.actor.Label || got.Agent != tc.actor.Agent || (got.ID == nil) != (tc.actor.ID == nil) || (got.ID != nil && *got.ID != *tc.actor.ID) {
				t.Fatalf("Actor() = %+v, want %+v", got, tc.actor)
			}
			if c := tc.caller.Creator(); c != tc.creator {
				t.Fatalf("Creator() = %q, want %q", c, tc.creator)
			}
			if a := tc.caller.InstanceAdmin(); a != tc.instanceAdmin {
				t.Fatalf("InstanceAdmin() = %v, want %v", a, tc.instanceAdmin)
			}
			identity := scope.Identity()
			if identity.Project.ID != project.ID || !identity.Trusted || identity.Origin.Actor.Kind != tc.actor.Kind {
				t.Fatalf("Identity() = %+v", identity)
			}
		})
	}
}

func TestNoCaller(t *testing.T) {
	d := &Deps{}
	tests := map[string]func() error{
		"read": func() error {
			_, err := d.Read(context.Background(), uuid.New(), Viewer)
			return err
		},
		"write": func() error {
			_, err := d.Write(context.Background(), uuid.New(), Viewer)
			return err
		},
		"caller": func() error {
			_, err := d.Caller(context.Background())
			return err
		},
	}
	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			var connectErr *connect.Error
			if err := call(); !errors.As(err, &connectErr) || connectErr.Code() != connect.CodeUnauthenticated {
				t.Fatalf("got %v, want unauthenticated", err)
			}
		})
	}
}
