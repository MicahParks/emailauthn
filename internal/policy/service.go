package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type Service struct {
	db     *postgres.DB
	host   string
	origin string
}

func New(db *postgres.DB, publicURL string) *Service {
	s := &Service{db: db}
	if u, err := url.Parse(publicURL); err == nil {
		s.host = u.Hostname()
		s.origin = u.Scheme + "://" + u.Host
	}
	return s
}

func (s *Service) Get(ctx context.Context, projectID uuid.UUID) (sqlc.SignInPolicy, error) {
	p, err := s.db.GetSignInPolicy(ctx, projectID)
	if err != nil {
		return sqlc.SignInPolicy{}, fmt.Errorf("load sign-in policy: %w", err)
	}
	return p, nil
}

func originHost(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func (s *Service) hosts(project sqlc.Project) []string {
	hosts := []string{s.host}
	for _, origin := range project.AllowedOrigins {
		if host := originHost(origin); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func (s *Service) Origins(p sqlc.SignInPolicy, project sqlc.Project) []wire.PasskeyOrigin {
	origins := []wire.PasskeyOrigin{{Origin: s.origin, SameSite: SameSite(s.host, p.PasskeyRpID)}}
	for _, origin := range project.AllowedOrigins {
		if origin == s.origin {
			continue
		}
		origins = append(origins, wire.PasskeyOrigin{Origin: origin, SameSite: SameSite(originHost(origin), p.PasskeyRpID)})
	}
	return origins
}

func crossSite(origins []wire.PasskeyOrigin) []string {
	cross := []string{}
	for _, o := range origins {
		if !o.SameSite && !slices.Contains(cross, o.Origin) {
			cross = append(cross, o.Origin)
		}
	}
	return cross
}

func (s *Service) RelatedOrigins(p sqlc.SignInPolicy, project sqlc.Project) string {
	content, _ := json.Marshal(struct {
		Origins []string `json:"origins"`
	}{Origins: crossSite(s.Origins(p, project))})
	return string(content)
}

func (s *Service) InstanceRelatedOrigins(ctx context.Context, rpID string) ([]string, error) {
	rows, err := s.db.ListPasskeyProjectsForRPID(ctx, rpID)
	if err != nil {
		return nil, fmt.Errorf("list the projects of the related origins document: %w", err)
	}
	var origins []string
	for _, row := range rows {
		for _, origin := range crossSite(s.Origins(row.SignInPolicy, row.Project)) {
			if !slices.Contains(origins, origin) {
				origins = append(origins, origin)
			}
		}
	}
	return origins, nil
}

func (s *Service) PasskeyOrigins(ctx context.Context, p sqlc.SignInPolicy, project sqlc.Project, instanceRPID string) ([]wire.PasskeyOrigin, error) {
	origins := s.Origins(p, project)
	document := crossSite(origins)
	if p.PasskeyEnabled && p.PasskeyRpID == instanceRPID {
		var err error
		if document, err = s.InstanceRelatedOrigins(ctx, instanceRPID); err != nil {
			return nil, err
		}
	}
	past := PastLabelLimit(document)
	for i := range origins {
		origins[i].PastLabelLimit = !origins[i].SameSite && past[origins[i].Origin]
	}
	return origins, nil
}

func ensureFirstFactor(ctx context.Context, q *sqlc.Queries, p sqlc.SignInPolicy) error {
	social, err := q.CountEnabledSocialProviders(ctx, p.ProjectID)
	if err != nil {
		return fmt.Errorf("count social providers: %w", err)
	}
	if !FirstFactorEnabled(p, social) {
		return factorNotEnabled("this would leave no way to sign in: keep email, passwords, passkeys, or a social provider enabled")
	}
	return nil
}

func (s *Service) Update(ctx context.Context, c identity.Caller, actor securitylog.Actor, change Change) (sqlc.SignInPolicy, error) {
	var updated sqlc.SignInPolicy
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := q.GetSignInPolicyForUpdate(ctx, c.Project.ID)
		if err != nil {
			return fmt.Errorf("load sign-in policy: %w", err)
		}
		if change.Check != nil {
			if err := change.Check(current.UpdatedAt); err != nil {
				return err
			}
		}
		next := change.Apply(current)
		changes := Changes(current, next, change.Paths)
		if len(changes) == 0 {
			updated = current
			return nil
		}
		if err := Validate(next); err != nil {
			return err
		}
		if next.PasskeyRpID != current.PasskeyRpID {
			if !RPIDAllowed(next.PasskeyRpID, s.hosts(c.Project)) {
				return rpIDInvalid("passkey_rp_id must be the instance's host, an allowed origin's host, or a registrable domain of one")
			}
			if err := passkeysKept(ctx, q, current, next.PasskeyRpID); err != nil {
				return err
			}
		}
		if err := ensureFirstFactor(ctx, q, next); err != nil {
			return err
		}
		if err := ensureOneEmail(ctx, q, current, next); err != nil {
			return err
		}
		updated, err = q.UpdateSignInPolicy(ctx, sqlc.UpdateSignInPolicyParams{
			ProjectID:               next.ProjectID,
			EmailEnabled:            next.EmailEnabled,
			EmailPreset:             next.EmailPreset,
			PasswordEnabled:         next.PasswordEnabled,
			PasswordMinLength:       next.PasswordMinLength,
			PasswordBreachCheck:     next.PasswordBreachCheck,
			PasswordAtSignUp:        next.PasswordAtSignUp,
			PasskeyEnabled:          next.PasskeyEnabled,
			PasskeyRpID:             next.PasskeyRpID,
			PasskeySatisfiesMfa:     next.PasskeySatisfiesMfa,
			PasskeyEnrollmentPrompt: next.PasskeyEnrollmentPrompt,
			Mfa:                     next.Mfa,
			MfaTotp:                 next.MfaTotp,
			MfaPasskey:              next.MfaPasskey,
			SignUpsEnabled:          next.SignUpsEnabled,
			AutoLinkSocial:          next.AutoLinkSocial,
			ReauthenticationWindow:  next.ReauthenticationWindow,
			SecurityNotices:         next.SecurityNotices,
			NewDeviceNotices:        next.NewDeviceNotices,
			OneEmailPerUser:         next.OneEmailPerUser,
		})
		if err != nil {
			return fmt.Errorf("update sign-in policy: %w", err)
		}
		return securitylog.Write(ctx, q, c.Event(updatedEvent(c, actor, changes)))
	})
	if err != nil {
		return sqlc.SignInPolicy{}, err
	}
	return updated, nil
}

func (s *Service) Reset(ctx context.Context, c identity.Caller, actor securitylog.Actor, check func(updated time.Time) error, rpID string) (sqlc.SignInPolicy, error) {
	var reset sqlc.SignInPolicy
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := q.GetSignInPolicyForUpdate(ctx, c.Project.ID)
		if err != nil {
			return fmt.Errorf("load sign-in policy: %w", err)
		}
		if check != nil {
			if err := check(current.UpdatedAt); err != nil {
				return err
			}
		}
		if rpID != current.PasskeyRpID {
			if err := passkeysKept(ctx, q, current, rpID); err != nil {
				return err
			}
		}
		reset, err = q.ResetSignInPolicy(ctx, sqlc.ResetSignInPolicyParams{ProjectID: c.Project.ID, PasskeyRpID: rpID})
		if err != nil {
			return fmt.Errorf("reset sign-in policy: %w", err)
		}
		if err := ensureFirstFactor(ctx, q, reset); err != nil {
			return err
		}
		if err := ensureOneEmail(ctx, q, current, reset); err != nil {
			return err
		}
		changes := Changes(current, reset, Paths)
		changes["change"] = "reset"
		return securitylog.Write(ctx, q, c.Event(updatedEvent(c, actor, changes)))
	})
	if err != nil {
		return sqlc.SignInPolicy{}, err
	}
	return reset, nil
}

func passkeysKept(ctx context.Context, q *sqlc.Queries, current sqlc.SignInPolicy, rpID string) error {
	stranded, err := q.CountPasskeysOutsideRPID(ctx, sqlc.CountPasskeysOutsideRPIDParams{ProjectID: current.ProjectID, RpID: rpID})
	if err != nil {
		return fmt.Errorf("count passkeys: %w", err)
	}
	if stranded > 0 {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_IN_USE,
			"%d passkeys are registered under %s and would stop working; remove them first", stranded, current.PasskeyRpID)
	}
	return nil
}

// ensureOneEmail needs the policy row locked for update: an address is added under a share of that lock.
func ensureOneEmail(ctx context.Context, q *sqlc.Queries, current, next sqlc.SignInPolicy) error {
	if !next.OneEmailPerUser || current.OneEmailPerUser {
		return nil
	}
	users, err := q.CountUsersWithSeveralEmails(ctx, current.ProjectID)
	if err != nil {
		return fmt.Errorf("count users with several addresses: %w", err)
	}
	if users > 0 {
		return apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER,
			map[string]string{"users": strconv.FormatInt(users, 10)},
			"users with more than one address: %d; remove their other addresses first", users)
	}
	return nil
}

func updatedEvent(c identity.Caller, actor securitylog.Actor, detail map[string]any) securitylog.Event {
	return securitylog.Event{
		Type:  emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_POLICY_UPDATED,
		Actor: actor,
		Target: securitylog.Target{
			Type:     "sign_in_policy",
			ID:       &c.Project.ID,
			Label:    c.Project.DisplayName,
			Resource: resource.Format(resource.SignInPolicy, c.Project.ID),
		},
		Detail: detail,
	}
}

func (s *Service) ApplySystem(ctx context.Context, l *slog.Logger, mfa string, password bool) error {
	changed, err := s.db.ApplySystemSignInPolicy(ctx, sqlc.ApplySystemSignInPolicyParams{Mfa: mfa, PasswordEnabled: password})
	if err != nil {
		return fmt.Errorf("apply EMAILAUTHN_ADMIN_MFA and EMAILAUTHN_ADMIN_PASSWORD: %w", err)
	}
	if changed > 0 {
		l.InfoContext(ctx, "dashboard sign-in policy changed to match EMAILAUTHN_ADMIN_MFA and EMAILAUTHN_ADMIN_PASSWORD",
			"mfa", mfa,
			"password_enabled", password,
		)
	}
	return nil
}
