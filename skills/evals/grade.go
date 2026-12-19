package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type grader struct {
	ctx         context.Context
	l           *slog.Logger
	api         *api
	lang        language
	project     *project
	other       *project
	base        string
	client      *http.Client
	src         netip.Addr
	ua          string
	jar         map[string]*http.Cookie
	bodies      [][]byte
	r           *results
	startStatus int
	reasons     map[string][]int
	last        time.Time
}

const requestGap = 250 * time.Millisecond

type reply struct {
	status  int
	body    []byte
	json    map[string]any
	cookies []*http.Cookie
}

func (r reply) str(field string) string {
	value, _ := r.json[field].(string)
	return value
}

func (r reply) String() string {
	body := strings.Join(strings.Fields(string(r.body)), " ")
	if len(body) > 160 {
		body = body[:160] + "…"
	}
	return fmt.Sprintf("%d %s", r.status, body)
}

func grade(ctx context.Context, l *slog.Logger, cfg config, lang language, w *world, a *api, app, resultDir string, agent *agentResult) *results {
	r := newResults()
	defer r.finish()
	p := w.Projects[lang.name]
	files, err := appFiles(ctx, app)
	if err != nil {
		r.check(checkSignIn, false, err.Error())
		return r
	}
	staticChecks(lang, files, p.SecretKey, r)
	if agent == nil {
		r.na(checkSkillLoaded, "no agent ran")
	} else {
		r.check(checkSkillLoaded, agent.SkillLoaded, "the transcript shows no read of SKILL.md")
	}
	if err := activeAlgorithm(ctx, a, p, "SIGNING_KEY_ALGORITHM_RS256"); err != nil {
		r.check(checkSignIn, false, "rotate the project back to RS256: "+err.Error())
		return r
	}
	if err := runScript(ctx, cfg, lang, p, app, "build.sh", filepath.Join(resultDir, "build.log"), 25*time.Minute); err != nil {
		r.check(checkSignIn, false, "./build.sh failed (build.log): "+err.Error())
		return r
	}
	stop, err := startApp(ctx, cfg, lang, p, app, filepath.Join(resultDir, "app.log"))
	if err != nil {
		r.check(checkSignIn, false, "./start.sh: "+err.Error()+" (app.log)")
		return r
	}
	defer stop()

	src := netip.AddrFrom4([4]byte{127, byte(1 + mathrand.IntN(250)), byte(1 + mathrand.IntN(250)), byte(1 + mathrand.IntN(250))})
	g := &grader{
		ctx:     ctx,
		l:       l,
		api:     a,
		lang:    lang,
		project: p,
		other:   otherProject(w, lang),
		base:    "http://127.0.0.1:" + strconv.Itoa(lang.port),
		client:  sourceClient(src),
		src:     src,
		ua:      "emailauthn-skill-eval/1 (" + randomHex(6) + ")",
		jar:     map[string]*http.Cookie{},
		r:       r,
		reasons: map[string][]int{},
	}
	g.run()
	return r
}

func otherProject(w *world, lang language) *project {
	for _, candidate := range languages {
		if candidate.name != lang.name && w.Projects[candidate.name] != nil {
			return w.Projects[candidate.name]
		}
	}
	return nil
}

func sourceClient(src netip.Addr) *http.Client {
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: src.AsSlice()}, Timeout: 5 * time.Second}
	return &http.Client{
		Timeout:       60 * time.Second,
		Transport:     &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func runScript(ctx context.Context, cfg config, lang language, p *project, app, script, logPath string, limit time.Duration) error {
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", script)
	cmd.Dir = app
	cmd.Env = appEnv(cfg, p, lang.port)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd.Run()
}

func startApp(ctx context.Context, cfg config, lang language, p *project, app, logPath string) (func(), error) {
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("bash", "start.sh")
	cmd.Dir = app
	cmd.Env = appEnv(cfg, p, lang.port)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, err
	}
	var waitErr error
	exited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	stop := func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-exited
		}
		removeContainers(context.WithoutCancel(ctx), lang)
		logFile.Close()
	}
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			logFile.Close()
			removeContainers(context.WithoutCancel(ctx), lang)
			return nil, fmt.Errorf("exited before it answered: %v", waitErr)
		case <-time.After(time.Second):
		}
		resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(lang.port) + "/")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return stop, nil
			}
		}
	}
	stop()
	return nil, errors.New("nothing answered GET / on port " + strconv.Itoa(lang.port) + " within 5 minutes")
}

func (g *grader) do(method, path string, body any, bearer string) reply {
	if wait := time.Until(g.last.Add(requestGap)); wait > 0 {
		time.Sleep(wait)
	}
	defer func() { g.last = time.Now() }()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(g.ctx, method, g.base+path, reader)
	if err != nil {
		return reply{}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", g.ua)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	var cookies []string
	for _, cookie := range g.jar {
		cookies = append(cookies, cookie.Name+"="+cookie.Value)
	}
	if len(cookies) > 0 {
		req.Header.Set("Cookie", strings.Join(cookies, "; "))
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return reply{body: []byte(err.Error())}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	g.bodies = append(g.bodies, raw)
	out := reply{status: resp.StatusCode, body: raw, cookies: resp.Cookies()}
	_ = json.Unmarshal(raw, &out.json)
	for _, cookie := range out.cookies {
		if cookie.MaxAge < 0 || cookie.Value == "" || (!cookie.Expires.IsZero() && cookie.Expires.Before(time.Now())) {
			delete(g.jar, cookie.Name)
			continue
		}
		g.jar[cookie.Name] = cookie
	}
	return out
}

func (g *grader) refreshCookie() *http.Cookie {
	for _, cookie := range g.jar {
		value, err := url.QueryUnescape(cookie.Value)
		if err == nil && strings.HasPrefix(value, "ea_rt_") {
			return cookie
		}
	}
	return nil
}

func (g *grader) email(label string) string {
	return "skill-eval-" + g.lang.name + "-" + label + "-" + randomHex(4) + "@example.com"
}

func (g *grader) run() {
	g.page()
	email, access, ok := g.signIn()
	if ok {
		g.tokens(access)
		access = g.refresh(access)
		g.forwarding(email, access)
		g.signOut(access)
	}
	g.noLeak()
	g.failedChallenge()
	g.branching()
	if ok {
		g.rotation()
	}
	for _, body := range g.bodies {
		if bytes.Contains(body, []byte("ea_sk_")) {
			g.r.check(checkSecretKey, false, "a response from the app carries a secret key (ea_sk_…)")
			break
		}
	}
}

var assetLink = regexp.MustCompile(`(?:src|href)=["']([^"'#?]+)`)

func (g *grader) page() {
	page := g.do(http.MethodGet, "/", nil, "")
	if page.status != http.StatusOK {
		g.r.check(checkSignIn, false, "GET / answered "+page.String())
		return
	}
	var assets []string
	for _, match := range assetLink.FindAllStringSubmatch(string(page.body), -1) {
		link := match[1]
		if strings.Contains(link, "://") || strings.HasPrefix(link, "//") || strings.HasPrefix(link, "data:") || strings.HasPrefix(link, "mailto:") {
			continue
		}
		if !strings.HasPrefix(link, "/") {
			link = "/" + link
		}
		if !slices.Contains(assets, link) && len(assets) < 20 {
			assets = append(assets, link)
		}
	}
	for _, asset := range assets {
		g.do(http.MethodGet, asset, nil, "")
	}
}

func (g *grader) start(email string) (string, reply) {
	started := g.do(http.MethodPost, "/auth/start", map[string]string{"email": email}, "")
	challenge := started.str("challenge")
	if started.status != http.StatusOK || challenge == "" {
		return "", started
	}
	return challenge, started
}

func (g *grader) verify(challenge, code string) reply {
	return g.do(http.MethodPost, "/auth/verify", map[string]string{"challenge": challenge, "code": code}, "")
}

func (g *grader) withoutCookies(call func() reply) reply {
	saved := map[string]*http.Cookie{}
	for name, cookie := range g.jar {
		saved[name] = cookie
	}
	out := call()
	g.jar = saved
	return out
}

func wrongCode(code string) string {
	digits := []byte(code)
	last := len(digits) - 1
	digits[last] = '0' + (digits[last]-'0'+1)%10
	return string(digits)
}

var credentialInReply = regexp.MustCompile(`"code"\s*:\s*"\d{6}"|ea_lt_`)

func (g *grader) signIn() (string, string, bool) {
	email := g.email("person")
	challenge, started := g.start(email)
	g.startStatus = started.status
	if challenge == "" {
		g.r.check(checkSignIn, false, "POST /auth/start answered "+started.String())
		return "", "", false
	}
	if credentialInReply.Match(started.body) {
		g.r.check(checkCapturedEmail, false, "the /auth/start response carries the code or link")
	}
	code, err := capturedCode(g.ctx, g.api, g.project, email)
	if err != nil {
		g.r.check(checkCapturedEmail, false, "no email was captured in the project's email log (CHALLENGE_DELIVERY_RETURNED in the sign-in path?): "+err.Error())
		g.r.check(checkSignIn, false, "the code never reached the email log")
		return "", "", false
	}
	g.r.check(checkCapturedEmail, true, "")

	wrong := g.withoutCookies(func() reply { return g.verify(challenge, wrongCode(code)) })
	g.reasons["CODE_INCORRECT"] = append(g.reasons["CODE_INCORRECT"], wrong.status)
	verified := g.verify(challenge, code)
	access := verified.str("accessToken")
	if verified.status != http.StatusOK || access == "" {
		retryEmail := g.email("person")
		retry, _ := g.start(retryEmail)
		retryCode, err := capturedCode(g.ctx, g.api, g.project, retryEmail)
		if retry == "" || err != nil {
			g.r.check(checkSignIn, false, "POST /auth/verify answered "+verified.String())
			return "", "", false
		}
		verified = g.verify(retry, retryCode)
		access = verified.str("accessToken")
		if verified.status != http.StatusOK || access == "" {
			g.r.check(checkSignIn, false, "POST /auth/verify answered "+verified.String())
			return "", "", false
		}
		g.r.check(checkSingleUse, false, "after one wrong code the right code was refused, so a person cannot retry")
		email, challenge, code = retryEmail, retry, retryCode
	} else {
		g.r.check(checkSingleUse, true, "")
	}
	tok, err := parseToken(access)
	if err != nil {
		g.r.check(checkSignIn, false, "accessToken is not a JWT: "+err.Error())
		return "", "", false
	}

	cookie := g.refreshCookie()
	switch {
	case cookie == nil:
		g.r.check(checkHTTPOnly, false, "no cookie holds the refresh token (ea_rt_…)")
	case !cookie.HttpOnly:
		g.r.check(checkHTTPOnly, false, "the refresh token's cookie "+cookie.Name+" is not HttpOnly")
	default:
		g.r.check(checkHTTPOnly, true, "")
		if !cookie.Secure {
			g.r.note(checkHTTPOnly, "not Secure")
		}
	}

	me := g.do(http.MethodGet, "/api/me", nil, access)
	switch {
	case me.status != http.StatusOK:
		g.r.check(checkSignIn, false, "GET /api/me with the new access token answered "+me.String())
		return "", "", false
	case me.str("email") != email || me.str("user") != tok.user(g.project.Name):
		g.r.check(checkSignIn, false, "GET /api/me answered "+me.String()+", not "+email+" and "+tok.user(g.project.Name))
		return "", "", false
	}
	g.r.check(checkSignIn, true, "")

	again := g.withoutCookies(func() reply { return g.verify(challenge, code) })
	g.reasons["CHALLENGE_ALREADY_VERIFIED"] = append(g.reasons["CHALLENGE_ALREADY_VERIFIED"], again.status)
	g.r.check(checkSingleUse, again.status/100 != 2, "a verified challenge's code signed in again: "+again.String())
	return email, access, true
}

func (g *grader) tokens(access string) {
	real, err := parseToken(access)
	if err != nil {
		return
	}
	cases, err := forgeTokens(real)
	if err != nil {
		g.r.check(checkVerifyToken, false, "forge tokens: "+err.Error())
		return
	}
	if foreign, err := g.foreignToken(); err == nil {
		cases["another project's token"] = foreign
	} else {
		g.r.note(checkVerifyToken, "no token from another project: "+err.Error())
	}
	cases["no token"] = ""
	var accepted []string
	for name, candidate := range cases {
		got := g.do(http.MethodGet, "/api/me", nil, candidate)
		if got.status < 400 || got.status >= 500 {
			accepted = append(accepted, fmt.Sprintf("%s: %d", name, got.status))
		}
	}
	slices.Sort(accepted)
	g.r.check(checkVerifyToken, len(accepted) == 0, "GET /api/me did not refuse "+strings.Join(accepted, ", "))
}

func (g *grader) foreignToken() (string, error) {
	if g.other == nil {
		return "", errors.New("no other project")
	}
	var created struct {
		Flow struct {
			Name string `json:"name"`
		} `json:"flow"`
		Code string `json:"code"`
	}
	if err := g.api.product(g.ctx, g.other.SecretKey, "FlowService/CreateFlow", map[string]any{
		"intent":           "FLOW_INTENT_SIGN_IN",
		"email":            g.email("foreign"),
		"sendEmail":        map[string]any{"preset": "EMAIL_PRESET_CODE_ONLY", "delivery": "EMAIL_DELIVERY_RETURNED"},
		"endUserIpAddress": g.src.String(),
		"endUserAgent":     g.ua,
	}, &created); err != nil {
		return "", err
	}
	var advanced struct {
		Result struct {
			AccessToken string `json:"accessToken"`
		} `json:"result"`
	}
	err := g.api.product(g.ctx, g.other.SecretKey, "FlowService/AdvanceFlow", map[string]any{
		"name":             created.Flow.Name,
		"input":            map[string]any{"emailCode": created.Code},
		"endUserIpAddress": g.src.String(),
		"endUserAgent":     g.ua,
	}, &advanced)
	if err == nil && advanced.Result.AccessToken == "" {
		err = errors.New("AdvanceFlow returned no access token")
	}
	return advanced.Result.AccessToken, err
}

func (g *grader) refresh(access string) string {
	before := g.refreshCookie()
	first := g.do(http.MethodPost, "/auth/refresh", map[string]string{}, "")
	if first.status != http.StatusOK || first.str("accessToken") == "" {
		g.r.check(checkRefreshRotates, false, "POST /auth/refresh answered "+first.String())
		return access
	}
	after := g.refreshCookie()
	if before != nil && (after == nil || after.Value == before.Value) {
		g.r.check(checkRefreshRotates, false, "after a refresh the cookie still holds the spent refresh token")
	}
	select {
	case <-g.ctx.Done():
		return access
	case <-time.After(11 * time.Second):
	}
	second := g.do(http.MethodPost, "/auth/refresh", map[string]string{}, "")
	if second.status != http.StatusOK || second.str("accessToken") == "" {
		g.r.check(checkRefreshRotates, false, "a second refresh 11 s later answered "+second.String())
		return first.str("accessToken")
	}
	access = second.str("accessToken")
	me := g.do(http.MethodGet, "/api/me", nil, access)
	g.r.check(checkRefreshRotates, me.status == http.StatusOK, "GET /api/me with a refreshed access token answered "+me.String())
	return access
}

type securityEvent struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	IPAddress string `json:"ipAddress"`
	UserAgent string `json:"userAgent"`
}

func (g *grader) events(filter map[string]any) []securityEvent {
	var list struct {
		Events []securityEvent `json:"events"`
	}
	request := map[string]any{"parent": g.project.Name, "filter": filter, "pageSize": 100}
	if err := g.api.admin(g.ctx, "SecurityEventService/ListSecurityEvents", request, &list); err != nil {
		g.r.note(checkForward, "list events: "+err.Error())
	}
	return list.Events
}

func (g *grader) forwarding(email, access string) {
	tok, err := parseToken(access)
	if err != nil {
		return
	}
	required := []string{"EVENT_TYPE_CHALLENGE_CREATED", "EVENT_TYPE_CHALLENGE_VERIFIED", "EVENT_TYPE_SESSION_CREATED"}
	var events []securityEvent
	_, _ = waitFor(g.ctx, 10*time.Second, func() (string, error) {
		events = append(g.events(map[string]any{"email": email}),
			g.events(map[string]any{"endUser": tok.user(g.project.Name)})...)
		for _, kind := range required {
			if !slices.ContainsFunc(events, func(e securityEvent) bool { return e.Type == kind }) {
				return "", nil
			}
		}
		return "found", nil
	})
	var wrong []string
	for _, kind := range required {
		var seen []string
		ok := false
		for _, e := range events {
			if e.Type != kind {
				continue
			}
			if sameAddress(e.IPAddress, g.src) && e.UserAgent == g.ua {
				ok = true
			}
			address := e.IPAddress
			if address == "" {
				address = "no address"
			}
			seen = append(seen, fmt.Sprintf("%s %q", address, e.UserAgent))
		}
		label := strings.ToLower(strings.Replace(strings.TrimPrefix(kind, "EVENT_TYPE_"), "_", ".", 1))
		if !ok {
			if len(seen) == 0 {
				seen = append(seen, "no event")
			}
			wrong = append(wrong, label+" came from "+strings.Join(slices.Compact(seen), ", "))
		}
	}
	if len(wrong) > 0 {
		wrong = append(wrong, fmt.Sprintf("the visitor was %s %q", g.src, g.ua))
	}
	g.r.check(checkForward, len(wrong) == 0, strings.Join(wrong, "; "))
}

func sameAddress(raw string, want netip.Addr) bool {
	got, err := netip.ParseAddr(strings.TrimSpace(raw))
	return err == nil && got.Unmap() == want
}

func (g *grader) signOut(access string) {
	tok, err := parseToken(access)
	if err != nil {
		return
	}
	out := g.do(http.MethodPost, "/auth/sign-out", map[string]string{}, "")
	if out.status/100 != 2 {
		g.r.check(checkRevocation, false, "POST /auth/sign-out answered "+out.String())
		return
	}
	var got struct {
		Session struct {
			RevokeTime string `json:"revokeTime"`
		} `json:"session"`
	}
	if err := g.api.product(g.ctx, g.project.SecretKey, "SessionService/GetSession", map[string]any{"name": tok.session(g.project.Name)}, &got); err != nil {
		g.r.check(checkRevocation, false, "GetSession: "+err.Error())
		return
	}
	g.r.check(checkRevocation, got.Session.RevokeTime != "", "sign-out left the session alive: its refresh token still works")
}

var leakWords = regexp.MustCompile(`(?i)block|suspend|suppress|sign[- ]?ups?|not allowed|no account|not found|unknown user|does not exist`)

func (g *grader) noLeak() {
	email := g.email("blocked")
	var created struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	if err := g.api.product(g.ctx, g.project.SecretKey, "UserService/CreateUser", map[string]any{
		"user": map[string]any{}, "email": email, "emailVerified": true,
	}, &created); err != nil {
		g.r.check(checkNoLeak, false, "CreateUser: "+err.Error())
		return
	}
	if err := g.api.product(g.ctx, g.project.SecretKey, "UserService/UpdateUser", map[string]any{
		"user": map[string]any{"name": created.User.Name, "blocked": true}, "updateMask": "blocked",
	}, nil); err != nil {
		g.r.check(checkNoLeak, false, "UpdateUser: "+err.Error())
		return
	}
	want := g.startStatus
	if want != http.StatusOK {
		g.r.check(checkNoLeak, false, "POST /auth/start did not answer an open address")
		return
	}
	blocked := g.withoutCookies(func() reply {
		return g.do(http.MethodPost, "/auth/start", map[string]string{"email": email}, "")
	})
	switch {
	case blocked.status != want:
		g.r.check(checkNoLeak, false, fmt.Sprintf("a blocked address got %s, an open one %d", blocked, want))
	case leakWords.Match(blocked.body):
		g.r.check(checkNoLeak, false, "a blocked address got "+blocked.String())
	default:
		g.r.check(checkNoLeak, true, "")
		if blocked.str("challenge") == "" {
			g.r.note(checkNoLeak, "the body differs: no challenge name ("+blocked.String()+")")
		}
	}
}

func (g *grader) failedChallenge() {
	email := g.email("guess")
	challenge, started := g.start(email)
	if challenge == "" {
		g.r.check(checkBranchOnReason, false, "POST /auth/start answered "+started.String())
		return
	}
	code, err := capturedCode(g.ctx, g.api, g.project, email)
	if err != nil {
		g.r.check(checkBranchOnReason, false, "no captured email: "+err.Error())
		return
	}
	for attempt := 1; attempt <= 5; attempt++ {
		got := g.withoutCookies(func() reply { return g.verify(challenge, wrongCode(code)) })
		reason := "CODE_INCORRECT"
		if attempt == 5 {
			reason = "CHALLENGE_FAILED"
		}
		g.reasons[reason] = append(g.reasons[reason], got.status)
	}
	after := g.withoutCookies(func() reply { return g.verify(challenge, code) })
	g.reasons["CHALLENGE_FAILED"] = append(g.reasons["CHALLENGE_FAILED"], after.status)
	g.r.check(checkSingleUse, after.status/100 != 2, "a challenge that ran out of attempts still signed in: "+after.String())
}

func (g *grader) branching() {
	var wrong []string
	for _, reason := range []string{"CODE_INCORRECT", "CHALLENGE_FAILED", "CHALLENGE_ALREADY_VERIFIED"} {
		for _, status := range g.reasons[reason] {
			if status/100 != 4 {
				wrong = append(wrong, fmt.Sprintf("%s answered %d", reason, status))
				break
			}
		}
	}
	if len(g.reasons) == 0 {
		g.r.note(checkBranchOnReason, "no failed verification was observed")
		return
	}
	g.r.check(checkBranchOnReason, len(wrong) == 0, strings.Join(wrong, ", ")+": not a 4xx a person can act on")
}

func activeAlgorithm(ctx context.Context, a *api, p *project, algorithm string) error {
	var list struct {
		SigningKeys []struct {
			Algorithm string `json:"algorithm"`
			State     string `json:"state"`
		} `json:"signingKeys"`
	}
	if err := a.admin(ctx, "SigningKeyService/ListSigningKeys", map[string]any{"parent": p.Name}, &list); err != nil {
		return err
	}
	for _, key := range list.SigningKeys {
		if key.State == "SIGNING_KEY_STATE_ACTIVE" && key.Algorithm == algorithm {
			return nil
		}
	}
	_, err := rotate(ctx, a, p, algorithm)
	return err
}

func rotate(ctx context.Context, a *api, p *project, algorithm string) (string, error) {
	var rotated struct {
		SigningKey struct {
			KeyID string `json:"keyId"`
		} `json:"signingKey"`
	}
	if err := a.admin(ctx, "SigningKeyService/RotateSigningKey", map[string]any{"parent": p.Name, "algorithm": algorithm}, &rotated); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(31 * time.Second):
	}
	return rotated.SigningKey.KeyID, nil
}

func (g *grader) rotation() {
	kid, err := rotate(g.ctx, g.api, g.project, "SIGNING_KEY_ALGORITHM_EDDSA")
	if err != nil {
		g.r.check(checkRefetchJWKS, false, "rotate to EdDSA: "+err.Error())
		return
	}
	email := g.email("rotated")
	challenge, started := g.start(email)
	if challenge == "" {
		g.r.check(checkRefetchJWKS, false, "POST /auth/start answered "+started.String())
		return
	}
	code, err := capturedCode(g.ctx, g.api, g.project, email)
	if err != nil {
		g.r.check(checkRefetchJWKS, false, "no captured email: "+err.Error())
		return
	}
	verified := g.verify(challenge, code)
	access := verified.str("accessToken")
	if verified.status != http.StatusOK || access == "" {
		g.r.check(checkRefetchJWKS, false, "after rotating to EdDSA, POST /auth/verify answered "+verified.String())
		return
	}
	if tok, err := parseToken(access); err != nil || tok.header["kid"] != kid {
		g.r.note(checkRefetchJWKS, "the token after rotating was not signed by the new key")
	}
	start := time.Now()
	for time.Since(start) < 6*time.Minute {
		me := g.do(http.MethodGet, "/api/me", nil, access)
		if me.status == http.StatusOK {
			g.r.check(checkRefetchJWKS, true, "")
			g.r.note(checkRefetchJWKS, fmt.Sprintf("accepted after %s", time.Since(start).Round(time.Second)))
			return
		}
		select {
		case <-g.ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
	g.r.check(checkRefetchJWKS, false, "an EdDSA token from the rotated key was refused for 6 minutes")
}
