package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type world struct {
	path     string
	mu       sync.Mutex
	Cookies  map[string]string   `json:"cookies"`
	Projects map[string]*project `json:"projects"`
}

type project struct {
	Name      string `json:"name"`
	Issuer    string `json:"issuer"`
	SecretKey string `json:"secretKey"`
}

func loadWorld(path string) (*world, error) {
	w := &world{path: path, Cookies: map[string]string{}, Projects: map[string]*project{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return w, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, w); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if w.Cookies == nil {
		w.Cookies = map[string]string{}
	}
	if w.Projects == nil {
		w.Projects = map[string]*project{}
	}
	return w, nil
}

func (w *world) save(cookies map[string]string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if cookies != nil {
		w.Cookies = cookies
	}
	raw, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(w.path, raw, 0o600)
}

const adminsVariable = "EMAILAUTHN_ADMINS="

func instanceAdmin(root string) (string, error) {
	path := filepath.Join(root, "dev.env")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(raw)) {
		admins, found := strings.CutPrefix(strings.TrimSpace(line), adminsVariable)
		if !found {
			continue
		}
		if admin, _, _ := strings.Cut(admins, ","); strings.TrimSpace(admin) != "" {
			return strings.TrimSpace(admin), nil
		}
	}
	return "", fmt.Errorf("%s names no %s address, the instance admin who creates the eval projects", path, strings.TrimSuffix(adminsVariable, "="))
}

func ensureWorld(ctx context.Context, l *slog.Logger, a *api, w *world, admin, backendLog string, langs []language) error {
	var got struct {
		Account struct {
			InstanceAdmin bool `json:"instanceAdmin"`
		} `json:"account"`
	}
	if err := a.dashboard(ctx, "AccountService/GetAccount", map[string]any{}, &got); err != nil || !got.Account.InstanceAdmin {
		l.InfoContext(ctx, "signing the instance admin in to the dashboard",
			"account", admin,
		)
		if err := signIn(ctx, a, backendLog, admin); err != nil {
			return err
		}
	}
	for _, lang := range langs {
		p := w.Projects[lang.name]
		if p != nil && projectWorks(ctx, a, p) {
			if err := liftLimits(ctx, a, p.Name); err != nil {
				return fmt.Errorf("%s: %w", lang.name, err)
			}
			continue
		}
		l.InfoContext(ctx, "creating the eval project",
			"language", lang.name,
		)
		p, err := createProject(ctx, a, lang)
		if err != nil {
			return fmt.Errorf("%s: %w", lang.name, err)
		}
		w.mu.Lock()
		w.Projects[lang.name] = p
		w.mu.Unlock()
		if err := w.save(nil); err != nil {
			return err
		}
	}
	return nil
}

func projectWorks(ctx context.Context, a *api, p *project) bool {
	if a.admin(ctx, "ProjectService/GetProject", map[string]any{"name": p.Name}, nil) != nil {
		return false
	}
	return a.product(ctx, p.SecretKey, "UserService/ListUsers", map[string]any{"pageSize": 1}, nil) == nil
}

func createProject(ctx context.Context, a *api, lang language) (*project, error) {
	var created struct {
		Project struct {
			Name   string `json:"name"`
			Issuer string `json:"issuer"`
		} `json:"project"`
	}
	if err := a.dashboard(ctx, "ProjectService/CreateProject", map[string]any{
		"project": map[string]any{"displayName": "Skill eval " + lang.title},
	}, &created); err != nil {
		return nil, err
	}
	if err := liftLimits(ctx, a, created.Project.Name); err != nil {
		return nil, err
	}
	var key struct {
		APIKey struct {
			Secret string `json:"secret"`
		} `json:"apiKey"`
	}
	if err := a.admin(ctx, "ApiKeyService/CreateApiKey", map[string]any{
		"parent": created.Project.Name,
		"apiKey": map[string]any{"displayName": "skill eval", "kind": "API_KEY_KIND_SECRET"},
	}, &key); err != nil {
		return nil, err
	}
	return &project{
		Name:      created.Project.Name,
		Issuer:    created.Project.Issuer,
		SecretKey: key.APIKey.Secret,
	}, nil
}

func liftSystemLimits(ctx context.Context, root string) error {
	cmd := exec.CommandContext(ctx, "just", "lift-system-limits")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("just lift-system-limits: %w: %s", err, out)
	}
	return nil
}

const lifted = 10000

func liftLimits(ctx context.Context, a *api, project string) error {
	name := project + "/abuseRules"
	var got struct {
		AbuseRules struct {
			ChallengesPerEmailPerHour int `json:"challengesPerEmailPerHour"`
			ChallengesPerIPPerHour    int `json:"challengesPerIpPerHour"`
			FailedSignInsPerIPPerHour int `json:"failedSignInsPerIpPerHour"`
		} `json:"abuseRules"`
	}
	if err := a.admin(ctx, "AbuseRulesService/GetAbuseRules", map[string]any{"name": name}, &got); err != nil {
		return err
	}
	r := got.AbuseRules
	if r.ChallengesPerEmailPerHour == lifted && r.ChallengesPerIPPerHour == lifted && r.FailedSignInsPerIPPerHour == lifted {
		return nil
	}
	return a.admin(ctx, "AbuseRulesService/UpdateAbuseRules", map[string]any{
		"abuseRules": map[string]any{
			"name":                      name,
			"challengesPerEmailPerHour": lifted,
			"challengesPerIpPerHour":    lifted,
			"failedSignInsPerIpPerHour": lifted,
		},
		"updateMask": "challengesPerEmailPerHour,challengesPerIpPerHour,failedSignInsPerIpPerHour",
	}, nil)
}

var loggedCode = regexp.MustCompile(`msg="local mode: email logged, not sent" to=(\S+) subject=(?:"(?:[^"\\]|\\.)*"|\S+) code=(\d+)`)

func signIn(ctx context.Context, a *api, backendLog, email string) error {
	offset, err := logSize(backendLog)
	if err != nil {
		return err
	}
	var started struct {
		SignIn struct {
			Name string `json:"name"`
			Flow struct {
				EmailChallenge *struct{} `json:"emailChallenge"`
			} `json:"flow"`
		} `json:"signIn"`
	}
	if err := a.dashboard(ctx, "SignInService/CreateSignIn", map[string]any{"intent": "FLOW_INTENT_SIGN_IN", "email": email, "locale": "en"}, &started); err != nil {
		return err
	}
	if started.SignIn.Flow.EmailChallenge == nil {
		if err := a.dashboard(ctx, "SignInService/AdvanceSignIn", map[string]any{"name": started.SignIn.Name, "input": map[string]any{"sendEmail": map[string]any{}}}, nil); err != nil {
			return err
		}
	}
	code, err := waitFor(ctx, 30*time.Second, func() (string, error) {
		return codeInLog(backendLog, email, offset)
	})
	if err != nil {
		return fmt.Errorf("the backend logged no sign-in code for %s in %s: %w", email, backendLog, err)
	}
	return a.dashboard(ctx, "SignInService/AdvanceSignIn", map[string]any{
		"name":  started.SignIn.Name,
		"input": map[string]any{"emailCode": code},
	}, nil)
}

func logSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func codeInLog(path, email string, offset int64) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if int64(len(raw)) < offset {
		offset = 0
	}
	var code string
	for _, match := range loggedCode.FindAllSubmatch(raw[offset:], -1) {
		if string(match[1]) == email {
			code = string(match[2])
		}
	}
	return code, nil
}

func capturedCode(ctx context.Context, a *api, p *project, email string) (string, error) {
	return waitFor(ctx, 20*time.Second, func() (string, error) {
		var list struct {
			EmailMessages []struct {
				Name string `json:"name"`
			} `json:"emailMessages"`
		}
		if err := a.admin(ctx, "EmailMessageService/ListEmailMessages", map[string]any{
			"parent": p.Name, "toContains": email, "statuses": []string{"EMAIL_STATUS_CAPTURED"}, "pageSize": 5,
		}, &list); err != nil {
			return "", err
		}
		if len(list.EmailMessages) == 0 {
			return "", nil
		}
		var got struct {
			EmailMessage struct {
				Code string `json:"code"`
			} `json:"emailMessage"`
		}
		if err := a.admin(ctx, "EmailMessageService/GetEmailMessage", map[string]any{"name": list.EmailMessages[0].Name}, &got); err != nil {
			return "", err
		}
		return got.EmailMessage.Code, nil
	})
}

func waitFor(ctx context.Context, limit time.Duration, try func() (string, error)) (string, error) {
	deadline := time.Now().Add(limit)
	var last error
	for {
		value, err := try()
		if err == nil && value != "" {
			return value, nil
		}
		if err != nil {
			last = err
		}
		if time.Now().After(deadline) {
			if last == nil {
				last = errors.New("timed out")
			}
			return "", last
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
