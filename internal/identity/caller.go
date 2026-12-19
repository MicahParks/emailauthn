package identity

import (
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type Caller struct {
	Project sqlc.Project
	Trusted bool
	User    *sqlc.EndUser
	Session *sqlc.Session
	Origin  securitylog.Origin
}

func (c Caller) MayName(userID uuid.UUID) bool {
	return c.User == nil || c.User.ID == userID
}

func (c Caller) Event(e securitylog.Event) securitylog.Event {
	e.Project = c.Project
	e.Origin = c.Origin
	if c.User != nil && e.Actor.Kind == "" {
		e.Actor = securitylog.Actor{Kind: securitylog.ActorUser, ID: &c.User.ID, Label: c.User.Email}
	}
	return e
}
