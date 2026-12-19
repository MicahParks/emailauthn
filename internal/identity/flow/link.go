package flow

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

var approvable = []string{IntentSignIn, IntentResetPassword}

func linkInvalid() error {
	return apierr.New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_LINK_TOKEN_INVALID, "this link is not valid")
}

func (e *Engine) VerifyLink(ctx context.Context, c identity.Caller, surface Surface, token string, b Binding, decision emailauthnv1.LinkDecision) (LinkResult, error) {
	if token == "" {
		return LinkResult{}, apierr.InvalidArgument("link_token is required")
	}
	var out LinkResult
	s, err := e.run(ctx, c, "", &work{}, func() (s *State, err error) {
		err = e.db.Tx(ctx, func(q *sqlc.Queries) error {
			var err error
			if s, err = e.lockLink(ctx, q, c, surface, token); err != nil {
				return err
			}
			s.Bound, s.binding = e.bound(s.Flow, c, b), b
			out, err = e.followLink(ctx, q, s, decision)
			return err
		})
		return s, err
	})
	if err != nil {
		return LinkResult{}, err
	}
	e.id.SendNotices(ctx, s.notices...)
	if s.failed != nil {
		return LinkResult{}, s.failed
	}
	if out.Own != nil && s.signIn != nil {
		out.Own.SignIn, err = e.finish(ctx, s)
		if err != nil {
			return LinkResult{}, err
		}
	}
	return out, nil
}

// lockLink locks the flow a link belongs to, and reads the link's email again under the lock.
func (e *Engine) lockLink(ctx context.Context, q *sqlc.Queries, c identity.Caller, surface Surface, token string) (*State, error) {
	find := func() (sqlc.Challenge, error) {
		challenge, err := q.GetChallengeByLinkHash(ctx, secret.Hash(token))
		if err != nil && !postgres.IsNotFound(err) {
			return sqlc.Challenge{}, fmt.Errorf("load challenge by link: %w", err)
		}
		if err != nil || challenge.ProjectID != c.Project.ID || challenge.Inert {
			return sqlc.Challenge{}, linkInvalid()
		}
		return challenge, nil
	}
	challenge, err := find()
	if err != nil {
		return nil, err
	}
	f, err := q.GetFlow(ctx, sqlc.GetFlowParams{ProjectID: c.Project.ID, ID: challenge.FlowID})
	if err != nil && !postgres.IsNotFound(err) {
		return nil, fmt.Errorf("load the link's flow: %w", err)
	}
	if err != nil || f.Surface != string(surface) {
		return nil, linkInvalid()
	}
	s, err := e.lock(ctx, q, c, surface, f)
	if err != nil {
		return nil, err
	}
	if challenge, err = find(); err != nil {
		return nil, err
	}
	s.Challenge = &challenge
	return s, nil
}

func (e *Engine) followLink(ctx context.Context, q *sqlc.Queries, s *State, decision emailauthnv1.LinkDecision) (LinkResult, error) {
	if err := e.usable(s); err != nil {
		return LinkResult{}, err
	}
	if s.failed != nil {
		return LinkResult{}, e.save(ctx, q, s)
	}
	if err := challengeUsable(s, *s.Challenge); err != nil {
		return LinkResult{}, err
	}
	if !s.Bound {
		allowed := slices.Contains(approvable, s.Flow.Intent)
		switch decision {
		case emailauthnv1.LinkDecision_LINK_DECISION_UNSPECIFIED:
			return LinkResult{Approval: &Approval{Flow: s.Flow, Approvable: allowed}}, nil
		case emailauthnv1.LinkDecision_LINK_DECISION_DENY:
			s.Flow.State = StateCancelled
			if err := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
				Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_FAILED,
				Failure: true,
				User:    s.User,
				Email:   s.Flow.Email,
				FlowID:  &s.Flow.ID,
				Detail:  map[string]any{"factor": "email_link", "reason": "link_denied"},
			})); err != nil {
				return LinkResult{}, err
			}
			return LinkResult{Decided: true}, e.save(ctx, q, s)
		}
		if !allowed {
			return LinkResult{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LINK_TOKEN_INVALID,
				"open this link in the browser that asked for it, or type the code there")
		}
		if err := q.MarkFlowApprovedElsewhere(ctx, s.Flow.ID); err != nil {
			return LinkResult{}, fmt.Errorf("mark flow approved elsewhere: %w", err)
		}
	}
	if s.Flow.Step != StepFirstFactor {
		return LinkResult{}, stepInvalid(s.Flow.Step)
	}
	if s.emailOff() {
		return LinkResult{}, emailNotEnabled()
	}
	if err := e.verifyChallenge(ctx, q, s, "link"); err != nil {
		return LinkResult{}, err
	}
	if err := e.proved(ctx, q, s, Proof{FirstFactor: "email_link", AMR: []string{identity.AMREmail}, AAL: 1}); err != nil {
		return LinkResult{}, err
	}
	if err := e.save(ctx, q, s); err != nil {
		return LinkResult{}, err
	}
	if !s.Bound {
		return LinkResult{Decided: true}, nil
	}
	own := e.result(s)
	return LinkResult{Own: &own}, nil
}
