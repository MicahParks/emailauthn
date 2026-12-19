package password

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const breachRecheck = 30 * 24 * time.Hour

var breachSource = defaultBreach

// ErrChanged answers an attempt whose credential or throttle changed between Check and Record; the caller
// retries the attempt, and answers this once retries run out.
var ErrChanged = connect.NewError(connect.CodeUnavailable, "the password changed during this attempt; try again")

type Service struct {
	id *identity.Service
}

func New(id *identity.Service) *Service {
	return &Service{id: id}
}

func (s *Service) Credential(ctx context.Context, q *sqlc.Queries, projectID, userID uuid.UUID) (*sqlc.PasswordCredential, error) {
	cred, err := q.GetPasswordCredential(ctx, sqlc.GetPasswordCredentialParams{ProjectID: projectID, UserID: userID})
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load password: %w", err)
	}
	return &cred, nil
}

func (s *Service) open(cred sqlc.PasswordCredential) (Stored, error) {
	encoded, err := s.id.Keys().Open(secret.PurposePasswordHash, cred.HashSealed)
	if err != nil {
		return Stored{}, fmt.Errorf("open password hash: %w", err)
	}
	return Stored{Algorithm: Algorithm(cred.Algorithm), Encoded: string(encoded), Normalized: cred.Normalized}, nil
}

func (s *Service) seal(stored Stored) ([]byte, error) {
	sealed, err := s.id.Keys().Seal(secret.PurposePasswordHash, []byte(stored.Encoded))
	if err != nil {
		return nil, fmt.Errorf("seal password hash: %w", err)
	}
	return sealed, nil
}

type Attempt struct {
	Address  string
	User     *sqlc.EndUser
	Password string
	FlowID   *uuid.UUID
}

func (a Attempt) throttled() identity.Throttled {
	return identity.Throttled{Subject: identity.EmailSubject(a.Address), Factor: identity.ThrottlePassword, User: a.User, Email: a.Address, FlowID: a.FlowID}
}

// Checked is a password attempt verified with no transaction open: what Record needs to apply it in one.
type Checked struct {
	subject  string
	sealed   []byte
	ok       bool
	rehash   *Stored
	breached *bool
}

// Verified says the password matched; Record still decides whether that holds.
func (ch *Checked) Verified() bool {
	return ch != nil && ch.ok
}

func sealedOf(cred *sqlc.PasswordCredential) []byte {
	if cred == nil {
		return nil
	}
	return cred.HashSealed
}

// Check verifies a password, and must run outside any transaction, since it waits for a hashing slot and
// may call the breach range API. The throttle comes first, so a locked subject costs no hashing; then the
// hash (a dummy when there is no credential), a rehash when the stored hash is not current, and, with a
// policy, the sign-in breach recheck when one is due.
func (s *Service) Check(ctx context.Context, c identity.Caller, policy *sqlc.SignInPolicy, a Attempt) (*Checked, error) {
	q := s.id.DB().Queries
	throttled := a.throttled()
	if err := s.id.CheckThrottle(ctx, q, c, throttled); err != nil {
		return nil, err
	}
	ch := &Checked{subject: throttled.Subject}
	var cred *sqlc.PasswordCredential
	if a.User != nil {
		var err error
		if cred, err = s.Credential(ctx, q, c.Project.ID, a.User.ID); err != nil {
			return nil, err
		}
	}
	if cred == nil {
		if err := VerifyDummy(ctx, a.Password); err != nil {
			return nil, err
		}
		return ch, nil
	}
	ch.sealed = cred.HashSealed
	stored, err := s.open(*cred)
	if err != nil {
		return nil, err
	}
	if ch.ok, err = Verify(ctx, stored, a.Password); err != nil || !ch.ok {
		return ch, err
	}
	if !stored.Current() {
		rehash, err := Hash(ctx, a.Password)
		if err != nil {
			return nil, err
		}
		ch.rehash = &rehash
	}
	if policy != nil && policy.PasswordBreachCheck && (cred.BreachCheckedAt == nil || s.id.Now().Sub(*cred.BreachCheckedAt) >= breachRecheck) {
		if breached, checked := s.breached(ctx, a.Password); checked {
			ch.breached = &breached
		}
	}
	return ch, nil
}

// Record applies a Checked attempt in the caller's transaction: the throttle again, then, when the
// credential is still the one Check verified, the failure, or the throttle cleared, the rehash, and the
// breach recheck. A nil credential is a wrong password. ErrChanged means the attempt must be checked again.
func (s *Service) Record(ctx context.Context, q *sqlc.Queries, c identity.Caller, a Attempt, ch *Checked) (*sqlc.PasswordCredential, error) {
	throttled := a.throttled()
	if err := s.id.CheckThrottle(ctx, q, c, throttled); err != nil {
		return nil, err
	}
	var cred *sqlc.PasswordCredential
	if a.User != nil {
		var err error
		if cred, err = s.Credential(ctx, q, c.Project.ID, a.User.ID); err != nil {
			return nil, err
		}
	}
	if ch == nil || ch.subject != throttled.Subject || !bytes.Equal(ch.sealed, sealedOf(cred)) {
		return nil, ErrChanged
	}
	if !ch.ok {
		return nil, s.id.RecordThrottleFailure(ctx, q, c, throttled)
	}
	if err := s.id.RecordThrottleSuccess(ctx, q, c, throttled); err != nil {
		return nil, err
	}
	if ch.rehash != nil {
		sealed, err := s.seal(*ch.rehash)
		if err != nil {
			return nil, err
		}
		if _, err := q.RehashPasswordCredential(ctx, sqlc.RehashPasswordCredentialParams{
			HashSealed: sealed,
			Algorithm:  string(ch.rehash.Algorithm),
			Now:        s.id.Now(),
			UserID:     cred.UserID,
			Previous:   cred.HashSealed,
		}); err != nil {
			return nil, fmt.Errorf("rehash password: %w", err)
		}
	}
	if ch.breached != nil {
		now := s.id.Now()
		if _, err := q.RecordPasswordBreachCheck(ctx, sqlc.RecordPasswordBreachCheckParams{Now: &now, Breached: *ch.breached, UserID: cred.UserID}); err != nil {
			return nil, fmt.Errorf("record breach check: %w", err)
		}
	}
	return cred, nil
}

func (s *Service) breached(ctx context.Context, password string) (breached, checked bool) {
	postgres.AssertNoTransaction("call the breach range API")
	breached, err := breachSource().Breached(ctx, password)
	if err != nil {
		s.id.Logger().WarnContext(ctx, "skip the breached-password check: the range API failed",
			"error", err,
		)
		return false, false
	}
	return breached, true
}

func (s *Service) Rules(ctx context.Context, q *sqlc.Queries, project sqlc.Project, policy sqlc.SignInPolicy, user *sqlc.EndUser, address string) (Rules, error) {
	r := Rules{MinLength: int(policy.PasswordMinLength)}
	branding, err := q.GetBranding(ctx, project.ID)
	if err != nil {
		return Rules{}, fmt.Errorf("load branding: %w", err)
	}
	addresses := []string{address}
	if user != nil {
		second, err := q.UserHasSecondFactor(ctx, user.ID)
		if err != nil {
			return Rules{}, fmt.Errorf("check second factors: %w", err)
		}
		if second != nil && *second {
			r.MinLength = min(r.MinLength, MinLengthWithMFA)
		}
		emails, err := q.ListUserEmails(ctx, user.ID)
		if err != nil {
			return Rules{}, fmt.Errorf("list addresses: %w", err)
		}
		for _, e := range emails {
			addresses = append(addresses, e.Address)
		}
	}
	r.Context = ContextWords([]string{branding.ProductName, project.DisplayName}, addresses)
	return r, nil
}

// Prepared is a new password's work done before its transaction opens: the policy, the breach check, and
// the hash, so no connection waits on a hashing slot or the range API.
type Prepared struct {
	stored   Stored
	breached bool
	checked  bool
}

func (s *Service) Admits(ctx context.Context, c identity.Caller, policy sqlc.SignInPolicy, user sqlc.EndUser, password string) error {
	rules, err := s.Rules(ctx, s.id.DB().Queries, c.Project, policy, &user, user.Email)
	if err != nil {
		return err
	}
	return Check(password, rules)
}

// Prepare checks a new password against the policy, then the breach check, then hashes it. It must run
// outside any transaction. A breached password is not an error here: Set records the refusal.
func (s *Service) Prepare(ctx context.Context, c identity.Caller, policy sqlc.SignInPolicy, user sqlc.EndUser, password string) (*Prepared, error) {
	if err := s.Admits(ctx, c, policy, user, password); err != nil {
		return nil, err
	}
	p := &Prepared{}
	var err error
	if policy.PasswordBreachCheck {
		if p.breached, p.checked = s.breached(ctx, password); p.breached {
			return p, nil
		}
	}
	if p.stored, err = Hash(ctx, password); err != nil {
		return nil, err
	}
	return p, nil
}

type Change struct {
	User          sqlc.EndUser
	New           *Prepared
	Hash          *Stored
	RequireChange bool
	Event         emailauthnv1.EventType
	Cause         string
	Revoke        bool
	Keep          *uuid.UUID
	Notify        bool
	Locale        string
	FlowID        *uuid.UUID
}

func (s *Service) Set(ctx context.Context, q *sqlc.Queries, c identity.Caller, policy sqlc.SignInPolicy, ch Change) (sqlc.PasswordCredential, *identity.Outbound, error) {
	now := s.id.Now()
	stored := ch.Hash
	var breachChecked *time.Time
	if stored == nil {
		if ch.New == nil {
			return sqlc.PasswordCredential{}, nil, errors.New("set a password: neither a prepared password nor an imported hash")
		}
		if ch.New.breached {
			if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
				Type:    ch.Event,
				Failure: true,
				Reason:  emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED,
				User:    &ch.User,
				Target:  userTarget(ch.User),
				FlowID:  ch.FlowID,
			})); err != nil {
				return sqlc.PasswordCredential{}, nil, err
			}
			return sqlc.PasswordCredential{}, nil, breachedError()
		}
		if ch.New.checked {
			breachChecked = &now
		}
		stored = &ch.New.stored
	}
	sealed, err := s.seal(*stored)
	if err != nil {
		return sqlc.PasswordCredential{}, nil, err
	}
	cred, err := q.UpsertPasswordCredential(ctx, sqlc.UpsertPasswordCredentialParams{
		UserID:          ch.User.ID,
		ProjectID:       c.Project.ID,
		HashSealed:      sealed,
		Algorithm:       string(stored.Algorithm),
		Normalized:      stored.Normalized,
		ChangeRequired:  ch.RequireChange,
		BreachCheckedAt: breachChecked,
		Now:             now,
	})
	if err != nil {
		return sqlc.PasswordCredential{}, nil, fmt.Errorf("store password: %w", err)
	}
	detail := map[string]any{"algorithm": cred.Algorithm, "change_required": cred.ChangeRequired}
	if ch.Cause != "" {
		detail["cause"] = ch.Cause
	}
	if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   ch.Event,
		User:   &ch.User,
		Target: userTarget(ch.User),
		FlowID: ch.FlowID,
		Detail: detail,
	})); err != nil {
		return sqlc.PasswordCredential{}, nil, err
	}
	keep := identity.Kept{Session: ch.Keep, Flow: ch.FlowID}
	switch {
	case ch.Revoke:
		_, err = s.id.EndSessions(ctx, q, c, ch.User, identity.CausePasswordChanged, keep)
	case ch.Event != emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET:
		err = s.id.CancelFlows(ctx, q, ch.User.ID, keep)
	}
	if err != nil {
		return sqlc.PasswordCredential{}, nil, err
	}
	if err := s.id.ClearPasswordThrottles(ctx, q, c.Project.ID, ch.User.ID); err != nil {
		return sqlc.PasswordCredential{}, nil, err
	}
	if !ch.Notify {
		return cred, nil, nil
	}
	notice, err := s.id.QueuePasswordChangedNotice(ctx, q, c, ch.User, ch.Locale)
	return cred, notice, err
}

func (s *Service) Delete(ctx context.Context, q *sqlc.Queries, c identity.Caller, policy sqlc.SignInPolicy, r identity.Removal) (*identity.Outbound, error) {
	cred, err := s.Credential(ctx, q, c.Project.ID, r.User.ID)
	if err != nil || cred == nil {
		return nil, err
	}
	if !r.Force {
		if err := identity.RequireWayIn(ctx, q, policy, r.User.ID, identity.Removing{Password: true}); err != nil {
			return nil, err
		}
	}
	if _, err := q.DeletePasswordCredential(ctx, sqlc.DeletePasswordCredentialParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete password: %w", err)
	}
	if err := securitylog.Write(ctx, q, r.Event(c, emailauthnv1.EventType_EVENT_TYPE_PASSWORD_REMOVED, userTarget(r.User), map[string]any{"forced": r.Force})); err != nil {
		return nil, err
	}
	keep := identity.Kept{Flow: r.FlowID}
	if c.Session != nil {
		keep.Session = &c.Session.ID
	}
	if err := s.id.CancelFlows(ctx, q, r.User.ID, keep); err != nil {
		return nil, err
	}
	return s.id.QueuePasswordRemovedNotice(ctx, q, c, r.User, r.Locale)
}

func (s *Service) RequireChange(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser) (sqlc.PasswordCredential, error) {
	cred, err := q.RequirePasswordChange(ctx, sqlc.RequirePasswordChangeParams{Now: s.id.Now(), ProjectID: c.Project.ID, UserID: user.ID})
	if postgres.IsNotFound(err) {
		return sqlc.PasswordCredential{}, NotSet()
	}
	if err != nil {
		return sqlc.PasswordCredential{}, fmt.Errorf("require password change: %w", err)
	}
	return cred, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGE_REQUIRED,
		User:   &user,
		Target: userTarget(user),
		Detail: map[string]any{"cause": "required"},
	}))
}

func StoredChange(cred *sqlc.PasswordCredential) string {
	switch {
	case cred == nil:
		return ""
	case cred.BreachedAt != nil:
		return "breached"
	case cred.ChangeRequired:
		return "required"
	}
	return ""
}

func userTarget(u sqlc.EndUser) securitylog.Target {
	return securitylog.Target{Type: "user", ID: &u.ID, Label: u.Email, Resource: resource.Format(resource.User, u.ProjectID, u.ID)}
}
