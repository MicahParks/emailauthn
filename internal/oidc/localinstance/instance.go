//go:build conformance || realsoftware

package localinstance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

type RPCError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("%s (HTTP %d): %s", e.Code, e.Status, e.Message)
}

func Call(ctx context.Context, client *http.Client, publicURL, procedure string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, publicURL+"/api/"+procedure, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", publicURL)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", procedure, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%s: read response: %w", procedure, err)
	}
	if resp.StatusCode != http.StatusOK {
		failure := &RPCError{Status: resp.StatusCode}
		if json.Unmarshal(raw, failure) != nil || failure.Code == "" {
			failure.Code = "unknown"
			failure.Message = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("%s: %w", procedure, failure)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: decode response: %w", procedure, err)
	}
	return nil
}

type flowView struct {
	Name           string   `json:"name"`
	State          string   `json:"state"`
	Step           string   `json:"step"`
	Factors        []string `json:"factors"`
	Skippable      bool     `json:"skippable"`
	EmailChallenge *struct {
		ResendTime string `json:"resendTime"`
	} `json:"emailChallenge"`
}

type Instance struct {
	PublicURL string
	admin     string
	logPath   string
	client    *http.Client

	mu   sync.Mutex
	seen map[string]bool
}

func New(publicURL, admin, logPath string, transport http.RoundTripper) (*Instance, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Instance{
		PublicURL: publicURL,
		admin:     admin,
		logPath:   logPath,
		client:    &http.Client{Transport: transport, Jar: jar, Timeout: 30 * time.Second},
		seen:      map[string]bool{},
	}, nil
}

func (in *Instance) RPC(ctx context.Context, procedure string, req, resp any) error {
	return Call(ctx, in.client, in.PublicURL, procedure, req, resp)
}

func (in *Instance) SignIn(ctx context.Context) error {
	offset, err := fileSize(in.logPath)
	if err != nil {
		return fmt.Errorf("the instance log %s: %w", in.logPath, err)
	}
	type signIn struct {
		SignIn struct {
			Name string   `json:"name"`
			Flow flowView `json:"flow"`
		} `json:"signIn"`
	}
	var created signIn
	if err := in.RPC(ctx, "emailauthn.dashboard.v1.SignInService/CreateSignIn", map[string]any{"intent": "FLOW_INTENT_SIGN_IN", "email": in.admin}, &created); err != nil {
		return err
	}
	name := created.SignIn.Name
	if created.SignIn.Flow.EmailChallenge == nil {
		if err := in.RPC(ctx, "emailauthn.dashboard.v1.SignInService/AdvanceSignIn", map[string]any{"name": name, "input": map[string]any{"sendEmail": map[string]any{}}}, nil); err != nil {
			return err
		}
	}
	code, err := logCode(ctx, in.logPath, offset, in.admin)
	if err != nil {
		return err
	}
	var done signIn
	if err := in.RPC(ctx, "emailauthn.dashboard.v1.SignInService/AdvanceSignIn", map[string]any{"name": name, "input": map[string]any{"emailCode": code}}, &done); err != nil {
		return err
	}
	if done.SignIn.Flow.State != "FLOW_STATE_COMPLETED" {
		return fmt.Errorf("the dashboard sign-in stopped at %s, %s", done.SignIn.Flow.State, done.SignIn.Flow.Step)
	}
	return nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func logCode(ctx context.Context, path string, offset int64, to string) (string, error) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		code, err := scanLogCode(path, offset, to)
		if err != nil || code != "" {
			return code, err
		}
		if err := Sleep(ctx, 250*time.Millisecond); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no code for %s appeared in %s", to, path)
}

func scanLogCode(path string, offset int64, to string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if offset > int64(len(raw)) {
		offset = 0
	}
	code := ""
	for line := range bytes.Lines(raw[offset:]) {
		var entry struct {
			Msg  string `json:"msg"`
			To   string `json:"to"`
			Code string `json:"code"`
		}
		if json.Unmarshal(line, &entry) == nil && entry.Msg == "local mode: email logged, not sent" && entry.To == to && entry.Code != "" {
			code = entry.Code
		}
	}
	return code, nil
}

func (in *Instance) CreateProject(ctx context.Context, displayName string) (string, error) {
	var out struct {
		Project struct {
			Name string `json:"name"`
		} `json:"project"`
	}
	if err := in.RPC(ctx, "emailauthn.dashboard.v1.ProjectService/CreateProject", map[string]any{"project": map[string]any{"displayName": displayName}}, &out); err != nil {
		return "", err
	}
	return out.Project.Name, nil
}

func (in *Instance) LiftChallengeLimits(ctx context.Context, project string) error {
	return in.RPC(ctx, "emailauthn.admin.v1.AbuseRulesService/UpdateAbuseRules", map[string]any{
		"abuseRules": map[string]any{
			"name":                      project + "/abuseRules",
			"challengesPerEmailPerHour": 10000,
			"challengesPerIpPerHour":    10000,
		},
		"updateMask": "challengesPerEmailPerHour,challengesPerIpPerHour",
	}, nil)
}

type ClientSpec struct {
	DisplayName            string
	Public                 bool
	RedirectURIs           []string
	PostLogoutRedirectURIs []string
	IntrospectionAllowed   bool
}

type Client struct {
	ID     string
	Secret string
}

func (in *Instance) CreateClient(ctx context.Context, project string, spec ClientSpec) (Client, error) {
	kind := "OIDC_CLIENT_KIND_CONFIDENTIAL"
	if spec.Public {
		kind = "OIDC_CLIENT_KIND_PUBLIC"
	}
	var out struct {
		OidcClient struct {
			ClientID string `json:"clientId"`
		} `json:"oidcClient"`
		Secret struct {
			Secret string `json:"secret"`
		} `json:"secret"`
	}
	err := in.RPC(ctx, "emailauthn.admin.v1.OidcClientService/CreateOidcClient", map[string]any{
		"parent": project,
		"oidcClient": map[string]any{
			"displayName":            spec.DisplayName,
			"kind":                   kind,
			"redirectUris":           spec.RedirectURIs,
			"postLogoutRedirectUris": spec.PostLogoutRedirectURIs,
			"introspectionAllowed":   spec.IntrospectionAllowed,
		},
	}, &out)
	if err != nil {
		return Client{}, err
	}
	return Client{ID: out.OidcClient.ClientID, Secret: out.Secret.Secret}, nil
}

func (in *Instance) CreateGroup(ctx context.Context, project, displayName string) (string, error) {
	var out struct {
		Group struct {
			Name string `json:"name"`
		} `json:"group"`
	}
	err := in.RPC(ctx, "emailauthn.admin.v1.ProjectGroupService/CreateProjectGroup", map[string]any{"parent": project, "group": map[string]any{"displayName": displayName}}, &out)
	return out.Group.Name, err
}

func (in *Instance) CreateUser(ctx context.Context, project, email, displayName string, groups []string) (string, error) {
	var out struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	err := in.RPC(ctx, "emailauthn.admin.v1.ProjectUserService/CreateProjectUser", map[string]any{
		"parent":  project,
		"request": map[string]any{"user": map[string]any{"displayName": displayName}, "email": email, "emailVerified": true, "groups": groups},
	}, &out)
	return out.User.Name, err
}

func (in *Instance) EmailCode(ctx context.Context, project, to string, since time.Time) (string, error) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var list struct {
			EmailMessages []struct {
				Name       string    `json:"name"`
				CreateTime time.Time `json:"createTime"`
			} `json:"emailMessages"`
		}
		if err := in.RPC(ctx, "emailauthn.admin.v1.EmailMessageService/ListEmailMessages", map[string]any{"parent": project, "pageSize": 20, "toContains": to}, &list); err != nil {
			return "", err
		}
		for _, m := range list.EmailMessages {
			if m.CreateTime.Before(since) || in.wasSeen(m.Name) {
				continue
			}
			var got struct {
				EmailMessage struct {
					To   string `json:"to"`
					Code string `json:"code"`
				} `json:"emailMessage"`
			}
			if err := in.RPC(ctx, "emailauthn.admin.v1.EmailMessageService/GetEmailMessage", map[string]any{"name": m.Name}, &got); err != nil {
				return "", err
			}
			in.markSeen(m.Name)
			if got.EmailMessage.Code != "" && strings.EqualFold(got.EmailMessage.To, to) {
				return got.EmailMessage.Code, nil
			}
		}
		if err := Sleep(ctx, 250*time.Millisecond); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no new email with a code reached %s in the project's email log", to)
}

func (in *Instance) wasSeen(name string) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.seen[name]
}

func (in *Instance) markSeen(name string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.seen[name] = true
}

type FormField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Completion struct {
	RedirectURI string      `json:"redirectUri"`
	FormAction  string      `json:"formAction"`
	FormFields  []FormField `json:"formFields"`
}

func (c *Completion) usable() bool {
	return c != nil && (c.RedirectURI != "" || c.FormAction != "")
}

type loginResponse struct {
	Login struct {
		Name         string   `json:"name"`
		Flow         flowView `json:"flow"`
		ErrorMessage string   `json:"errorMessage"`
	} `json:"login"`
	AuthorizationURI string      `json:"authorizationUri"`
	Completion       *Completion `json:"completion"`
}

var skippableSteps = []string{"FLOW_STEP_ENROLL", "FLOW_STEP_NEW_PASSWORD"}

func (in *Instance) DriveLogin(ctx context.Context, client *http.Client, project, loginID, email string) (*Completion, []string, error) {
	name := "logins/" + loginID
	since := time.Now().Add(-2 * time.Second)
	var steps []string
	var cur loginResponse
	if err := Call(ctx, client, in.PublicURL, "emailauthn.hosted.v1.LoginService/GetLogin", map[string]any{"name": name}, &cur); err != nil {
		return nil, steps, err
	}
	advance := func(input map[string]any) error {
		var next loginResponse
		if err := Call(ctx, client, in.PublicURL, "emailauthn.hosted.v1.LoginService/AdvanceLogin", map[string]any{"name": name, "input": input}, &next); err != nil {
			return err
		}
		cur = next
		return nil
	}
	for range 10 {
		f := cur.Login.Flow
		if f.State == "FLOW_STATE_COMPLETED" {
			if cur.Completion.usable() {
				return cur.Completion, steps, nil
			}
			if cur.AuthorizationURI != "" {
				return &Completion{RedirectURI: cur.AuthorizationURI}, steps, nil
			}
			var cont struct {
				Completion *Completion `json:"completion"`
			}
			steps = append(steps, "continue")
			if err := Call(ctx, client, in.PublicURL, "emailauthn.hosted.v1.LoginService/ContinueLogin", map[string]any{"name": name}, &cont); err != nil {
				return nil, steps, err
			}
			if !cont.Completion.usable() {
				return nil, steps, errors.New("ContinueLogin answered without a completion")
			}
			return cont.Completion, steps, nil
		}
		if f.State != "FLOW_STATE_ACTIVE" {
			return nil, steps, fmt.Errorf("the login's flow is %s (%s)", f.State, cur.Login.ErrorMessage)
		}
		var err error
		switch {
		case f.Step == "FLOW_STEP_IDENTIFY":
			steps = append(steps, "identify")
			err = advance(map[string]any{"identify": map[string]any{"email": email}})
		case f.Step == "FLOW_STEP_FIRST_FACTOR" && f.EmailChallenge == nil:
			steps = append(steps, "send_email")
			err = advance(map[string]any{"sendEmail": map[string]any{}})
		case f.Step == "FLOW_STEP_FIRST_FACTOR":
			var code string
			code, err = in.EmailCode(ctx, project, email, since)
			if err == nil {
				steps = append(steps, "email_code")
				err = advance(map[string]any{"emailCode": code})
			}
		case slices.Contains(skippableSteps, f.Step) && f.Skippable:
			steps = append(steps, "skip "+f.Step)
			err = advance(map[string]any{"skip": map[string]any{}})
		default:
			return nil, steps, fmt.Errorf("the harness cannot pass the hosted step %s (factors %v)", f.Step, f.Factors)
		}
		if err != nil {
			return nil, steps, err
		}
	}
	return nil, steps, errors.New("the login did not complete in ten steps")
}

func (in *Instance) ConfirmLogout(ctx context.Context, client *http.Client, logoutID string) (string, error) {
	name := "logouts/" + logoutID
	if err := Call(ctx, client, in.PublicURL, "emailauthn.hosted.v1.LoginService/GetLogout", map[string]any{"name": name}, nil); err != nil {
		return "", err
	}
	var out struct {
		RedirectURI string `json:"redirectUri"`
	}
	if err := Call(ctx, client, in.PublicURL, "emailauthn.hosted.v1.LoginService/ConfirmLogout", map[string]any{"name": name, "confirm": true}, &out); err != nil {
		return "", err
	}
	return out.RedirectURI, nil
}

func Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
