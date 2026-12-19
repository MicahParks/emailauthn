//go:build conformance

package conformance

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/oidc/localinstance"
)

const (
	alias         = "emailauthn"
	endUser       = "conformance@example.com"
	moduleTimeout = 5 * time.Minute
	settleTime    = 8 * time.Second
)

type planSpec struct {
	name    string
	variant map[string]string
}

var plans = []planSpec{
	{name: "oidcc-basic-certification-test-plan", variant: map[string]string{"server_metadata": "discovery", "client_registration": "static_client"}},
	{name: "oidcc-config-certification-test-plan"},
	{name: "oidcc-formpost-basic-certification-test-plan", variant: map[string]string{"server_metadata": "discovery", "client_registration": "static_client"}},
	{name: "oidcc-rp-initiated-logout-certification-test-plan", variant: map[string]string{"client_registration": "static_client", "response_type": "code"}},
}

var defaultPlans = []string{"oidcc-basic-certification-test-plan", "oidcc-config-certification-test-plan", "oidcc-rp-initiated-logout-certification-test-plan"}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func list(name string, fallback []string) []string {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

type harness struct {
	t         *testing.T
	transport http.RoundTripper
	inst      *localinstance.Instance
	suite     *suite
	project   string
	issuer    string
	clients   [3]localinstance.Client
	redirect  string
	logout    string
	modules   []string
	image     string
}

func TestConformance(t *testing.T) {
	ctx := t.Context()
	devDir := env("CONFORMANCE_DIR", filepath.Join("..", "..", "..", ".dev", "conformance"))
	publicURL := env("CONFORMANCE_PUBLIC_URL", "https://localhost:3631")
	suiteURL := env("CONFORMANCE_SUITE_URL", "https://localhost:3634")

	pem, err := os.ReadFile(filepath.Join(devDir, "certs", "cert.pem"))
	if err != nil {
		t.Fatalf("read the TLS certificate the recipe writes: %v", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("the TLS certificate does not parse")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, MaxIdleConnsPerHost: 8}

	inst, err := localinstance.New(publicURL, env("CONFORMANCE_ADMIN", "owner@example.com"), filepath.Join(devDir, "instance.log"), transport)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t:         t,
		transport: transport,
		inst:      inst,
		suite:     &suite{baseURL: suiteURL, client: &http.Client{Transport: transport, Timeout: 60 * time.Second}},
		redirect:  suiteURL + "/test/a/" + alias + "/callback",
		logout:    suiteURL + "/test/a/" + alias + "/post_logout_redirect",
		modules:   list("CONFORMANCE_MODULES", nil),
		image:     placeholderImage(),
	}

	var selected []planSpec
	for _, name := range list("CONFORMANCE_PLANS", defaultPlans) {
		i := slices.IndexFunc(plans, func(p planSpec) bool { return p.name == name })
		if i < 0 {
			t.Fatalf("unknown plan %q", name)
		}
		selected = append(selected, plans[i])
	}

	if err := waitHTTP(ctx, transport, publicURL+"/api/healthz", 2*time.Minute); err != nil {
		t.Fatalf("the instance: %v", err)
	}
	if err := waitHTTP(ctx, transport, suiteURL+"/api/plan?length=1", 4*time.Minute); err != nil {
		t.Fatalf("the suite: %v", err)
	}
	if err := h.setUp(ctx); err != nil {
		t.Fatalf("configure the instance: %v", err)
	}

	var all []planResult
	for _, spec := range selected {
		all = append(all, h.runPlan(ctx, spec, filepath.Join(devDir, "results-"+spec.name+".json")))
	}

	t.Log("\n" + table(all))
	failed, harnessErrors := 0, 0
	for _, p := range all {
		if p.Error != "" {
			harnessErrors++
		}
		for _, m := range p.Modules {
			if m.Result == "FAILED" || m.Result == "INTERRUPTED" {
				failed++
			}
			if m.HarnessError != "" {
				harnessErrors++
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d modules FAILED or were INTERRUPTED", failed)
	}
	if harnessErrors > 0 {
		t.Errorf("%d harness errors: the driver could not finish what a module asked of it", harnessErrors)
	}
}

func waitHTTP(ctx context.Context, transport http.RoundTripper, target string, limit time.Duration) error {
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	deadline := time.Now().Add(limit)
	var last error
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		last = err
		if err := localinstance.Sleep(ctx, time.Second); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s did not answer within %s: %w", target, limit, last)
}

func (h *harness) setUp(ctx context.Context) error {
	if err := h.inst.SignIn(ctx); err != nil {
		return fmt.Errorf("dashboard sign-in: %w", err)
	}
	project, err := h.inst.CreateProject(ctx, "Conformance "+time.Now().UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return err
	}
	h.project = project
	h.issuer = h.inst.PublicURL + "/api/" + project
	if err := h.inst.LiftChallengeLimits(ctx, project); err != nil {
		return err
	}
	for i, name := range []string{"Conformance client", "Conformance client 2", "Conformance client_secret_post"} {
		c, err := h.inst.CreateClient(ctx, project, localinstance.ClientSpec{DisplayName: name, RedirectURIs: []string{h.redirect}, PostLogoutRedirectURIs: []string{h.logout}})
		if err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
		h.clients[i] = c
	}
	h.t.Logf("project %s, issuer %s", project, h.issuer)
	return nil
}

func (h *harness) planConfig(plan string) map[string]any {
	return map[string]any{
		"alias":              alias,
		"description":        "EmailAuthn " + plan,
		"server":             map[string]any{"discoveryUrl": h.issuer + "/.well-known/openid-configuration"},
		"client":             map[string]any{"client_id": h.clients[0].ID, "client_secret": h.clients[0].Secret},
		"client2":            map[string]any{"client_id": h.clients[1].ID, "client_secret": h.clients[1].Secret},
		"client_secret_post": map[string]any{"client_id": h.clients[2].ID, "client_secret": h.clients[2].Secret},
	}
}

func (h *harness) runPlan(ctx context.Context, spec planSpec, out string) planResult {
	result := planResult{Plan: spec.name, Started: time.Now().UTC()}
	plan, err := h.suite.createPlan(ctx, spec.name, spec.variant, h.planConfig(spec.name))
	if err != nil {
		result.Error = err.Error()
		h.t.Errorf("create plan %s: %v", spec.name, err)
		return result
	}
	result.PlanID = plan.ID
	result.PlanURL = h.suite.baseURL + "/plan-detail.html?plan=" + plan.ID
	h.t.Logf("plan %s: %d modules, %s", spec.name, len(plan.Modules), result.PlanURL)
	for _, m := range plan.Modules {
		if len(h.modules) > 0 && !slices.Contains(h.modules, m.TestModule) {
			continue
		}
		r := h.runModule(ctx, plan.ID, m)
		h.t.Logf("%-55s %-12s %-10s %5.1fs %s", r.Module, r.Status, r.Result, r.Seconds, r.brief())
		result.Modules = append(result.Modules, r)
		result.Seconds = time.Since(result.Started).Seconds()
		if err := writeJSON(out, result); err != nil {
			h.t.Errorf("write %s: %v", out, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return result
}

func (h *harness) runModule(ctx context.Context, planID string, m planModule) (r moduleResult) {
	r = moduleResult{Module: m.TestModule, Variant: m.Variant}
	start := time.Now()
	defer func() { r.Seconds = time.Since(start).Round(100 * time.Millisecond).Seconds() }()
	id, err := h.suite.createModule(ctx, planID, m)
	if err != nil {
		r.Status, r.HarnessError = "NOT_RUN", err.Error()
		return r
	}
	r.TestID = id
	r.LogURL = h.suite.baseURL + "/log-detail.html?log=" + id
	b, err := newBrowser(h.transport, h.inst, h.suite, h.project, endUser)
	if err != nil {
		r.HarnessError = err.Error()
		return r
	}
	mctx, cancel := context.WithTimeout(ctx, moduleTimeout)
	defer cancel()
	stop := ""
	if err := h.drive(mctx, id, b, &r); err != nil {
		switch {
		case errors.Is(err, errStopModule):
			stop = "stopped by the harness"
		case mctx.Err() != nil && ctx.Err() == nil:
			r.Notes = append(r.Notes, fmt.Sprintf("timed out after %s", moduleTimeout))
			stop = "timed out"
		default:
			r.HarnessError = err.Error()
			stop = "harness error"
		}
	}
	if stop != "" {
		if err := h.suite.cancel(ctx, id); err != nil {
			r.Notes = append(r.Notes, "cancel: "+err.Error())
		}
		_, _ = h.suite.waitState(ctx, id, []string{"FINISHED", "INTERRUPTED"}, 15*time.Second)
	}
	info, err := h.suite.info(ctx, id)
	if err != nil {
		r.HarnessError = strings.TrimSpace(r.HarnessError + "; " + err.Error())
		return r
	}
	r.Status, r.Result = info.Status, info.Result
	if r.Result == "" || r.Result == "UNKNOWN" {
		r.Result = info.Status
	}
	entries, err := h.suite.log(ctx, id)
	if err != nil {
		r.Notes = append(r.Notes, "read log: "+err.Error())
		return r
	}
	for _, e := range entries {
		if f, ok := findingFrom(e); ok {
			r.Findings = append(r.Findings, f)
		}
	}
	return r
}

var reported = []string{"FAILURE", "WARNING", "INTERRUPTED", "SKIPPED"}

var bookkeeping = []string{"_id", "testId", "testOwner", "time", "src", "msg", "result", "requirements", "blockId", "startBlock"}

func findingFrom(e map[string]any) (finding, bool) {
	result, _ := e["result"].(string)
	if !slices.Contains(reported, result) {
		return finding{}, false
	}
	f := finding{Result: result, Details: map[string]any{}}
	f.Condition, _ = e["src"].(string)
	f.Message, _ = e["msg"].(string)
	if reqs, ok := e["requirements"].([]any); ok {
		for _, req := range reqs {
			if s, ok := req.(string); ok {
				f.Requirements = append(f.Requirements, s)
			}
		}
	}
	for k, v := range e {
		if !slices.Contains(bookkeeping, k) {
			f.Details[k] = v
		}
	}
	if len(f.Details) == 0 {
		f.Details = nil
	}
	return f, true
}

var errStopModule = errors.New("stop the module")

func (h *harness) drive(ctx context.Context, id string, b *browser, r *moduleResult) error {
	lastNav := time.Now()
	var lastKind navKind
	var configuredAt time.Time
	uploads := 0
	for {
		state, err := h.suite.waitState(ctx, id, []string{"CONFIGURED", "WAITING", "FINISHED", "INTERRUPTED"}, 5*time.Second)
		if err != nil {
			return err
		}
		switch state {
		case "FINISHED", "INTERRUPTED":
			return nil
		case "CONFIGURED":
			if configuredAt.IsZero() {
				configuredAt = time.Now()
			} else if time.Since(configuredAt) > 20*time.Second {
				r.NotRun = "it waits for the tester to start it by hand"
				return errStopModule
			}
			if err := localinstance.Sleep(ctx, time.Second); err != nil {
				return err
			}
			continue
		case "WAITING":
		default:
			continue
		}
		status, err := h.suite.runnerStatus(ctx, id)
		if err != nil {
			return err
		}
		if pending := status.Browser.URLsWithMethod; len(pending) > 0 {
			p := pending[0]
			if p.Method == "" {
				p.Method = http.MethodGet
			}
			if err := h.suite.markVisited(ctx, id, p.URL); err != nil {
				return err
			}
			nav, err := b.visit(ctx, p.Method, p.URL)
			r.Browser = append(r.Browser, nav)
			if err != nil {
				return fmt.Errorf("browser at %s %s: %w", p.Method, stripQuery(p.URL), err)
			}
			lastNav, lastKind = time.Now(), nav.Kind
			continue
		}
		open, err := h.suite.openPlaceholders(ctx, id)
		if err != nil {
			return err
		}
		idle := time.Since(lastNav)
		if len(open) > 0 && (lastKind == navOPPage || idle > settleTime) && uploads < 2 {
			for _, placeholder := range open {
				if err := h.suite.fillPlaceholder(ctx, id, placeholder, h.image); err != nil {
					return err
				}
				uploads++
			}
			why := "after the second authorization"
			if lastKind == navOPPage {
				why = "for the page the OP showed"
			}
			r.Notes = append(r.Notes, fmt.Sprintf("uploaded a placeholder image to %d screenshot request(s) %s", len(open), why))
			lastNav = time.Now()
			continue
		}
		if lastKind != "" && lastKind != navCallback && len(open) == 0 && idle > 2*settleTime {
			last := r.Browser[len(r.Browser)-1]
			r.Notes = append(r.Notes, fmt.Sprintf("the OP answered HTTP %d (%s) instead of redirecting back, and the module has no screenshot request for it, so it waits for a callback that cannot come; the harness stopped it", last.Status, last.Page))
			return errStopModule
		}
		if err := localinstance.Sleep(ctx, 500*time.Millisecond); err != nil {
			return err
		}
	}
}

func placeholderImage() string {
	img := image.NewRGBA(image.Rect(0, 0, 480, 120))
	for y := range 120 {
		for x := range 480 {
			c := color.RGBA{R: 240, G: 240, B: 240, A: 255}
			if x < 4 || y < 4 || x >= 476 || y >= 116 {
				c = color.RGBA{R: 80, G: 80, B: 80, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
