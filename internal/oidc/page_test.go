package oidc

import (
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
)

func pageProvider(t *testing.T) (*Provider, *emailtmpl.Renderer) {
	t.Helper()
	renderer, err := emailtmpl.New()
	if err != nil {
		t.Fatal(err)
	}
	return &Provider{Identities: identity.New(identity.Options{Renderer: renderer})}, renderer
}

func TestServerPagesSpeakTheChosenLocale(t *testing.T) {
	p, _ := pageProvider(t)
	signIn := func(w http.ResponseWriter, r *http.Request, uiLocales string) {
		p.errorPage(w, r, nil, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CLIENT_UNKNOWN, textClientUnknown, "")
	}
	repeated := func(w http.ResponseWriter, r *http.Request, uiLocales string) {
		p.errorPage(w, r, nil, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, textSignInRepeated, "client_id")
	}
	signOut := func(w http.ResponseWriter, r *http.Request, uiLocales string) {
		p.logoutErrorPage(w, r, nil, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_POST_LOGOUT_URI_MISMATCH, textPostLogoutMismatch, "")
	}
	formPost := func(w http.ResponseWriter, r *http.Request, uiLocales string) {
		p.formPostPage(w, r, uiLocales, "https://app.example.com/callback", []field{{Name: "code", Value: "ea_ac_1"}})
	}
	for name, tc := range map[string]struct {
		page           func(http.ResponseWriter, *http.Request, string)
		uiLocales      string
		acceptLanguage string
		status         int
		lang           string
		title          string
		want           []string
	}{
		"an error page in the ui_locales language": {
			page: signIn, uiLocales: "de", status: http.StatusBadRequest, lang: "de", title: "Dieser Anmeldelink funktioniert nicht",
			want: []string{"<h1>Dieser Anmeldelink funktioniert nicht</h1>", "ist nicht registriert", "<code>OIDC_CLIENT_UNKNOWN</code>"},
		},
		"a region of a supported language": {
			page: signIn, uiLocales: "fr-CA", status: http.StatusBadRequest, lang: "fr", title: "Ce lien de connexion ne fonctionne pas",
			want: []string{"n'est pas enregistrée"},
		},
		"the first supported tag of several": {
			page: signIn, uiLocales: "xx-YY nl ja", status: http.StatusBadRequest, lang: "nl", title: "Deze inloglink werkt niet",
		},
		"Accept-Language without ui_locales": {
			page: signIn, acceptLanguage: "ja;q=0.9, en;q=0.5", status: http.StatusBadRequest, lang: "ja", title: "このログイン用リンクは機能しません",
		},
		"ui_locales before Accept-Language": {
			page: signIn, uiLocales: "it", acceptLanguage: "fr", status: http.StatusBadRequest, lang: "it", title: "Questo link di accesso non funziona",
		},
		"unsupported ui_locales falls to Accept-Language": {
			page: signIn, uiLocales: "xx", acceptLanguage: "pt", status: http.StatusBadRequest, lang: "pt-BR", title: "Este link de login não funciona",
		},
		"nothing supported falls back to English": {
			page: signIn, uiLocales: "xx", acceptLanguage: "yy, *;q=0.1", status: http.StatusBadRequest, lang: "en", title: "This sign-in link does not work",
			want: []string{"The application that sent you here is not registered"},
		},
		"nothing asked is English": {
			page: signIn, status: http.StatusBadRequest, lang: "en", title: "This sign-in link does not work",
		},
		"a message names its parameter": {
			page: repeated, uiLocales: "es", status: http.StatusBadRequest, lang: "es", title: "Este enlace de inicio de sesión no funciona",
			want: []string{"<p>client_id está repetido en la solicitud de inicio de sesión.</p>", "<code>INVALID_ARGUMENT</code>"},
		},
		"a sign-out error page": {
			page: signOut, uiLocales: "nl", status: http.StatusBadRequest, lang: "nl", title: "Deze uitloglink werkt niet",
			want: []string{"niet voor uitloggen is geregistreerd", "<code>OIDC_POST_LOGOUT_URI_MISMATCH</code>"},
		},
		"a form post page": {
			page: formPost, uiLocales: "pt-BR", status: http.StatusOK, lang: "pt-BR", title: "Continuar",
			want: []string{
				`<form method="post" action="https://app.example.com/callback">`,
				`<input type="hidden" name="code" value="ea_ac_1">`,
				`<noscript><p>Para voltar ao aplicativo, selecione Continuar.</p><p><button type="submit">Continuar</button></p></noscript>`,
			},
		},
		"a form post page falls back to English": {
			page: formPost, uiLocales: "xx", status: http.StatusOK, lang: "en", title: "Continue",
			want: []string{`<noscript><p>To go back to the application, select Continue.</p><p><button type="submit">Continue</button></p></noscript>`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.acceptLanguage != "" {
				r.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			w := httptest.NewRecorder()
			tc.page(w, r, tc.uiLocales)
			body := html.UnescapeString(w.Body.String())
			if w.Code != tc.status {
				t.Errorf("status %d, want %d", w.Code, tc.status)
			}
			for _, want := range append([]string{`<html lang="` + tc.lang + `">`, "<title>" + tc.title + "</title>"}, tc.want...) {
				if !strings.Contains(body, want) {
					t.Errorf("the page lacks %q:\n%s", want, body)
				}
			}
		})
	}
}

var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

func TestLocaleTextsAreComplete(t *testing.T) {
	_, renderer := pageProvider(t)
	if got := slices.Sorted(maps.Keys(localeTexts)); !slices.Equal(got, renderer.Locales()) {
		t.Fatalf("the pages are written in %v, the emails in %v", got, renderer.Locales())
	}
	english := localeTexts[emailtmpl.DefaultLocale]
	for locale, texts := range localeTexts {
		for key, value := range texts {
			if strings.TrimSpace(value) == "" {
				t.Errorf("%s: text %d is missing", locale, key)
			}
			if got, want := placeholder.FindAllString(value, -1), placeholder.FindAllString(english[key], -1); !slices.Equal(got, want) {
				t.Errorf("%s: text %d fills %v, English fills %v", locale, key, got, want)
			}
			if strings.Contains(strings.ToLower(value), "emailauthn") {
				t.Errorf("%s: text %d names the vendor: %q", locale, key, value)
			}
		}
	}
	if got := textsFor("xx"); got != english {
		t.Error("a locale with no texts did not fall back to English")
	}
}
