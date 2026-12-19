package oidc

import (
	"net/http"
	"net/url"
	"strings"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/redirect"
)

const (
	modeQuery    = "query"
	modeFormPost = "form_post"
)

type Completion struct {
	RedirectURI  string
	FormAction   string
	FormFields   []FormField
	ErrorMessage string
}

type FormField struct {
	Name  string
	Value string
}

type authorizationResponse struct {
	redirectURI string
	mode        string
	fields      []field
}

func success(redirectURI, mode, code, state, issuer string) authorizationResponse {
	return authorizationResponse{redirectURI: redirectURI, mode: mode, fields: nonEmpty(
		field{Name: "code", Value: code},
		field{Name: "state", Value: state},
		field{Name: "iss", Value: issuer},
	)}
}

func reasonText(reason emailauthnv1.ErrorReason) string {
	if reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		return ""
	}
	return apierr.ReasonString(reason)
}

func failure(redirectURI, mode, code, description string, reason emailauthnv1.ErrorReason, state, issuer string) authorizationResponse {
	return authorizationResponse{redirectURI: redirectURI, mode: mode, fields: nonEmpty(
		field{Name: "error", Value: code},
		field{Name: "error_description", Value: description},
		field{Name: "error_reason", Value: reasonText(reason)},
		field{Name: "state", Value: state},
		field{Name: "iss", Value: issuer},
	)}
}

func nonEmpty(fields ...field) []field {
	out := fields[:0]
	for _, f := range fields {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

func (a authorizationResponse) completion() (Completion, error) {
	if a.mode == modeFormPost {
		fields := make([]FormField, len(a.fields))
		for i, f := range a.fields {
			fields[i] = FormField(f)
		}
		return Completion{FormAction: a.redirectURI, FormFields: fields}, nil
	}
	values := url.Values{}
	for _, f := range a.fields {
		values.Set(f.Name, f.Value)
	}
	target, err := redirect.WithQuery(a.redirectURI, values)
	if err != nil {
		return Completion{}, err
	}
	return Completion{RedirectURI: target}, nil
}

func (p *Provider) respond(w http.ResponseWriter, r *http.Request, a authorizationResponse, uiLocales string) {
	c, err := a.completion()
	if err != nil {
		p.Logger.ErrorContext(r.Context(), "build authorization response failed",
			"error", err,
		)
		http.Error(w, "the redirect URI is not valid", http.StatusBadRequest)
		return
	}
	if c.FormAction != "" {
		p.formPostPage(w, r, uiLocales, c.FormAction, a.fields)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, c.RedirectURI, http.StatusFound)
}

func safeLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "http"))
}
