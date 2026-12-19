//go:build conformance

package conformance

import (
	"context"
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
	client  *http.Client
	inst    *localinstance.Instance
	suite   *suite
	project string
	email   string
}

func newBrowser(transport http.RoundTripper, inst *localinstance.Instance, s *suite, project, email string) (*browser, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &browser{
		client: &http.Client{
			Transport:     transport,
			Jar:           jar,
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		inst:    inst,
		suite:   s,
		project: project,
		email:   email,
	}, nil
}

type navKind string

const (
	navCallback navKind = "callback"
	navOPPage   navKind = "op_page"
	navOther    navKind = "other_page"
)

type navigation struct {
	Kind   navKind  `json:"kind"`
	Start  string   `json:"start"`
	Method string   `json:"method"`
	Hops   []string `json:"hops"`
	Login  []string `json:"login,omitempty"`
	Status int      `json:"status,omitempty"`
	Page   string   `json:"page,omitempty"`
	Error  string   `json:"error,omitempty"`
}

func (n navigation) summary() string {
	switch n.Kind {
	case navCallback:
		if n.Error != "" {
			return "the OP redirected back with " + n.Error
		}
		return fmt.Sprintf("returned to the suite (%s)", strings.Join(n.Login, ", "))
	default:
		last := n.Start
		if len(n.Hops) > 0 {
			last = n.Hops[len(n.Hops)-1]
		}
		return fmt.Sprintf("stopped on %s with HTTP %d: %s", stripQuery(last), n.Status, n.Page)
	}
}

var (
	submitURLPattern = regexp.MustCompile(`xhr\.open\('POST',\s*("(?:[^"\\]|\\.)*")`)
	formPostAction   = regexp.MustCompile(`<form method="post" action="([^"]+)">`)
	formPostField    = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)
)

func (b *browser) visit(ctx context.Context, method, start string) (navigation, error) {
	nav := navigation{Start: start, Method: method}
	target := start
	var form url.Values
	if method == http.MethodPost {
		u, err := url.Parse(start)
		if err != nil {
			return nav, err
		}
		form = u.Query()
		u.RawQuery = ""
		target = u.String()
	}
	for range 20 {
		u, err := url.Parse(target)
		if err != nil {
			return nav, fmt.Errorf("parse %q: %w", target, err)
		}
		if b.isHostedLogin(u) {
			done, steps, err := b.inst.DriveLogin(ctx, b.client, b.project, u.Query().Get("login"), b.email)
			nav.Login = append(nav.Login, steps...)
			if err != nil {
				return nav, fmt.Errorf("hosted login: %w", err)
			}
			if done.FormAction != "" {
				form = url.Values{}
				for _, field := range done.FormFields {
					form.Add(field.Name, field.Value)
				}
				method, target = http.MethodPost, done.FormAction
			} else {
				method, target, form = http.MethodGet, done.RedirectURI, nil
			}
			nav.Hops = append(nav.Hops, method+" "+target)
			continue
		}
		if b.isHostedLogout(u) {
			next, err := b.inst.ConfirmLogout(ctx, b.client, u.Query().Get("logout"))
			nav.Login = append(nav.Login, "confirm logout")
			if err != nil {
				return nav, fmt.Errorf("hosted logout: %w", err)
			}
			if next == "" {
				nav.Kind, nav.Status, nav.Page = navOPPage, http.StatusOK, "the hosted page's signed-out state"
				return nav, nil
			}
			method, target, form = http.MethodGet, next, nil
			nav.Hops = append(nav.Hops, "GET "+target)
			continue
		}
		resp, err := b.send(ctx, method, target, form)
		if err != nil {
			return nav, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return nav, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			next, err := u.Parse(resp.Header.Get("Location"))
			if err != nil {
				return nav, fmt.Errorf("redirect from %s: %w", target, err)
			}
			method, target, form = http.MethodGet, next.String(), nil
			nav.Hops = append(nav.Hops, "GET "+target)
			continue
		}
		if m := formPostAction.FindSubmatch(body); m != nil && strings.HasPrefix(target, b.inst.PublicURL) && resp.StatusCode == http.StatusOK {
			form = url.Values{}
			for _, field := range formPostField.FindAllSubmatch(body, -1) {
				form.Add(html.UnescapeString(string(field[1])), html.UnescapeString(string(field[2])))
			}
			method, target = http.MethodPost, html.UnescapeString(string(m[1]))
			nav.Hops = append(nav.Hops, method+" "+target)
			continue
		}
		if m := submitURLPattern.FindSubmatch(body); m != nil && strings.HasPrefix(target, b.suite.baseURL) {
			var submit string
			if err := json.Unmarshal(m[1], &submit); err != nil {
				return nav, fmt.Errorf("the suite's callback page: %w", err)
			}
			fragment := ""
			if u.Fragment != "" {
				fragment = "#" + u.EscapedFragment()
			}
			if err := b.submitFragment(ctx, submit, fragment); err != nil {
				return nav, err
			}
			nav.Kind = navCallback
			nav.Error = callbackError(u, form)
			return nav, nil
		}
		nav.Status = resp.StatusCode
		nav.Page = truncate(collapse(string(body)), 300)
		switch {
		case strings.HasPrefix(target, b.inst.PublicURL):
			nav.Kind = navOPPage
		case strings.HasPrefix(target, b.suite.baseURL) && resp.StatusCode == http.StatusOK:
			nav.Kind = navCallback
			nav.Error = callbackError(u, form)
		default:
			nav.Kind = navOther
		}
		return nav, nil
	}
	return nav, errors.New("more than 20 redirects")
}

func (b *browser) isHostedLogin(u *url.URL) bool {
	return strings.HasPrefix(u.String(), b.inst.PublicURL+"/auth/login") && u.Query().Get("login") != ""
}

func (b *browser) isHostedLogout(u *url.URL) bool {
	return strings.HasPrefix(u.String(), b.inst.PublicURL+"/auth/logout") && u.Query().Get("logout") != ""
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
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, stripQuery(target), err)
	}
	return resp, nil
}

func (b *browser) submitFragment(ctx context.Context, submit, fragment string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, submit, strings.NewReader(fragment))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("submit the callback fragment: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("the suite refused the callback fragment: HTTP %d %s", resp.StatusCode, truncate(string(raw), 200))
	}
	return nil
}

func callbackError(u *url.URL, form url.Values) string {
	params := u.Query()
	if fragment, err := url.ParseQuery(u.Fragment); err == nil && fragment.Get("error") != "" {
		params = fragment
	}
	if form.Get("error") != "" {
		params = form
	}
	if params.Get("error") == "" {
		return ""
	}
	return fmt.Sprintf("error=%s (%s)", params.Get("error"), params.Get("error_description"))
}

var tagPattern = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)

func collapse(s string) string {
	return strings.Join(strings.Fields(tagPattern.ReplaceAllString(s, " ")), " ")
}

func stripQuery(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		return raw[:i]
	}
	return raw
}
