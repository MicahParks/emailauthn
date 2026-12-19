package identity

import (
	"net/netip"
	"testing"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func TestMaskEmail(t *testing.T) {
	tests := map[string]struct {
		address string
		want    string
	}{
		"an address":              {address: "nadia@example.com", want: "n•••@example.com"},
		"one character":           {address: "n@example.com", want: "n•••@example.com"},
		"a multi-byte first rune": {address: "émile@example.fr", want: "é•••@example.fr"},
		"no local part":           {address: "@example.com", want: "•••"},
		"no domain":               {address: "nadia", want: "•••"},
		"empty":                   {address: "", want: "•••"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := MaskEmail(tc.address); got != tc.want {
				t.Errorf("MaskEmail(%q) = %q, want %q", tc.address, got, tc.want)
			}
		})
	}
}

const (
	chromeMac     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	backendClient = "connect-go/1.18.1 (go1.25)"
)

func TestUserAgentDevice(t *testing.T) {
	tests := map[string]struct {
		userAgent string
		browser   string
		system    string
	}{
		"Chrome on macOS":            {userAgent: chromeMac, browser: "Chrome", system: "macOS"},
		"Chrome on Windows":          {userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", browser: "Chrome", system: "Windows"},
		"Edge on Windows":            {userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", browser: "Edge", system: "Windows"},
		"Firefox on Linux":           {userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", browser: "Firefox", system: "Linux"},
		"Safari on macOS":            {userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", browser: "Safari", system: "macOS"},
		"Safari on iOS":              {userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", browser: "Safari", system: "iOS"},
		"Chrome on iOS":              {userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1", browser: "Chrome", system: "iOS"},
		"Firefox on iOS":             {userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15", browser: "Firefox", system: "iOS"},
		"Safari on iPadOS":           {userAgent: "Mozilla/5.0 (iPad; CPU OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", browser: "Safari", system: "iPadOS"},
		"Chrome on Android":          {userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", browser: "Chrome", system: "Android"},
		"Samsung Internet":           {userAgent: "Mozilla/5.0 (Linux; Android 14; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0.0.0 Mobile Safari/537.36", browser: "Samsung Internet", system: "Android"},
		"Opera on Windows":           {userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 OPR/115.0.0.0", browser: "Opera", system: "Windows"},
		"Chrome on ChromeOS":         {userAgent: "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", browser: "Chrome", system: "ChromeOS"},
		"an Android app":             {userAgent: "Dalvik/2.1.0 (Linux; U; Android 15; Pixel 9 Build/AP3A)", system: "Android"},
		"an iOS app":                 {userAgent: "Acme/3.2 (iPhone; iOS 18.1; Scale/3.00)", system: "iOS"},
		"a web view":                 {userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148", system: "iOS"},
		"a backend":                  {userAgent: backendClient},
		"a backend naming a browser": {userAgent: "acme-backend Chrome/1.0"},
		"empty":                      {},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			browser, system := userAgentDevice(tc.userAgent)
			if browser != tc.browser || system != tc.system {
				t.Errorf("userAgentDevice = %q, %q; want %q, %q", browser, system, tc.browser, tc.system)
			}
		})
	}
}

func TestNoticeOrigin(t *testing.T) {
	ip := netip.MustParseAddr("2001:db8::7")
	tests := map[string]struct {
		caller  Caller
		browser string
		system  string
		ip      string
	}{
		"a user's browser": {
			caller:  Caller{Origin: securitylog.Origin{IP: &ip, UserAgent: chromeMac}},
			browser: "Chrome",
			system:  "macOS",
			ip:      "2001:db8::7",
		},
		"a user's app": {
			caller: Caller{Origin: securitylog.Origin{IP: &ip, UserAgent: "Acme/3.2"}},
			ip:     "2001:db8::7",
		},
		"a user with no address": {
			caller:  Caller{Origin: securitylog.Origin{UserAgent: chromeMac}},
			browser: "Chrome",
			system:  "macOS",
		},
		"a backend": {
			caller: Caller{Trusted: true, Origin: securitylog.Origin{IP: &ip, UserAgent: backendClient}},
		},
		"a backend that forwards the user's browser and address": {
			caller:  Caller{Trusted: true, Origin: securitylog.Origin{IP: &ip, UserAgent: chromeMac}},
			browser: "Chrome",
			system:  "macOS",
			ip:      "2001:db8::7",
		},
		"a backend that forwards only the user's browser": {
			caller:  Caller{Trusted: true, Origin: securitylog.Origin{UserAgent: chromeMac}},
			browser: "Chrome",
			system:  "macOS",
		},
		"a backend that forwards only the user's address": {
			caller: Caller{Trusted: true, Origin: securitylog.Origin{IP: &ip}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			browser, system, got := noticeOrigin(tc.caller)
			if browser != tc.browser || system != tc.system || got != tc.ip {
				t.Errorf("noticeOrigin = %q, %q, %q; want %q, %q, %q", browser, system, got, tc.browser, tc.system, tc.ip)
			}
		})
	}
}

func TestNoticeEnabled(t *testing.T) {
	tests := map[string]struct {
		policy sqlc.SignInPolicy
		kind   string
		want   bool
	}{
		"a security notice by default":         {policy: sqlc.SignInPolicy{SecurityNotices: true}, kind: emailtmpl.PasswordChanged, want: true},
		"a security notice switched off":       {policy: sqlc.SignInPolicy{NewDeviceNotices: true}, kind: emailtmpl.PasswordChanged},
		"a new device by default":              {policy: sqlc.SignInPolicy{SecurityNotices: true}, kind: emailtmpl.NewDevice},
		"a new device switched on":             {policy: sqlc.SignInPolicy{NewDeviceNotices: true}, kind: emailtmpl.NewDevice, want: true},
		"every notice has one of the switches": {policy: sqlc.SignInPolicy{}, kind: emailtmpl.RecoveryCodeUsed},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := noticeEnabled(tc.policy, tc.kind); got != tc.want {
				t.Errorf("noticeEnabled = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSupportLink(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
	}{
		"https":      {raw: "https://www.example.com/support", want: "https://www.example.com/support"},
		"http":       {raw: "http://localhost:3000/help"},
		"mailto":     {raw: "mailto:help@example.com"},
		"no host":    {raw: "https:/support"},
		"javascript": {raw: "javascript:alert(1)"},
		"a path":     {raw: "/support"},
		"a username": {raw: "https://help@www.example.com/support"},
		"a password": {raw: "https://help:hunter2@www.example.com/support"},
		"unset":      {},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := SupportLink(tc.raw); got != tc.want {
				t.Errorf("SupportLink(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestDeviceHash(t *testing.T) {
	a := Caller{Project: sqlc.Project{ID: [16]byte{1}}, Origin: securitylog.Origin{UserAgent: chromeMac}}
	sameDevice, otherProject, otherAgent := a, a, a
	otherProject.Project.ID = [16]byte{2}
	otherAgent.Origin.UserAgent = backendClient
	if string(deviceHash(a)) != string(deviceHash(sameDevice)) || len(deviceHash(a)) != 32 {
		t.Error("one device hashes two ways, or not to SHA-256")
	}
	if string(deviceHash(a)) == string(deviceHash(otherProject)) || string(deviceHash(a)) == string(deviceHash(otherAgent)) {
		t.Error("another project or another User-Agent hashes to the same device")
	}
}
