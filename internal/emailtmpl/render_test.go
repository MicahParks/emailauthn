package emailtmpl

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	commentPattern     = regexp.MustCompile(`(?s)<!--.*?-->`)
	stylePattern       = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	tagPattern         = regexp.MustCompile(`<(/)?([a-zA-Z][a-zA-Z0-9:-]*)((?:\s+[^\s=/>]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'>]+))?)*)\s*(/)?>`)
	attributePattern   = regexp.MustCompile(`([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?`)
	placeholderPattern = regexp.MustCompile(`\{[a-zA-Z_]+\}|\{\{|\}\}|<no value>`)
)

var voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

type document struct {
	counts     map[string]int
	attributes map[string]map[string]string
	text       string
	values     []string
	title      string
}

func parseDocument(t *testing.T, raw string) document {
	t.Helper()
	if !strings.HasPrefix(raw, "<!DOCTYPE html>") {
		t.Fatal("the HTML does not open with <!DOCTYPE html>")
	}
	body := stylePattern.ReplaceAllString(commentPattern.ReplaceAllString(strings.TrimPrefix(raw, "<!DOCTYPE html>"), ""), "<style></style>")
	doc := document{counts: map[string]int{}, attributes: map[string]map[string]string{}}
	var stack []string
	var text strings.Builder
	last := 0
	inTitle := false
	for _, m := range tagPattern.FindAllStringSubmatchIndex(body, -1) {
		between := body[last:m[0]]
		last = m[1]
		if strings.Contains(between, "<") || strings.Contains(between, ">") {
			t.Fatalf("markup that is not a well-formed tag: %q", abbreviate(between))
		}
		text.WriteString(between + " ")
		if inTitle {
			doc.title += html.UnescapeString(between)
		}
		closing, name, attrs, selfClosing := m[2] >= 0, strings.ToLower(body[m[4]:m[5]]), body[m[6]:m[7]], m[8] >= 0
		switch {
		case closing:
			if len(stack) == 0 || stack[len(stack)-1] != name {
				t.Fatalf("</%s> closes %v", name, stack)
			}
			stack = stack[:len(stack)-1]
			inTitle = inTitle && name != "title"
			continue
		case voidElements[name] || selfClosing:
		default:
			stack = append(stack, name)
		}
		doc.counts[name]++
		inTitle = name == "title"
		seen := map[string]string{}
		for _, a := range attributePattern.FindAllStringSubmatch(attrs, -1) {
			key := strings.ToLower(a[1])
			if _, dup := seen[key]; dup {
				t.Fatalf("<%s> repeats the attribute %s", name, key)
			}
			seen[key] = html.UnescapeString(a[2] + a[3] + a[4])
			switch key {
			case "href", "src", "alt", "title", "aria-label":
				doc.values = append(doc.values, seen[key])
			}
		}
		if _, ok := doc.attributes[name]; !ok {
			doc.attributes[name] = seen
		}
	}
	if rest := body[last:]; strings.ContainsAny(rest, "<>") {
		t.Fatalf("markup after the last tag: %q", abbreviate(rest))
	}
	if len(stack) != 0 {
		t.Fatalf("elements left open: %v", stack)
	}
	doc.text = strings.Join(strings.Fields(html.UnescapeString(text.String())), " ")
	return doc
}

func abbreviate(s string) string {
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

func oneSpaced(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestEveryTemplateEveryLocale(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"de", "en", "es", "fr", "it", "ja", "nl", "pt-BR"}; !slices.Equal(r.Locales(), want) {
		t.Fatalf("locales = %v, want %v", r.Locales(), want)
	}
	const code, link, product = "493817", "https://app.example.com/auth/callback?token=ea_lt_abc&state=xyz", "Acme & Co"
	brandings := map[string]Branding{
		"branded": {
			ProductName: product,
			BrandColor:  "#4f46e5",
			Logo:        Logo{URL: "https://auth.example.com/api/assets/logo/p/light?v=1", Width: 400, Height: 96},
			LogoDarkURL: "https://auth.example.com/api/assets/logo/p/dark?v=1",
			LogoLinkURL: "https://www.example.com",
			FooterText:  "Acme Inc, 1 Main St",
		},
		"unbranded": {ProductName: product, BrandColor: "#4f46e5"},
	}
	for _, locale := range r.Locales() {
		for _, purpose := range Purposes {
			for _, preset := range []Preset{CodeAndLink, CodeOnly, LinkOnly} {
				for look, branding := range brandings {
					t.Run(fmt.Sprintf("%s/%s/%s/%s", locale, purpose, preset, look), func(t *testing.T) {
						c := r.DefaultCopy(locale, purpose)
						out, err := r.Render(Message{Preset: preset, Locale: locale, Copy: c, Branding: branding, Code: code, Link: link, Minutes: 15})
						if err != nil {
							t.Fatal(err)
						}
						fill := strings.NewReplacer("{product}", product, "{minutes}", "15", "{code}", code)
						shown := preset
						if fixed, ok := fixedPresets[purpose]; ok {
							shown = fixed
						}
						hasCode, hasLink := shown != LinkOnly, shown != CodeOnly
						body, linkCaption := c.Body, c.LinkCaption
						if shown == LinkOnly {
							body, linkCaption = c.LinkBody, c.LinkFallback
						}

						doc := parseDocument(t, out.HTML)
						for element, want := range map[string]int{"html": 1, "head": 1, "body": 1, "title": 1} {
							if doc.counts[element] != want {
								t.Errorf("%d <%s> elements, want %d", doc.counts[element], element, want)
							}
						}
						if got := doc.attributes["html"]["lang"]; got != locale {
							t.Errorf(`<html lang="%s">, want %s`, got, locale)
						}
						if got := doc.attributes["meta"]["charset"]; !strings.EqualFold(got, "utf-8") {
							t.Errorf("the first <meta> is charset=%q, want utf-8", got)
						}
						if oneSpaced(doc.title) != out.Subject {
							t.Errorf("<title> %q is not the subject %q", doc.title, out.Subject)
						}

						wantSubject := oneSpaced(fill.Replace(c.Subject))
						if !hasCode {
							wantSubject = oneSpaced(strings.NewReplacer("{product}", product, "{minutes}", "15", "{code}", "").Replace(c.Subject))
						}
						if out.Subject != wantSubject {
							t.Errorf("subject = %q, want %q", out.Subject, wantSubject)
						}
						for part, s := range map[string]string{"subject": out.Subject, "html text": doc.text, "text": out.Text, "html": stylePattern.ReplaceAllString(out.HTML, "")} {
							if found := placeholderPattern.FindString(s); found != "" {
								t.Errorf("%s has an unreplaced %q", part, found)
							}
						}

						want := []string{fill.Replace(c.Heading), fill.Replace(body), fill.Replace(c.ExpiryNote), fill.Replace(c.SafetyNote)}
						if branding.FooterText != "" {
							want = append(want, branding.FooterText)
						}
						if hasCode {
							want = append(want, fill.Replace(c.CodeCaption), code)
						}
						if hasLink {
							want = append(want, fill.Replace(linkCaption))
						}
						for _, s := range want {
							if !strings.Contains(doc.text, oneSpaced(s)) {
								t.Errorf("the HTML does not show %q", s)
							}
							if !strings.Contains(oneSpaced(out.Text), oneSpaced(s)) {
								t.Errorf("the text part does not say %q", s)
							}
						}
						if !strings.Contains(doc.text, oneSpaced(fill.Replace(c.Preheader))) {
							t.Errorf("the HTML has no preheader %q", fill.Replace(c.Preheader))
						}
						if got := slices.Contains(doc.values, link); got != hasLink {
							t.Errorf("the HTML links the magic link = %v, want %v", got, hasLink)
						}
						if got := strings.Contains(out.Text, link); got != hasLink {
							t.Errorf("the text part carries the magic link = %v, want %v", got, hasLink)
						}
						if !hasCode && (strings.Contains(doc.text, code) || strings.Contains(out.Text, code)) {
							t.Error("a link-only email shows the code")
						}

						if strings.TrimSpace(out.Text) == "" || !strings.HasSuffix(out.Text, "\n") || strings.Contains(out.Text, "\n\n\n") {
							t.Errorf("the text part is empty or badly spaced:\n%s", out.Text)
						}
						if tag := regexp.MustCompile(`<[a-zA-Z/!]`).FindString(out.Text); tag != "" {
							t.Errorf("the text part carries markup %q", tag)
						}
						if strings.Contains(out.Text, "&amp;") || strings.Contains(out.Text, "&#") {
							t.Error("the text part carries HTML entities")
						}

						received := strings.ToLower(out.HTML + "\n" + out.Text + "\n" + out.Subject)
						if at := strings.Index(received, "emailauthn"); at >= 0 {
							t.Errorf("an end user's email names EmailAuthn: …%s…", received[max(at-80, 0):min(at+80, len(received))])
						}
					})
				}
			}
		}
	}
}

func TestEverySecurityNoticeEveryLocale(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	const product, provider, masked, support = "Acme & Co", "Git<Hub>", "n•••@example.com", "https://www.example.com/support?from=email&x=1"
	left := 7
	when := time.Date(2026, 12, 12, 9, 5, 0, 0, time.FixedZone("EST", -5*3600))
	brandings := map[string]Branding{
		"branded": {
			ProductName: product,
			BrandColor:  "#4f46e5",
			Logo:        Logo{URL: "https://auth.example.com/api/assets/logo/p/light?v=1", Width: 400, Height: 96},
			LogoDarkURL: "https://auth.example.com/api/assets/logo/p/dark?v=1",
			LogoLinkURL: "https://www.example.com",
			FooterText:  "Acme Inc, 1 Main St",
		},
		"unbranded": {ProductName: product, BrandColor: "#4f46e5"},
	}
	englishSubjects := map[string]string{
		PasswordChanged:          "Your Acme & Co password was changed",
		PasswordRemoved:          "Your Acme & Co password was removed",
		EmailAdded:               "An email address was added to your Acme & Co account",
		EmailRemoved:             "An email address was removed from your Acme & Co account",
		EmailChanged:             "The email for your Acme & Co account was changed",
		PrimaryEmailChanged:      "The primary email for your Acme & Co account was changed",
		TOTPEnrolled:             "An authenticator app was added to your Acme & Co account",
		TOTPRemoved:              "The authenticator app was removed from your Acme & Co account",
		RecoveryCodeUsed:         "A recovery code was used on your Acme & Co account",
		RecoveryCodesRegenerated: "New recovery codes were created for your Acme & Co account",
		PasskeyAdded:             "A passkey was added to your Acme & Co account",
		PasskeyRemoved:           "A passkey was removed from your Acme & Co account",
		SocialLinked:             "Git<Hub> was connected to your Acme & Co account",
		SocialUnlinked:           "Git<Hub> was disconnected from your Acme & Co account",
		NewDevice:                "New sign-in to your Acme & Co account",
	}
	if len(englishSubjects) != len(SecurityNotices) {
		t.Fatalf("%d English subjects for %d notices", len(englishSubjects), len(SecurityNotices))
	}
	for _, locale := range r.Locales() {
		shared := r.locales[locale].SecurityNotice
		for _, kind := range SecurityNotices {
			for look, branding := range brandings {
				for _, detailed := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s/%s/%s/detailed=%v", locale, kind, look, detailed), func(t *testing.T) {
						n := SecurityNotice{Kind: kind, Locale: locale, Branding: branding, Email: masked, Provider: provider}
						if detailed {
							n.Passkey, n.RecoveryCodesLeft, n.When = "Ana's <MacBook>", &left, when
							n.Browser, n.OS, n.IPAddress, n.SupportURL = "Chrome", "macOS", "2001:db8::1", support
						}
						out, err := r.RenderSecurityNotice(n)
						if err != nil {
							t.Fatal(err)
						}
						c := shared.Kinds[kind]
						fill := strings.NewReplacer("{product}", product, "{email}", masked, "{provider}", provider)

						doc := parseDocument(t, out.HTML)
						for element, want := range map[string]int{"html": 1, "head": 1, "body": 1, "title": 1, "h1": 1} {
							if doc.counts[element] != want {
								t.Errorf("%d <%s> elements, want %d", doc.counts[element], element, want)
							}
						}
						if got := doc.attributes["html"]["lang"]; got != locale {
							t.Errorf(`<html lang="%s">, want %s`, got, locale)
						}
						if out.Subject != fill.Replace(c.Subject) || oneSpaced(doc.title) != out.Subject {
							t.Errorf("subject %q, <title> %q, want %q", out.Subject, doc.title, fill.Replace(c.Subject))
						}
						if locale == "en" && out.Subject != englishSubjects[kind] {
							t.Errorf("subject = %q, want %q", out.Subject, englishSubjects[kind])
						}
						for part, s := range map[string]string{"subject": out.Subject, "html text": doc.text, "text": out.Text, "html": stylePattern.ReplaceAllString(out.HTML, "")} {
							if found := placeholderPattern.FindString(s); found != "" {
								t.Errorf("%s has an unreplaced %q", part, found)
							}
						}

						warning := shared.Warning
						if detailed {
							warning = shared.WarningSupport
						}
						want := []string{fill.Replace(c.Heading), fill.Replace(c.Body), shared.Reassurance, fill.Replace(warning)}
						if branding.FooterText != "" {
							want = append(want, branding.FooterText)
						}
						details := []string{
							shared.Passkey, "Ana's <MacBook>", shared.RecoveryCodesLeft, "7", shared.When, "2026-12-12 14:05 UTC",
							shared.Device, strings.NewReplacer("{browser}", "Chrome", "{os}", "macOS").Replace(shared.DeviceOn),
							shared.IPAddress, "2001:db8::1", shared.SupportLabel,
						}
						if detailed {
							want = append(want, details...)
						}
						for _, s := range want {
							if !strings.Contains(doc.text, oneSpaced(s)) {
								t.Errorf("the HTML does not show %q", s)
							}
							if !strings.Contains(oneSpaced(out.Text), oneSpaced(s)) {
								t.Errorf("the text part does not say %q", s)
							}
						}
						if !detailed {
							for _, s := range []string{shared.SupportLabel, shared.IPAddress, shared.RecoveryCodesLeft, "UTC"} {
								if strings.Contains(doc.text, s) || strings.Contains(out.Text, s) {
									t.Errorf("a notice with no details shows %q", s)
								}
							}
							if doc.counts["table"] != 0 {
								t.Errorf("a notice with no details has %d tables", doc.counts["table"])
							}
						}
						if got := slices.Contains(doc.values, support); got != detailed {
							t.Errorf("the HTML links support = %v, want %v", got, detailed)
						}
						if got := strings.Contains(out.Text, support); got != detailed {
							t.Errorf("the text part carries the support link = %v, want %v", got, detailed)
						}

						if strings.TrimSpace(out.Text) == "" || !strings.HasSuffix(out.Text, "\n") || strings.Contains(out.Text, "\n\n\n") {
							t.Errorf("the text part is empty or badly spaced:\n%s", out.Text)
						}
						if strings.Contains(out.Text, "&amp;") || strings.Contains(out.Text, "&#") || strings.Contains(out.Text, "&lt;") {
							t.Error("the text part carries HTML entities")
						}
						if strings.Contains(out.HTML, "<MacBook>") || strings.Contains(out.HTML, "Git<Hub>") {
							t.Error("the HTML carries an unescaped value")
						}

						received := strings.ToLower(out.HTML + "\n" + out.Text + "\n" + out.Subject)
						if at := strings.Index(received, "emailauthn"); at >= 0 {
							t.Errorf("an end user's email names EmailAuthn: …%s…", received[max(at-80, 0):min(at+80, len(received))])
						}
					})
				}
			}
		}
	}
}

func TestEveryNoticeEveryLocale(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range r.Locales() {
		t.Run(locale, func(t *testing.T) {
			n := Notice{
				Locale:      locale,
				Branding:    Branding{ProductName: "EmailAuthn", BrandColor: "#111827"},
				Subject:     "You're invited to Acme & Co",
				Heading:     "Join Acme & Co",
				Body:        "Ana invited you to the organization Acme & Co.",
				ButtonLabel: "Accept the invitation",
				Link:        "https://auth.example.com/dashboard/invitations/abc?x=1&y=2",
				Note:        "The invitation expires in " + strconv.Itoa(7) + " days.",
			}
			out, err := r.RenderNotice(n)
			if err != nil {
				t.Fatal(err)
			}
			doc := parseDocument(t, out.HTML)
			if got := doc.attributes["html"]["lang"]; got != locale {
				t.Errorf(`<html lang="%s">, want %s`, got, locale)
			}
			if oneSpaced(doc.title) != n.Subject || out.Subject != n.Subject {
				t.Errorf("subject %q, <title> %q, want %q", out.Subject, doc.title, n.Subject)
			}
			for _, s := range []string{n.Heading, n.Body, n.ButtonLabel, n.Note} {
				if !strings.Contains(doc.text, s) {
					t.Errorf("the HTML does not show %q", s)
				}
			}
			if !slices.Contains(doc.values, n.Link) || !strings.Contains(out.Text, n.Link) {
				t.Error("the notice does not carry its link in both parts")
			}
			if found := placeholderPattern.FindString(doc.text + out.Text); found != "" {
				t.Errorf("unreplaced %q", found)
			}
		})
	}
}
