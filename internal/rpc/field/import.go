package field

import (
	"context"
	"errors"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const (
	MaxImport    = 500
	sourceImport = "import"
)

func GroupIDs(projectID uuid.UUID, field string, names []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(names))
	for i, name := range names {
		parsed, err := resource.Parse(resource.Group, name)
		if err != nil {
			return nil, apierr.InvalidArgument("%s: %v", field, err)
		}
		if parsed[0].UUID != projectID {
			return nil, apierr.NotFound("group %s does not exist", name)
		}
		ids[i] = parsed[1].UUID
	}
	return ids, nil
}

type importedEmail struct {
	address  string
	verified bool
}

type importPlan struct {
	primary importedEmail
	others  []string
	fields  identity.UserFields
	groups  []uuid.UUID
	hash    *password.Stored
	change  bool
}

func ImportUsers(ctx context.Context, ids *identity.Service, c identity.Caller, users []*emailauthnv1.ImportedUser) ([]*emailauthnv1.ImportUserResult, error) {
	if n := len(users); n == 0 || n > MaxImport {
		return nil, apierr.InvalidArgument("users holds %d entries; send 1 to %d", n, MaxImport)
	}
	policy, err := ids.Policy(ctx, ids.DB().Queries, c.Project.ID)
	if err != nil {
		return nil, err
	}
	results := make([]*emailauthnv1.ImportUserResult, len(users))
	var imported []sqlc.EndUser
	var at []int
	for i, in := range users {
		user, result, err := importResult(ctx, ids, c, policy, in)
		if err != nil {
			return nil, err
		}
		results[i] = result
		if result == nil {
			imported = append(imported, user)
			at = append(at, i)
		}
	}
	views, err := ids.UserViews(ctx, c.Project.ID, imported...)
	if err != nil {
		return nil, err
	}
	for j, view := range views {
		results[at[j]] = emailauthnv1.ImportUserResult_builder{User: view}.Build()
	}
	return results, nil
}

func importResult(ctx context.Context, ids *identity.Service, c identity.Caller, policy sqlc.SignInPolicy, in *emailauthnv1.ImportedUser) (sqlc.EndUser, *emailauthnv1.ImportUserResult, error) {
	failed := func(err error) (sqlc.EndUser, *emailauthnv1.ImportUserResult, error) {
		var connectErr *connect.Error
		if !errors.As(err, &connectErr) {
			return sqlc.EndUser{}, nil, err
		}
		return sqlc.EndUser{}, emailauthnv1.ImportUserResult_builder{Reason: apierr.ReasonOf(err).Enum(), Message: proto.String(connectErr.Message())}.Build(), nil
	}
	p, err := plan(c.Project.ID, in)
	if err != nil {
		return failed(err)
	}
	user, err := importOne(ctx, ids, c, policy, p)
	if postgres.IsUniqueViolation(err) || apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE {
		return sqlc.EndUser{}, emailauthnv1.ImportUserResult_builder{Skipped: proto.Bool(true)}.Build(), nil
	}
	if err != nil {
		return failed(err)
	}
	return user, nil, nil
}

func plan(projectID uuid.UUID, in *emailauthnv1.ImportedUser) (importPlan, error) {
	var p importPlan
	if len(in.GetEmails()) == 0 {
		return p, apierr.InvalidArgument("emails needs at least one address")
	}
	if len(in.GetEmails()) > identity.MaxUserEmails {
		return p, apierr.InvalidArgument("emails holds more than %d addresses", identity.MaxUserEmails)
	}
	seen := map[string]bool{}
	primaries := 0
	for _, e := range in.GetEmails() {
		address, err := identity.NormalizeEmail(e.GetAddress())
		if err != nil {
			return p, err
		}
		if seen[address] {
			return p, apierr.InvalidArgument("emails holds %s twice", address)
		}
		seen[address] = true
		switch {
		case e.GetPrimary():
			primaries++
			p.primary = importedEmail{address: address, verified: e.GetVerified()}
		case !e.GetVerified():
			return p, apierr.InvalidArgument("%s is neither primary nor verified; only the primary address may be unverified", address)
		default:
			p.others = append(p.others, address)
		}
	}
	if primaries != 1 {
		return p, apierr.InvalidArgument("emails needs exactly one primary address")
	}
	user := emailauthnv1.User_builder{
		DisplayName:  proto.String(in.GetDisplayName()),
		ExternalId:   proto.String(in.GetExternalId()),
		Metadata:     in.GetMetadata(),
		CustomClaims: in.GetCustomClaims(),
		Blocked:      proto.Bool(in.GetBlocked()),
	}.Build()
	fields, err := NewUser(user)
	if err != nil {
		return p, err
	}
	p.fields = fields
	if p.groups, err = GroupIDs(projectID, "groups", in.GetGroups()); err != nil {
		return p, err
	}
	if in.HasPasswordHash() {
		stored, err := PasswordHash(in.GetPasswordHash())
		if err != nil {
			return p, err
		}
		p.hash = &stored
	} else if in.GetPasswordChangeRequired() {
		return p, apierr.InvalidArgument("password_change_required needs a password_hash")
	}
	p.change = in.GetPasswordChangeRequired()
	return p, nil
}

func importOne(ctx context.Context, ids *identity.Service, c identity.Caller, policy sqlc.SignInPolicy, p importPlan) (sqlc.EndUser, error) {
	var user sqlc.EndUser
	err := ids.DB().Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		user, err = ids.InsertUser(ctx, q, c, identity.NewUser{
			Email:         p.primary.address,
			EmailVerified: p.primary.verified,
			Source:        sourceImport,
			Fields:        p.fields,
			Groups:        p.groups,
		})
		if err != nil {
			return err
		}
		for _, address := range p.others {
			if _, err := ids.AddAddress(ctx, q, c, user, address, sourceImport); err != nil {
				return err
			}
		}
		if p.hash == nil {
			return nil
		}
		_, _, err = password.New(ids).Set(ctx, q, c, policy, password.Change{
			User:          user,
			Hash:          p.hash,
			RequireChange: p.change,
			Event:         emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET,
			Cause:         sourceImport,
		})
		return err
	})
	return user, err
}
