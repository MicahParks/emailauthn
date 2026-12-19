package license

import (
	"crypto/ed25519"
	_ "embed"
	"fmt"
	"strings"
	"time"

	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
)

const trialDays = 31

var released string

//go:embed revoked.txt
var revokedList string

func revokedIDs(list string) map[string]bool {
	ids := map[string]bool{}
	for line := range strings.Lines(list) {
		if id := strings.TrimSpace(line); id != "" {
			ids[id] = true
		}
	}
	return ids
}

type Free string

const (
	Community Free = "community"
	FreeTrial Free = "free-trial"
)

type Choice struct {
	Key        string
	Free       Free
	TrialStart time.Time
}

func ParseChoice(key, free, trialStart string) (Choice, error) {
	c := Choice{Key: strings.TrimSpace(key), Free: Free(free)}
	switch c.Free {
	case "", Community, FreeTrial:
	default:
		return Choice{}, fmt.Errorf("EMAILAUTHN_LICENSE_FREE: %q is not %s or %s", free, Community, FreeTrial)
	}
	if trialStart != "" {
		start, err := time.Parse(time.DateOnly, trialStart)
		if err != nil {
			return Choice{}, fmt.Errorf("EMAILAUTHN_LICENSE_TRIAL_START: %q is not a date such as 2026-11-19", trialStart)
		}
		c.TrialStart = start
	}
	if c.Free == FreeTrial && c.TrialStart.IsZero() {
		return Choice{}, fmt.Errorf("EMAILAUTHN_LICENSE_TRIAL_START is not set: EMAILAUTHN_LICENSE_FREE=%s needs the date Free Trial started, such as 2026-11-19", FreeTrial)
	}
	return c, nil
}

func (c Choice) TrialEnd() time.Time {
	if c.TrialStart.IsZero() {
		return time.Time{}
	}
	return c.TrialStart.AddDate(0, 0, trialDays)
}

type State int

const (
	Unchosen State = iota
	Licensed
	CommunityLicensed
	FreeTrialLicensed
	FreeTrialEnded
	UpdatesEnded
	Revoked
)

type Status struct {
	State      State
	License    *licensev1.License
	TrialStart time.Time
	TrialEnd   time.Time
	Released   time.Time
}

func Released() time.Time {
	t, err := time.Parse(time.RFC3339, released)
	if err != nil {
		return time.Time{}
	}
	return t
}

func Covers(l *licensev1.License, released time.Time) bool {
	return released.IsZero() || day(released).Before(day(l.GetUpdateEndTime().AsTime()))
}

func day(t time.Time) time.Time {
	return t.UTC().Truncate(24 * time.Hour)
}

type Options struct {
	Choice    Choice
	PublicKey ed25519.PublicKey
	Revoked   []string
	Released  time.Time
	Now       func() time.Time
}

type Store struct {
	released   time.Time
	now        func() time.Time
	choice     Choice
	held       *licensev1.License
	revokedKey *licensev1.License
}

func Open(o Options) (*Store, error) {
	s := &Store{released: o.Released, now: o.Now, choice: o.Choice}
	if s.now == nil {
		s.now = time.Now
	}
	if s.choice.Key == "" {
		return s, nil
	}
	publicKey := o.PublicKey
	if publicKey == nil {
		publicKey = productionKey
	}
	held, err := Verify(publicKey, s.choice.Key)
	if err != nil {
		return nil, err
	}
	revoked := revokedIDs(revokedList)
	if o.Revoked != nil {
		revoked = revokedIDs(strings.Join(o.Revoked, "\n"))
	}
	if revoked[held.GetId()] {
		s.revokedKey = held
	} else {
		s.held = held
	}
	return s, nil
}

func (s *Store) Status() Status {
	status := Status{
		TrialStart: s.choice.TrialStart,
		TrialEnd:   s.choice.TrialEnd(),
		Released:   s.released,
	}
	switch {
	case s.held != nil:
		status.License = s.held
		status.State = Licensed
		if !Covers(s.held, s.released) {
			status.State = UpdatesEnded
		}
	case s.choice.Free == Community:
		status.State = CommunityLicensed
	case s.choice.Free == FreeTrial && s.now().Before(status.TrialEnd):
		status.State = FreeTrialLicensed
	case s.choice.Free == FreeTrial:
		status.State = FreeTrialEnded
	case s.revokedKey != nil:
		status.License = s.revokedKey
		status.State = Revoked
	}
	return status
}
