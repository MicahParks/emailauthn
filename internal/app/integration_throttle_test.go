//go:build integration

package app_test

import (
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func (p *passwordWorld) guessAtOnce(flows []*emailauthnv1.CreateFlowResponse, guess string) map[emailauthnv1.ErrorReason]int {
	p.h.t.Helper()
	errs := make([]error, len(flows))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, created := range flows {
		wg.Go(func() {
			<-start
			_, errs[i] = p.advance(p.publishable, created, pwInput(guess))
		})
	}
	close(start)
	wg.Wait()
	answers := map[emailauthnv1.ErrorReason]int{}
	for _, err := range errs {
		if err == nil {
			p.h.t.Fatal("a wrong password passed")
		}
		answers[apierr.ReasonOf(err)]++
	}
	return answers
}

func TestPasswordGuessesAtOnce(t *testing.T) {
	p := newPasswordWorld(t)
	const guesses = 12

	t.Run("one address", func(t *testing.T) {
		p.withPassword("burst@example.com", goodPassword)
		flows := make([]*emailauthnv1.CreateFlowResponse, guesses)
		for i := range flows {
			flows[i] = p.signIn(p.publishable, "burst@example.com")
		}
		answers := p.guessAtOnce(flows, otherPassword)
		want := map[emailauthnv1.ErrorReason]int{
			emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT: identity.ThrottleFreeFailures + 1,
			emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS:  guesses - identity.ThrottleFreeFailures - 1,
		}
		if !maps.Equal(answers, want) {
			t.Fatalf("answers %v, want %v: guesses at once answered past the lock", answers, want)
		}
		row, err := p.h.db.GetCredentialThrottle(p.h.ctx, sqlc.GetCredentialThrottleParams{ProjectID: p.project, Subject: "email:burst@example.com", Factor: identity.ThrottlePassword})
		if err != nil || row.Failures != identity.ThrottleFreeFailures+1 {
			t.Fatalf("throttle row %+v, %v", row, err)
		}
	})

	t.Run("one IP address", func(t *testing.T) {
		const limit = 3
		p.h.clock.Advance(time.Hour)
		if err := postgres.Exec(p.h.ctx, p.h.db, "UPDATE abuse_rules SET failed_sign_ins_per_ip_per_hour = $2 WHERE project_id = $1", p.project, limit); err != nil {
			t.Fatal(err)
		}
		flows := make([]*emailauthnv1.CreateFlowResponse, guesses)
		for i := range flows {
			flows[i] = p.signIn(p.publishable, fmt.Sprintf("spray-%d@example.com", i))
		}
		answers := p.guessAtOnce(flows, otherPassword)
		want := map[emailauthnv1.ErrorReason]int{
			emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT: limit,
			emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED:       guesses - limit,
		}
		if !maps.Equal(answers, want) {
			t.Fatalf("answers %v, want %v: guesses at once answered past the IP address's limit", answers, want)
		}
	})
}
