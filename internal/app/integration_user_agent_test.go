//go:build integration

package app_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type userAgentTransport struct {
	userAgent string
}

func (u userAgentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", u.userAgent)
	return http.DefaultTransport.RoundTrip(r)
}

func TestUserAgentIsBounded(t *testing.T) {
	h := newHarness(t, nil)
	long := "Mozilla/5.0 " + strings.Repeat("é", 10_000)

	owner := h.browser()
	owner.client.Transport = userAgentTransport{userAgent: long}
	owner.signIn("owner@example.com")
	project := owner.createProject("Storefront")

	backend := h.sdk(owner.key(project, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	request := returnedFlowRequest("ada@example.com")
	request.SetEndUserAgent(long)
	created, err := backend.flows.CreateFlow(h.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	advance := emailCodeRequest(created, created.GetCode())
	advance.SetEndUserAgent(long)
	advanced, err := backend.flows.AdvanceFlow(h.ctx, advance)
	if err != nil || !advanced.HasResult() {
		t.Fatalf("the sign-in did not complete (%v)", err)
	}
	if got := advanced.GetResult().GetSession().GetUserAgent(); len(got) > 512 || !strings.HasPrefix(got, "Mozilla/5.0 é") {
		t.Fatalf("the session's user agent is %d bytes", len(got))
	}

	for _, table := range []string{"security_event", "flow", "session"} {
		longest, err := postgres.Strings(h.ctx, h.db, `SELECT COALESCE(MAX(octet_length(user_agent)), 0)::TEXT FROM `+table)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := strconv.Atoi(longest[0])
		if n > 512 || n < 500 {
			t.Errorf("%s holds a user agent of %d bytes, want it cut to at most 512", table, n)
		}
	}
	invalid, err := postgres.Strings(h.ctx, h.db, `SELECT id::TEXT FROM security_event WHERE user_agent <> '' AND user_agent NOT LIKE 'Mozilla/5.0 é%'`)
	if err != nil || len(invalid) != 0 {
		t.Fatalf("events whose user agent lost its start: %v (%v)", invalid, err)
	}
}
