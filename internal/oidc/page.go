package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
)

const submitScript = "document.forms[0].submit();"

var submitScriptHash = func() string {
	sum := sha256.Sum256([]byte(submitScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

var pages = template.Must(template.New("layout").Parse(`{{define "head"}}<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;background:#f6f7f9;color:#1f2329}
main{max-width:28rem;margin:1.5rem;padding:2rem;background:#fff;border:1px solid #e3e5e8;border-radius:12px}
h1{font-size:1.25rem;margin:0 0 .75rem}
p{line-height:1.5;margin:.5rem 0}
code{font-size:.8rem;color:#5c636b}
a,button{color:#1f5fd6}
button{font:inherit;padding:.5rem 1rem;border-radius:6px;border:1px solid #1f5fd6;background:#fff;cursor:pointer}
@media (prefers-color-scheme:dark){body{background:#16181b;color:#e7e9ec}main{background:#1f2227;border-color:#33373d}code{color:#a3a9b0}a,button{color:#8ab4ff}button{background:#1f2227;border-color:#8ab4ff}}
</style>
</head>
<body>
<main>{{end}}
{{define "foot"}}</main>
</body>
</html>{{end}}
{{define "error"}}{{template "head" .}}
{{if .Product}}<p><strong>{{.Product}}</strong></p>{{end}}
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
<p><code>{{.Reason}}</code></p>
{{if .Support}}<p><a href="{{.Support}}">{{.Help}}</a></p>{{end}}
{{template "foot" .}}{{end}}
{{define "signed-out"}}{{template "head" .}}
{{if .Product}}<p><strong>{{.Product}}</strong></p>{{end}}
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
{{template "foot" .}}{{end}}
{{define "form-post"}}{{template "head" .}}
<form method="post" action="{{.Action}}">
{{range .Fields}}<input type="hidden" name="{{.Name}}" value="{{.Value}}">
{{end}}<noscript><p>{{.Message}}</p><p><button type="submit">{{.Title}}</button></p></noscript>
</form>
<script>` + submitScript + `</script>
{{template "foot" .}}{{end}}`))

type field struct {
	Name  string
	Value string
}

type pageData struct {
	Lang    string
	Title   string
	Product string
	Message string
	Reason  string
	Support template.URL
	Help    string
	Action  template.URL
	Fields  []field
}

func (p *Provider) pageTexts(r *http.Request, uiLocales string) (string, texts) {
	locale := p.locale(r, uiLocales)
	return locale, textsFor(locale)
}

func (p *Provider) render(w http.ResponseWriter, status int, name, script, locale string, data pageData) {
	data.Lang = locale
	csp := "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'"
	if script != "" {
		csp += "; script-src " + script
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_ = pages.ExecuteTemplate(w, name, data)
}

func (p *Provider) branded(ctx context.Context, project *sqlc.Project) (string, template.URL) {
	if project == nil {
		return "", ""
	}
	config, err := p.Identities.ProjectConfig(ctx, *project)
	if err != nil {
		p.Logger.ErrorContext(ctx, "load project config for an OpenID Connect page failed",
			"error", err,
		)
		return "", ""
	}
	support := config.GetLinks().GetSupportUri()
	if !safeLink(support) {
		support = ""
	}
	return config.GetProductName(), template.URL(support)
}

func (p *Provider) errorPage(w http.ResponseWriter, r *http.Request, project *sqlc.Project, uiLocales string, reason emailauthnv1.ErrorReason, message text, parameter string) {
	p.failurePage(w, r, project, uiLocales, textSignInFailed, reason, message, parameter)
}

func (p *Provider) logoutErrorPage(w http.ResponseWriter, r *http.Request, project *sqlc.Project, uiLocales string, reason emailauthnv1.ErrorReason, message text, parameter string) {
	p.failurePage(w, r, project, uiLocales, textSignOutFailed, reason, message, parameter)
}

func (p *Provider) failurePage(w http.ResponseWriter, r *http.Request, project *sqlc.Project, uiLocales string, title text, reason emailauthnv1.ErrorReason, message text, parameter string) {
	product, support := p.branded(r.Context(), project)
	locale, t := p.pageTexts(r, uiLocales)
	p.render(w, http.StatusBadRequest, "error", "", locale, pageData{
		Title:   t[title],
		Product: product,
		Message: t.fill(message, "parameter", parameter),
		Reason:  apierr.ReasonString(reason),
		Support: support,
		Help:    t[textHelp],
	})
}

func (p *Provider) signedOutPage(w http.ResponseWriter, r *http.Request, project sqlc.Project, uiLocales string) {
	product, _ := p.branded(r.Context(), &project)
	locale, t := p.pageTexts(r, uiLocales)
	p.render(w, http.StatusOK, "signed-out", "", locale, pageData{Title: t[textSignedOut], Product: product, Message: t[textCloseWindow]})
}

func (p *Provider) formPostPage(w http.ResponseWriter, r *http.Request, uiLocales, action string, fields []field) {
	locale, t := p.pageTexts(r, uiLocales)
	p.render(w, http.StatusOK, "form-post", submitScriptHash, locale, pageData{Title: t[textContinue], Message: t[textContinueNote], Action: template.URL(action), Fields: fields})
}
