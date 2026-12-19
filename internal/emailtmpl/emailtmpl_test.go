package emailtmpl

import (
	"html"
	"maps"
	"strings"
	"testing"
	"time"
)

func message(preset Preset) Message {
	r, _ := New()
	return Message{
		Preset: preset,
		Locale: "en",
		Copy:   r.DefaultCopy("en", "sign_in"),
		Branding: Branding{
			ProductName: "Acme",
			BrandColor:  "#4f46e5",
			Logo:        Logo{URL: "https://auth.example.com/api/assets/logo/p/light", Width: 400, Height: 96},
			FooterText:  "Acme Inc, 1 Main St",
		},
		Code:    "493817",
		Link:    "https://app.example.com/auth/callback?token=ea_lt_abc",
		Minutes: 10,
	}
}

func TestRenderPresets(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		preset   Preset
		wantCode bool
		wantLink bool
	}{
		"code and link": {preset: CodeAndLink, wantCode: true, wantLink: true},
		"code only":     {preset: CodeOnly, wantCode: true},
		"link only":     {preset: LinkOnly, wantLink: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			m := message(tc.preset)
			out, err := r.Render(m)
			if err != nil {
				t.Fatal(err)
			}
			for part, body := range map[string]string{"html": out.HTML, "text": out.Text} {
				if got := strings.Contains(body, m.Code); got != tc.wantCode {
					t.Errorf("%s contains code = %v, want %v", part, got, tc.wantCode)
				}
				if got := strings.Contains(body, "ea_lt_abc"); got != tc.wantLink {
					t.Errorf("%s contains link = %v, want %v", part, got, tc.wantLink)
				}
				if strings.Contains(body, "{product}") || strings.Contains(body, "{minutes}") {
					t.Errorf("%s has an unfilled placeholder", part)
				}
				if !strings.Contains(body, "Sign in to Acme") {
					t.Errorf("%s is missing the heading", part)
				}
			}
			if out.Subject != "Sign in to Acme" {
				t.Errorf("subject = %q", out.Subject)
			}
			if !strings.Contains(out.HTML, "#4f46e5") {
				t.Error("html is missing the brand color")
			}
		})
	}
}

func TestRenderEscapes(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	const hostile = `"><script>alert(1)</script><img src=x onerror="`
	for _, preset := range []Preset{CodeAndLink, CodeOnly, LinkOnly} {
		t.Run(string(preset), func(t *testing.T) {
			m := message(preset)
			m.Branding.ProductName = hostile
			m.Branding.FooterText = hostile
			m.Branding.LogoLinkURL = `https://example.com/"onmouseover="x`
			m.Link = `https://app.example.com/cb?token=a"><script>alert(2)</script>`
			m.Copy = Copy{Subject: hostile, Preheader: hostile, Heading: hostile, Body: hostile, LinkBody: hostile, CodeCaption: hostile,
				ButtonLabel: hostile, LinkCaption: hostile, LinkFallback: hostile, ExpiryNote: hostile, SafetyNote: hostile}
			out, err := r.Render(m)
			if err != nil {
				t.Fatal(err)
			}
			for _, needle := range []string{"<script>alert", `onerror="`, `"onmouseover="`} {
				if strings.Contains(out.HTML, needle) {
					t.Fatalf("html carries unescaped %q", needle)
				}
			}
		})
	}
}

func TestPresetCopy(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	c := r.DefaultCopy("en", "sign_in")
	tests := map[string]struct {
		preset Preset
		want   []string
		absent []string
	}{
		"code and link": {preset: CodeAndLink, want: []string{c.Body, c.LinkCaption}, absent: []string{c.LinkBody, c.LinkFallback}},
		"code only":     {preset: CodeOnly, want: []string{c.Body}, absent: []string{c.LinkBody, c.LinkCaption, c.LinkFallback}},
		"link only":     {preset: LinkOnly, want: []string{c.LinkBody, c.LinkFallback}, absent: []string{c.Body, c.LinkCaption}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			out, err := r.Render(message(tc.preset))
			if err != nil {
				t.Fatal(err)
			}
			for part, body := range map[string]string{"html": html.UnescapeString(out.HTML), "text": out.Text} {
				for _, s := range tc.want {
					if !strings.Contains(body, s) {
						t.Errorf("%s is missing %q", part, s)
					}
				}
				for _, s := range tc.absent {
					if strings.Contains(body, s) {
						t.Errorf("%s contains %q", part, s)
					}
				}
			}
		})
	}
}

func TestCopyMerge(t *testing.T) {
	defaults := Copy{Body: "body", LinkBody: "link body", LinkFallback: "link fallback"}
	got := Copy{LinkBody: "custom", LinkFallback: " "}.Merge(defaults)
	want := Copy{Body: "body", LinkBody: "custom", LinkFallback: "link fallback"}
	if got != want {
		t.Fatalf("Merge = %+v, want %+v", got, want)
	}
}

func TestCopyKeepsItsPurposesShape(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	custom := Copy{Subject: "s", Preheader: "p", Heading: "h", Body: "b", LinkBody: "lb", CodeCaption: "cc",
		ButtonLabel: "bl", LinkCaption: "lc", LinkFallback: "lf", ExpiryNote: "e", SafetyNote: "sn"}
	tests := map[string]struct {
		purpose string
		asked   Preset
		merged  Copy
		code    bool
		link    bool
	}{
		"every string of a purpose with both": {
			purpose: "sign_in",
			asked:   CodeAndLink,
			merged:  custom,
			code:    true,
			link:    true,
		},
		"a code-only purpose has no link strings": {
			purpose: "confirm_link",
			asked:   CodeAndLink,
			merged:  Copy{Subject: "s", Preheader: "p", Heading: "h", Body: "b", CodeCaption: "cc", ExpiryNote: "e", SafetyNote: "sn"},
			code:    true,
		},
		"a code-only purpose asked for a link": {
			purpose: "confirm_link",
			asked:   LinkOnly,
			merged:  Copy{Subject: "s", Preheader: "p", Heading: "h", Body: "b", CodeCaption: "cc", ExpiryNote: "e", SafetyNote: "sn"},
			code:    true,
		},
		"a link-only purpose has no code strings": {
			purpose: "invitation",
			asked:   CodeAndLink,
			merged:  Copy{Subject: "s", Preheader: "p", Heading: "h", LinkBody: "lb", ButtonLabel: "bl", LinkFallback: "lf", SafetyNote: "sn"},
			link:    true,
		},
		"a link-only purpose asked for a code": {
			purpose: "invitation",
			asked:   CodeOnly,
			merged:  Copy{Subject: "s", Preheader: "p", Heading: "h", LinkBody: "lb", ButtonLabel: "bl", LinkFallback: "lf", SafetyNote: "sn"},
			link:    true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			defaults := r.DefaultCopy("en", tc.purpose)
			merged := custom.Merge(defaults)
			if merged != tc.merged {
				t.Fatalf("Merge = %+v, want %+v", merged, tc.merged)
			}
			if stored := custom.Without(defaults); stored != tc.merged {
				t.Errorf("Without = %+v, want %+v", stored, tc.merged)
			}
			if stored := defaults.Without(defaults); !stored.Empty() {
				t.Errorf("the built-in copy without itself = %+v, want nothing", stored)
			}
			m := message(tc.asked)
			m.Copy = merged
			out, err := r.Render(m)
			if err != nil {
				t.Fatal(err)
			}
			for part, body := range map[string]string{"html": out.HTML, "text": out.Text} {
				if got := strings.Contains(body, m.Code); got != tc.code {
					t.Errorf("%s contains the code = %v, want %v", part, got, tc.code)
				}
				if got := strings.Contains(body, "ea_lt_abc"); got != tc.link {
					t.Errorf("%s contains the link = %v, want %v", part, got, tc.link)
				}
			}
		})
	}
}

func TestLocaleCheck(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(l *localeCopy){
		"a purpose is missing":     func(l *localeCopy) { delete(l.Purposes, "reset_password") },
		"a purpose nothing sends":  func(l *localeCopy) { l.Purposes["carrier_pigeon"] = l.Purposes["sign_in"] },
		"a purpose lacks a string": func(l *localeCopy) { c := l.Purposes["sign_in"]; c.LinkFallback = " "; l.Purposes["sign_in"] = c },
		"a code-only purpose has a button": func(l *localeCopy) {
			c := l.Purposes["confirm_link"]
			c.ButtonLabel = "Confirm"
			l.Purposes["confirm_link"] = c
		},
		"a code-only purpose lacks its code caption": func(l *localeCopy) {
			c := l.Purposes["confirm_link"]
			c.CodeCaption = ""
			l.Purposes["confirm_link"] = c
		},
		"a link-only purpose has a code caption": func(l *localeCopy) {
			c := l.Purposes["invitation"]
			c.CodeCaption = "Your code"
			l.Purposes["invitation"] = c
		},
		"a link-only purpose has an expiry": func(l *localeCopy) {
			c := l.Purposes["invitation"]
			c.ExpiryNote = "Expires"
			l.Purposes["invitation"] = c
		},
		"a link-only purpose lacks its button": func(l *localeCopy) { c := l.Purposes["invitation"]; c.ButtonLabel = ""; l.Purposes["invitation"] = c },
		"a shared notice string is missing":    func(l *localeCopy) { l.SecurityNotice.WarningSupport = "" },
		"the device line drops the browser":    func(l *localeCopy) { l.SecurityNotice.DeviceOn = "on {os}" },
		"a notice is missing":                  func(l *localeCopy) { delete(l.SecurityNotice.Kinds, NewDevice) },
		"a notice lacks its body": func(l *localeCopy) {
			c := l.SecurityNotice.Kinds[TOTPEnrolled]
			c.Body = ""
			l.SecurityNotice.Kinds[TOTPEnrolled] = c
		},
		"a notice nothing sends": func(l *localeCopy) { l.SecurityNotice.Kinds["carrier_pigeon"] = l.SecurityNotice.Kinds[NewDevice] },
	}
	for name, breakIt := range tests {
		t.Run(name, func(t *testing.T) {
			l := r.locales["en"]
			l.Purposes, l.SecurityNotice.Kinds = maps.Clone(l.Purposes), maps.Clone(l.SecurityNotice.Kinds)
			if err := l.check(); err != nil {
				t.Fatalf("the built-in copy fails its own check: %v", err)
			}
			breakIt(&l)
			if err := l.check(); err == nil {
				t.Fatal("the check passed")
			}
		})
	}
}

func TestSecurityNoticeDetails(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	left := 0
	when := time.Date(2026, 12, 12, 23, 59, 0, 0, time.FixedZone("JST", 9*3600))
	base := SecurityNotice{Kind: RecoveryCodeUsed, Branding: Branding{ProductName: "Acme", BrandColor: "#4f46e5"}}
	tests := map[string]struct {
		edit func(n *SecurityNotice)
		want string
	}{
		"nothing known": {
			edit: func(*SecurityNotice) {},
			want: "A recovery code was used\n\nA recovery code was used to sign in to your Acme account. Each recovery code works once.\n\n" +
				"If this was you, there's nothing more to do.\n\n" +
				"If this wasn't you, someone else may be able to get into your account. Sign in to Acme and review your sign-in methods right away.\n",
		},
		"every detail, in order": {
			edit: func(n *SecurityNotice) {
				n.Passkey, n.RecoveryCodesLeft, n.When = "YubiKey", &left, when
				n.Browser, n.OS, n.IPAddress, n.SupportURL = "Firefox", "Windows", "203.0.113.9", "https://example.com/help"
				n.Branding.FooterText = "Acme Inc"
			},
			want: "A recovery code was used\n\nA recovery code was used to sign in to your Acme account. Each recovery code works once.\n\n" +
				"Passkey: YubiKey\nRecovery codes left: 0\nWhen: 2026-12-12 14:59 UTC\nDevice: Firefox on Windows\nIP address: 203.0.113.9\n\n" +
				"If this was you, there's nothing more to do.\n\n" +
				"If this wasn't you, someone else may be able to get into your account. Contact Acme support right away.\n\n" +
				"Contact support: https://example.com/help\n\nAcme Inc\n",
		},
		"a browser alone": {
			edit: func(n *SecurityNotice) { n.Browser = "Safari" },
			want: "A recovery code was used\n\nA recovery code was used to sign in to your Acme account. Each recovery code works once.\n\n" +
				"Device: Safari\n\n" +
				"If this was you, there's nothing more to do.\n\n" +
				"If this wasn't you, someone else may be able to get into your account. Sign in to Acme and review your sign-in methods right away.\n",
		},
		"an operating system alone": {
			edit: func(n *SecurityNotice) { n.OS, n.IPAddress = "Android", "198.51.100.7" },
			want: "A recovery code was used\n\nA recovery code was used to sign in to your Acme account. Each recovery code works once.\n\n" +
				"Device: Android\nIP address: 198.51.100.7\n\n" +
				"If this was you, there's nothing more to do.\n\n" +
				"If this wasn't you, someone else may be able to get into your account. Sign in to Acme and review your sign-in methods right away.\n",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			n := base
			tc.edit(&n)
			out, err := r.RenderSecurityNotice(n)
			if err != nil {
				t.Fatal(err)
			}
			if out.Text != tc.want {
				t.Errorf("text =\n%s\nwant\n%s", out.Text, tc.want)
			}
		})
	}
	if _, err := r.RenderSecurityNotice(SecurityNotice{Kind: "carrier_pigeon", Branding: base.Branding}); err == nil {
		t.Error("a notice that does not exist rendered")
	}
	if _, err := r.RenderSecurityNotice(SecurityNotice{Kind: NewDevice, Branding: Branding{ProductName: "Acme", BrandColor: "red"}}); err == nil {
		t.Error("a notice rendered with a bad brand color")
	}
}

func TestSharedCopyOmitsCode(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]string{"de": "code", "en": "code", "es": "código", "fr": "code", "it": "codice", "ja": "コード", "nl": "code", "pt-BR": "código"}
	for _, locale := range r.Locales() {
		word, ok := words[locale]
		if !ok {
			t.Errorf("locale %s has no word for code to check", locale)
			continue
		}
		for _, purpose := range Purposes {
			c := r.DefaultCopy(locale, purpose)
			for name, s := range map[string]string{"preheader": c.Preheader, "linkBody": c.LinkBody, "linkFallback": c.LinkFallback, "safetyNote": c.SafetyNote} {
				if strings.Contains(strings.ToLower(s), word) {
					t.Errorf("%s %s %s mentions a code: %q", locale, purpose, name, s)
				}
			}
		}
	}
}

func TestRenderRejectsBadColor(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, color := range []string{"", "red", "#FFF", "#4F46E5", "#4f46e5;background:url(x)", "expression(1)"} {
		m := message(CodeAndLink)
		m.Branding.BrandColor = color
		if _, err := r.Render(m); err == nil {
			t.Fatalf("Render accepted brand color %q", color)
		}
	}
}

func TestUnbrandedEmail(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	branded := message(CodeAndLink)
	plain := branded
	plain.Branding = Branding{ProductName: "Acme", BrandColor: "#4f46e5"}
	withFooter, err := r.Render(branded)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.HTML, "<img") {
		t.Error("an email with no logo carries an image")
	}
	if !strings.Contains(out.HTML, ">Acme</span>") {
		t.Error("an email with no logo does not show the product name in its place")
	}
	const card = "max-width: 520px"
	if with, without := strings.Count(withFooter.HTML, card), strings.Count(out.HTML, card); with != 2 || without != 1 {
		t.Errorf("%d blocks with a footer and %d without, want the card and its footer, then the card alone", with, without)
	}
}

func TestFitLogo(t *testing.T) {
	tests := map[string]struct {
		w, h         int
		wantW, wantH int
	}{
		"recommended": {w: 400, h: 96, wantW: 200, wantH: 48},
		"small":       {w: 120, h: 30, wantW: 120, wantH: 30},
		"wide":        {w: 1000, h: 100, wantW: 200, wantH: 20},
		"tall":        {w: 100, h: 400, wantW: 12, wantH: 48},
		"square":      {w: 512, h: 512, wantW: 48, wantH: 48},
		"none":        {w: 0, h: 0, wantW: 0, wantH: 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			w, h := FitLogo(tc.w, tc.h)
			if w != tc.wantW || h != tc.wantH {
				t.Fatalf("FitLogo(%d, %d) = %d×%d, want %d×%d", tc.w, tc.h, w, h, tc.wantW, tc.wantH)
			}
		})
	}
}

func TestContrastColor(t *testing.T) {
	tests := map[string]string{
		"#4f46e5": "#ffffff",
		"#000000": "#ffffff",
		"#ffffff": "#111827",
		"#ffd300": "#111827",
		"#16a34a": "#111827",
		"#dc2626": "#ffffff",
	}
	for color, want := range tests {
		if got := ContrastColor(color); got != want {
			t.Errorf("ContrastColor(%s) = %s, want %s", color, got, want)
		}
	}
}

func TestBrandColorLegible(t *testing.T) {
	tests := map[string]bool{
		"#ffffff": false,
		"#fefefe": false,
		"#ffd300": true,
		"#4f46e5": true,
		"#000000": true,
		"#e5e7eb": true,
		"red":     false,
		"":        false,
	}
	for color, want := range tests {
		if got := BrandColorLegible(color); got != want {
			t.Errorf("BrandColorLegible(%q) = %v, want %v", color, got, want)
		}
	}
}

func TestResolveLocale(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"en": "en", "EN": "en", "en-GB": "en", "en_US": "en", "": "en", "tlh": "en",
		"pt": "pt-BR", "pt-PT": "pt-BR", "pt_BR": "pt-BR", "de-AT": "de", "ja-JP": "ja",
	}
	for tag, want := range tests {
		if got := r.ResolveLocale(tag); got != want {
			t.Errorf("ResolveLocale(%q) = %q, want %q", tag, got, want)
		}
	}
}
