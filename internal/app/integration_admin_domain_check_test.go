//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminDomainChecks(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	name := w.project + "/domainCheck"
	checks := func(c *connect.Client) adminv1connect.DomainCheckServiceClient {
		return adminv1connect.NewDomainCheckServiceClient(c)
	}
	_, err := checks(callers.bootstrap).GetDomainCheck(h.ctx, adminv1.GetDomainCheckRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = checks(callers.bootstrap).RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_PROVIDER_NOT_CONFIGURED)

	h.setAdminProvider(callers.bootstrap, w.project+"/emailProvider")
	ran, err := checks(callers.bootstrap).RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{Name: proto.String(name), DkimSelectors: []string{" S1 ", ""}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if c := ran.GetDomainCheck(); c.GetDomain() != "example.com" || len(c.GetFindings()) == 0 || len(c.GetDkimSelectors()) != 1 || c.GetDkimSelectors()[0] != "s1" ||
		c.GetProviderKind() != adminv1.EmailProviderKind_EMAIL_PROVIDER_KIND_POSTMARK {
		t.Fatalf("ran %v", c)
	}

	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := checks(c).GetDomainCheck(h.ctx, adminv1.GetDomainCheckRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
		"run": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := checks(c).RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
	})
	h.wantActors("email_provider.tested", callers, developerRole)

	_, err = checks(callers.bootstrap).RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{
		Name:          proto.String(name),
		DkimSelectors: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"},
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
}
