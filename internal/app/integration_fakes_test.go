//go:build integration

package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	hostedv1connect "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1/hostedv1connect"
)

type fakePostmark struct {
	server   *httptest.Server
	settle   func()
	mu       sync.Mutex
	sent     []map[string]any
	status   int
	body     string
	accepted func(email map[string]any, id string)
}

func (f *fakePostmark) refuse(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fakePostmark) onAccept(accepted func(email map[string]any, id string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accepted = accepted
}

func newFakePostmark(t *testing.T, settle func()) *fakePostmark {
	f := &fakePostmark{settle: settle}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("X-Postmark-Server-Token") != "pm-server-token" {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"ErrorCode":10,"Message":"Bad or missing Server API token."}`)
			return
		}
		if f.status != 0 {
			w.WriteHeader(f.status)
			io.WriteString(w, f.body)
			return
		}
		var email map[string]any
		if err := json.NewDecoder(r.Body).Decode(&email); err != nil {
			t.Errorf("fake Postmark could not decode: %v", err)
		}
		f.sent = append(f.sent, email)
		id := fmt.Sprintf("pm-%d", len(f.sent))
		if f.accepted != nil {
			f.accepted(email, id)
		}
		fmt.Fprintf(w, `{"MessageID":%q,"ErrorCode":0}`, id)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakePostmark) messages() []map[string]any {
	f.settle()
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.sent...)
}

type fakeZone struct {
	mu  sync.Mutex
	txt map[string][]string
}

func (z *fakeZone) LookupTXT(_ context.Context, name string) ([]string, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if records, ok := z.txt[name]; ok {
		return records, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (z *fakeZone) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (z *fakeZone) LookupCNAME(_ context.Context, name string) (string, error) {
	return name + ".", nil
}

type console struct {
	providers    adminv1connect.EmailProviderServiceClient
	domains      adminv1connect.DomainCheckServiceClient
	branding     adminv1connect.BrandingServiceClient
	previews     dashboardv1connect.PreviewServiceClient
	abuse        adminv1connect.AbuseRulesServiceClient
	users        adminv1connect.ProjectUserServiceClient
	emails       adminv1connect.EmailMessageServiceClient
	systemEmails dashboardv1connect.EmailMessageServiceClient
	webhooks     adminv1connect.WebhookServiceClient
	analytics    dashboardv1connect.AnalyticsServiceClient
	oidcClients  adminv1connect.OidcClientServiceClient
	connections  dashboardv1connect.ConnectionServiceClient
	logins       hostedv1connect.LoginServiceClient
}

func (b *browser) console() console {
	return console{
		providers:    adminv1connect.NewEmailProviderServiceClient(rpcClient(b.client, b.h.api)),
		domains:      adminv1connect.NewDomainCheckServiceClient(rpcClient(b.client, b.h.api)),
		branding:     adminv1connect.NewBrandingServiceClient(rpcClient(b.client, b.h.api)),
		previews:     dashboardv1connect.NewPreviewServiceClient(rpcClient(b.client, b.h.api)),
		abuse:        adminv1connect.NewAbuseRulesServiceClient(rpcClient(b.client, b.h.api)),
		users:        adminv1connect.NewProjectUserServiceClient(rpcClient(b.client, b.h.api)),
		emails:       adminv1connect.NewEmailMessageServiceClient(rpcClient(b.client, b.h.api)),
		systemEmails: dashboardv1connect.NewEmailMessageServiceClient(rpcClient(b.client, b.h.api)),
		webhooks:     adminv1connect.NewWebhookServiceClient(rpcClient(b.client, b.h.api)),
		analytics:    dashboardv1connect.NewAnalyticsServiceClient(rpcClient(b.client, b.h.api)),
		oidcClients:  adminv1connect.NewOidcClientServiceClient(rpcClient(b.client, b.h.api)),
		connections:  dashboardv1connect.NewConnectionServiceClient(rpcClient(b.client, b.h.api)),
		logins:       hostedv1connect.NewLoginServiceClient(rpcClient(b.client, b.h.api)),
	}
}

type workspace struct {
	owner   *browser
	console console
	project string
}

func (h *harness) workspace() workspace {
	h.t.Helper()
	owner := h.browser()
	owner.signIn("owner@example.com")
	return workspace{owner: owner, console: owner.console(), project: owner.createProject("Storefront")}
}

func (b *browser) createProject(name string) string {
	b.h.t.Helper()
	created, err := b.creates.CreateProject(b.h.ctx, dashboardv1.CreateProjectRequest_builder{
		Project: dashboardv1.Project_builder{DisplayName: proto.String(name)}.Build(),
	}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return created.GetProject().GetName()
}

func (b *browser) key(project string, kind adminv1.ApiKeyKind) string {
	b.h.t.Helper()
	resp, err := b.apiKeys.CreateApiKey(b.h.ctx, adminv1.CreateApiKeyRequest_builder{
		Parent: proto.String(project),
		ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("test"), Kind: kind.Enum()}.Build(),
	}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return resp.GetApiKey().GetSecret()
}

func (w workspace) setOneEmailPerUser(enabled bool) error {
	w.owner.h.t.Helper()
	_, err := updatePolicy(w.owner, w.project, adminv1.SignInPolicy_builder{OneEmailPerUser: proto.Bool(enabled)}.Build(), "one_email_per_user")
	return err
}

func (w workspace) allowSeveralEmails() {
	w.owner.h.t.Helper()
	if err := w.setOneEmailPerUser(false); err != nil {
		w.owner.h.t.Fatal(err)
	}
}

func (w workspace) key(kind adminv1.ApiKeyKind) string {
	w.owner.h.t.Helper()
	return w.owner.key(w.project, kind)
}
