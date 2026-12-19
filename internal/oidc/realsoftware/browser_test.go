//go:build realsoftware

package realsoftware

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/oidc/localinstance"
)

type browser struct {
	client    *http.Client
	inst      *localinstance.Instance
	project   string
	email     string
	authorize []url.Values
	logouts   []url.Values
	trail     []string
	last      page
}

func newBrowser(inst *localinstance.Instance, project, email string) (*browser, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &browser{
		client: &http.Client{
			Jar:           jar,
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		inst:    inst,
		project: project,
		email:   email,
	}, nil
}

type page struct {
	url    *url.URL
	status int
	header http.Header
	body   []byte
}

func (p page) text() string {
	return strings.Join(strings.Fields(tagPattern.ReplaceAllString(string(p.body), " ")), " ")
}

var (
	tagPattern     = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)
	formPostAction = regexp.MustCompile(`<form method="post" action="([^"]+)">`)
	formPostField  = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)
)

var errHostedLogin = errors.New("the navigation reached the hosted sign-in page")

const confirmedOnHostedPage = "confirmed the sign-out on the hosted page"

func (b *browser) visit(ctx context.Context, target string) (page, error) {
	return b.navigate(ctx, http.MethodGet, target, nil, true)
}

func (b *browser) navigate(ctx context.Context, method, target string, form url.Values, signIn bool) (page, error) {
	for range 30 {
		u, err := url.Parse(target)
		if err != nil {
			return page{}, fmt.Errorf("parse %q: %w", target, err)
		}
		b.trail = append(b.trail, method+" "+redact(u))
		if b.isInstance(u) {
			params := u.Query()
			if method == http.MethodPost {
				params = form
			}
			switch {
			case strings.HasSuffix(u.Path, "/authorize"):
				b.authorize = append(b.authorize, params)
			case strings.HasSuffix(u.Path, "/logout") && strings.Contains(u.Path, "/projects/"):
				b.logouts = append(b.logouts, params)
			}
		}
		if b.isHosted(u, "/auth/login", "login") {
			if !signIn {
				return page{url: u}, errHostedLogin
			}
			done, _, err := b.inst.DriveLogin(ctx, b.client, b.project, u.Query().Get("login"), b.email)
			if err != nil {
				return page{}, fmt.Errorf("hosted login: %w", err)
			}
			if done.FormAction != "" {
				form = url.Values{}
				for _, f := range done.FormFields {
					form.Add(f.Name, f.Value)
				}
				method, target = http.MethodPost, done.FormAction
			} else {
				method, target, form = http.MethodGet, done.RedirectURI, nil
			}
			continue
		}
		if b.isHosted(u, "/auth/logout", "logout") {
			next, err := b.inst.ConfirmLogout(ctx, b.client, u.Query().Get("logout"))
			if err != nil {
				return page{}, fmt.Errorf("hosted logout: %w", err)
			}
			b.trail = append(b.trail, confirmedOnHostedPage)
			if next == "" {
				return page{url: u, status: http.StatusOK, body: []byte("the hosted page's signed-out state")}, nil
			}
			method, target, form = http.MethodGet, next, nil
			continue
		}
		resp, err := b.send(ctx, method, target, form)
		if err != nil {
			return page{}, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil {
			return page{}, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "" {
			next, err := u.Parse(resp.Header.Get("Location"))
			if err != nil {
				return page{}, fmt.Errorf("redirect from %s: %w", target, err)
			}
			method, target, form = http.MethodGet, next.String(), nil
			continue
		}
		if m := formPostAction.FindSubmatch(body); m != nil && resp.StatusCode == http.StatusOK && b.isInstance(u) {
			form = url.Values{}
			for _, f := range formPostField.FindAllSubmatch(body, -1) {
				form.Add(html.UnescapeString(string(f[1])), html.UnescapeString(string(f[2])))
			}
			method, target = http.MethodPost, html.UnescapeString(string(m[1]))
			continue
		}
		b.last = page{url: u, status: resp.StatusCode, header: resp.Header, body: body}
		return b.last, nil
	}
	return page{}, errors.New("more than 30 redirects")
}

func (b *browser) isInstance(u *url.URL) bool {
	return strings.HasPrefix(u.String(), b.inst.PublicURL+"/")
}

func (b *browser) isHosted(u *url.URL, path, param string) bool {
	return strings.HasPrefix(u.String(), b.inst.PublicURL+path) && u.Query().Get(param) != ""
}

func (b *browser) send(ctx context.Context, method, target string, form url.Values) (*http.Response, error) {
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, redact(req.URL), err)
	}
	return resp, nil
}

func (b *browser) json(ctx context.Context, target string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK || out == nil {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, fmt.Errorf("%s answered %s: %w", target, truncate(string(raw), 200), err)
	}
	return resp.StatusCode, nil
}

func (b *browser) signedInAtIssuer(ctx context.Context, issuer, clientID, redirectURI string) (bool, error) {
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI}, "scope": {"openid"}, "prompt": {"none"},
		"state": {"probe"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	resp, err := b.send(ctx, http.MethodGet, issuer+"/authorize?"+params.Encode(), nil)
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil {
		return false, fmt.Errorf("the prompt=none probe answered %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	switch q := location.Query(); {
	case q.Get("code") != "":
		return true, nil
	case q.Get("error") == "login_required":
		return false, nil
	default:
		return false, fmt.Errorf("the prompt=none probe answered %v", q)
	}
}

func redact(u *url.URL) string {
	c := *u
	q := c.Query()
	for _, secret := range []string{"code", "id_token_hint", "state", "nonce", "code_challenge", "login", "logout", "hint"} {
		if q.Has(secret) {
			q.Set(secret, "…")
		}
	}
	c.RawQuery = q.Encode()
	s, _ := url.PathUnescape(c.String())
	return s
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func jsonText(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(buf.String())
}
