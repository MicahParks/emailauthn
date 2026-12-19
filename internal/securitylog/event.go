package securitylog

import (
	"net/netip"
	"strings"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type Source string

const (
	SourceAPI       Source = "api"
	SourceHosted    Source = "hosted"
	SourceDashboard Source = "dashboard"
	SourceAdminAPI  Source = "admin_api"
	SourceMCP       Source = "mcp"
	SourceOIDC      Source = "oidc"
	SourceSystem    Source = "system"
)

type ActorKind string

const (
	ActorUser           ActorKind = "user"
	ActorAccount        ActorKind = "account"
	ActorAPIKey         ActorKind = "api_key"
	ActorPersonalToken  ActorKind = "personal_token"
	ActorBootstrapToken ActorKind = "bootstrap_token"
	ActorSystem         ActorKind = "system"
	ActorAnonymous      ActorKind = "anonymous"
)

const (
	maxUserAgent = 512

	// security_event.detail holds at most 8192 bytes of JSON, whose escapes can
	// make a byte six.
	maxDetailText = 1 << 10
)

func UserAgent(raw string) string {
	return postgres.Text(raw, maxUserAgent)
}

func DetailText(raw string) string {
	return postgres.Text(raw, maxDetailText)
}

type Origin struct {
	IP        *netip.Addr
	UserAgent string
	APIKeyID  *uuid.UUID
	Source    Source
	Actor     Actor
}

type Actor struct {
	Kind  ActorKind
	ID    *uuid.UUID
	Label string
	Agent string
}

type Target struct {
	Type     string
	ID       *uuid.UUID
	Label    string
	Resource string
}

type Event struct {
	Project  sqlc.Project
	Type     emailauthnv1.EventType
	Failure  bool
	Reason   apierr.Reason
	Origin   Origin
	Actor    Actor
	Target   Target
	User     *sqlc.EndUser
	Email    string
	Session  *sqlc.Session
	FlowID   *uuid.UUID
	ClientID string
	Detail   map[string]any

	TimeToVerify *time.Duration
}

func (e Event) outcome() string {
	if e.Failure {
		return "failure"
	}
	return "success"
}

func (e Event) reason() string {
	if e.Reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		return ""
	}
	return strings.ToLower(apierr.ReasonString(e.Reason))
}

func (e Event) actor() Actor {
	switch {
	case e.Actor.Kind != "":
		return e.Actor
	case e.Origin.Actor.Kind != "":
		return e.Origin.Actor
	case e.Origin.APIKeyID != nil:
		return Actor{Kind: ActorAPIKey, ID: e.Origin.APIKeyID}
	case e.User != nil:
		return Actor{Kind: ActorUser, ID: &e.User.ID, Label: e.User.Email}
	default:
		return Actor{Kind: ActorAnonymous}
	}
}

func (e Event) source() Source {
	if e.Origin.Source == "" {
		return SourceAPI
	}
	return e.Origin.Source
}

func (e Event) scope() *uuid.UUID {
	if e.Project.ID == (uuid.UUID{}) || e.Project.System {
		return nil
	}
	return &e.Project.ID
}
