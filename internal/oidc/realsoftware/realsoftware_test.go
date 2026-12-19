//go:build realsoftware

package realsoftware

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"text/tabwriter"
	"time"

	"github.com/MicahParks/emailauthn/internal/oidc/localinstance"
)

const (
	endUser     = "rp-user@example.com"
	endUserName = "Ada Example"
	composeFile = "compose.yaml"
)

type run struct {
	t    *testing.T
	inst *localinstance.Instance
	dir  string
	target
}

type target struct {
	alg      string
	project  string
	issuer   string
	admins   string
	activate time.Time
}

var algorithms = []string{"RS256", "ES256", "EdDSA"}

type observation struct {
	Scope               string `json:"scope,omitempty"`
	CodeChallengeMethod string `json:"code_challenge_method,omitempty"`
	ResponseMode        string `json:"response_mode,omitempty"`
	Nonce               bool   `json:"nonce"`
	Prompt              string `json:"prompt,omitempty"`
	LogoutParams        string `json:"logout_params,omitempty"`
}

type outcome struct {
	Product   string         `json:"product"`
	Algorithm string         `json:"algorithm"`
	Version   string         `json:"version"`
	Passed    bool           `json:"passed"`
	Skipped   string         `json:"skipped,omitempty"`
	Identity  map[string]any `json:"identity,omitempty"`
	Logout    string         `json:"logout,omitempty"`
	SSOEnded  bool           `json:"sso_ended"`
	Seen      observation    `json:"seen"`
	Error     string         `json:"error,omitempty"`
	Notes     []string       `json:"notes,omitempty"`
	Trail     []string       `json:"trail,omitempty"`
	Seconds   float64        `json:"seconds"`
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func TestRealSoftware(t *testing.T) {
	ctx := t.Context()
	dir := env("REALSOFTWARE_DIR", filepath.Join("..", "..", "..", ".dev", "realsoftware"))
	inst, err := localinstance.New(env("REALSOFTWARE_PUBLIC_URL", "http://localhost:3660"), env("REALSOFTWARE_ADMIN", "owner@example.com"), filepath.Join(dir, "instance.log"), http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	r := &run{t: t, inst: inst, dir: dir}
	if err := inst.SignIn(ctx); err != nil {
		t.Fatalf("dashboard sign-in: %v", err)
	}
	var targets []target
	for _, name := range strings.Split(env("REALSOFTWARE_ALGORITHMS", "RS256"), ",") {
		i := slices.IndexFunc(algorithms, func(a string) bool { return strings.EqualFold(a, strings.TrimSpace(name)) })
		if i < 0 {
			t.Fatalf("unknown algorithm %q, want one of %v", name, algorithms)
		}
		tg, err := r.newTarget(ctx, algorithms[i])
		if err != nil {
			t.Fatalf("configure a project for %s: %v", algorithms[i], err)
		}
		targets = append(targets, tg)
	}
	selected := products
	if names := os.Getenv("REALSOFTWARE_PRODUCTS"); names != "" {
		selected = nil
		for _, name := range strings.Split(names, ",") {
			i := slices.IndexFunc(products, func(p product) bool { return p.name == strings.TrimSpace(name) })
			if i < 0 {
				t.Fatalf("unknown product %q", name)
			}
			selected = append(selected, products[i])
		}
	}
	var all []outcome
	for _, tg := range targets {
		if wait := time.Until(tg.activate); wait > 0 {
			t.Logf("waiting %s for the %s key to sign", wait.Round(time.Second), tg.alg)
			if err := localinstance.Sleep(ctx, wait+2*time.Second); err != nil {
				t.Fatal(err)
			}
		}
		r.target = tg
		for _, p := range selected {
			o := r.runProduct(ctx, p)
			t.Logf("%-14s %-6s %-6v %s%s", o.Product, o.Algorithm, o.Passed, o.Skipped, o.Error)
			all = append(all, o)
			if err := writeJSON(filepath.Join(dir, "results.json"), all); err != nil {
				t.Error(err)
			}
		}
	}
	t.Log("\n" + table(all))
	for _, o := range all {
		if !o.Passed && o.Skipped == "" {
			t.Errorf("%s with %s: %s", o.Product, o.Algorithm, o.Error)
		}
	}
}

func (r *run) newTarget(ctx context.Context, alg string) (target, error) {
	tg := target{alg: alg}
	project, err := r.inst.CreateProject(ctx, "Real software "+alg+" "+time.Now().UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return tg, err
	}
	tg.project = project
	tg.issuer = r.inst.PublicURL + "/api/" + project
	if err := r.inst.LiftChallengeLimits(ctx, project); err != nil {
		return tg, err
	}
	group, err := r.inst.CreateGroup(ctx, project, "admins")
	if err != nil {
		return tg, fmt.Errorf("create the admins group: %w", err)
	}
	tg.admins = group[strings.LastIndex(group, "/")+1:]
	if _, err := r.inst.CreateUser(ctx, project, endUser, endUserName, []string{group}); err != nil {
		return tg, fmt.Errorf("create the end user: %w", err)
	}
	if alg != "RS256" {
		if tg.activate, err = r.inst.RotateSigningKey(ctx, project, alg); err != nil {
			return tg, fmt.Errorf("rotate the signing key to %s: %w", alg, err)
		}
	}
	r.t.Logf("%s: project %s, issuer %s, admins group %s", alg, project, tg.issuer, tg.admins)
	return tg, nil
}

type product struct {
	name        string
	services    []string
	client      func(r *run) localinstance.ClientSpec
	env         func(r *run, c localinstance.Client) map[string]string
	ready       string
	setup       func(ctx context.Context, r *run, c localinstance.Client) error
	version     func(ctx context.Context, r *run, b *browser) string
	signIn      func(ctx context.Context, r *run, b *browser) (map[string]any, error)
	signOut     func(ctx context.Context, r *run, b *browser) (string, error)
	probe       string
	unsupported map[string]string
}

func (r *run) runProduct(ctx context.Context, p product) (o outcome) {
	o = outcome{Product: p.name, Algorithm: r.alg}
	if reason := p.unsupported[r.alg]; reason != "" {
		o.Skipped = reason
		return o
	}
	start := time.Now()
	defer func() { o.Seconds = time.Since(start).Round(100 * time.Millisecond).Seconds() }()
	spec := p.client(r)
	if spec.DisplayName == "" {
		spec.DisplayName = p.name
	}
	c, err := r.inst.CreateClient(ctx, r.project, spec)
	if err != nil {
		o.Error = "create the client: " + err.Error()
		return o
	}
	vars := map[string]string{"ISSUER": r.issuer, "ADMINS_GROUP": r.admins}
	for k, v := range p.env(r, c) {
		vars[k] = v
	}
	defer func() {
		logs, _ := r.compose(context.WithoutCancel(ctx), vars, append([]string{"logs", "--no-color", "--tail", "400"}, p.services...)...)
		_ = os.WriteFile(filepath.Join(r.dir, p.name+".log"), logs, 0o644)
		if out, err := r.compose(context.WithoutCancel(ctx), vars, append([]string{"rm", "--stop", "--force", "--volumes"}, p.services...)...); err != nil {
			o.Notes = append(o.Notes, "stop: "+err.Error()+": "+truncate(string(out), 300))
		}
	}()
	if out, err := r.compose(ctx, vars, append([]string{"up", "--detach", "--build", "--wait", "--quiet-pull"}, p.services...)...); err != nil {
		o.Error = "start: " + err.Error() + ": " + truncate(string(out), 600)
		return o
	}
	b, err := newBrowser(r.inst, r.project, endUser)
	if err != nil {
		o.Error = err.Error()
		return o
	}
	defer func() {
		o.Trail = b.trail
		if !o.Passed && b.last.body != nil {
			_ = os.WriteFile(filepath.Join(r.dir, p.name+"-last-page.html"), b.last.body, 0o644)
		}
		if len(b.authorize) > 0 {
			a := b.authorize[0]
			o.Seen.Scope, o.Seen.CodeChallengeMethod, o.Seen.ResponseMode, o.Seen.Nonce, o.Seen.Prompt = a.Get("scope"), a.Get("code_challenge_method"), a.Get("response_mode"), a.Get("nonce") != "", a.Get("prompt")
		}
		if len(b.logouts) > 0 {
			var names []string
			for name := range b.logouts[len(b.logouts)-1] {
				names = append(names, name)
			}
			slices.Sort(names)
			o.Seen.LogoutParams = strings.Join(names, " ")
		}
	}()
	if err := waitReady(ctx, b, p.ready, 3*time.Minute); err != nil {
		o.Error = err.Error()
		return o
	}
	if p.setup != nil {
		if err := p.setup(ctx, r, c); err != nil {
			o.Error = "set up: " + err.Error()
			return o
		}
	}
	o.Version = p.version(ctx, r, b)
	identity, err := p.signIn(ctx, r, b)
	o.Identity = identity
	if err != nil {
		o.Error = "sign in: " + err.Error()
		return o
	}
	if alg, ok := identity["alg"].(string); ok && alg != r.alg {
		o.Error = fmt.Sprintf("the product saw an ID token signed with %s, want %s", alg, r.alg)
		return o
	}
	if signedIn, err := b.signedInAtIssuer(ctx, r.issuer, c.ID, p.probe); err != nil || !signedIn {
		o.Error = fmt.Sprintf("after signing in, the issuer has no browser session (%v)", err)
		return o
	}
	o.Logout, err = p.signOut(ctx, r, b)
	if err != nil {
		o.Error = "sign out: " + err.Error()
		return o
	}
	signedIn, err := b.signedInAtIssuer(ctx, r.issuer, c.ID, p.probe)
	if err != nil {
		o.Error = "probe the issuer after signing out: " + err.Error()
		return o
	}
	o.SSOEnded = !signedIn
	o.Passed = true
	return o
}

func waitReady(ctx context.Context, b *browser, target string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	var last string
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return err
		}
		resp, err := b.client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
			last = resp.Status
		} else {
			last = err.Error()
		}
		if err := localinstance.Sleep(ctx, time.Second); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s did not answer within %s: %s", target, limit, last)
}

func (r *run) compose(ctx context.Context, vars map[string]string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-f", composeFile}, args...)...)
	cmd.Env = os.Environ()
	for k, v := range vars {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return cmd.CombinedOutput()
}

func (r *run) exec(ctx context.Context, vars map[string]string, args ...string) (string, error) {
	out, err := r.compose(ctx, vars, append([]string{"exec", "-T"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, truncate(string(out), 500))
	}
	return strings.TrimSpace(string(out)), nil
}

func randomSecret(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func table(all []outcome) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PRODUCT\tALG\tVERSION\tRESULT\tIDENTITY\tLOGOUT\tISSUER SESSION ENDED\tSECONDS")
	for _, o := range all {
		result := "PASSED"
		switch {
		case o.Skipped != "":
			result = "SKIPPED"
		case !o.Passed:
			result = "FAILED"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%v\t%.1f\n", o.Product, o.Algorithm, o.Version, result, truncate(jsonText(o.Identity), 90), o.Logout, o.SSOEnded, o.Seconds)
	}
	_ = w.Flush()
	for _, o := range all {
		if o.Skipped != "" {
			fmt.Fprintf(&b, "\n%s with %s: skipped: %s\n", o.Product, o.Algorithm, o.Skipped)
			continue
		}
		fmt.Fprintf(&b, "\n%s with %s: authorize scope %q, PKCE %q, response_mode %q, nonce %v, prompt %q; end-session parameters %q\n", o.Product, o.Algorithm, o.Seen.Scope, o.Seen.CodeChallengeMethod, o.Seen.ResponseMode, o.Seen.Nonce, o.Seen.Prompt, o.Seen.LogoutParams)
		if o.Error != "" {
			fmt.Fprintf(&b, "  error: %s\n", o.Error)
		}
		for _, n := range o.Notes {
			fmt.Fprintf(&b, "  note: %s\n", n)
		}
		if !o.Passed {
			for _, hop := range o.Trail {
				fmt.Fprintf(&b, "  %s\n", hop)
			}
		}
	}
	return b.String()
}

func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func queryOf(raw string) url.Values {
	u, err := url.Parse(raw)
	if err != nil {
		return url.Values{}
	}
	return u.Query()
}
