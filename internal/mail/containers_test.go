//go:build containers

package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	netmail "net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/MicahParks/emailauthn/internal/emailtmpl"
)

const (
	smtpPassword = "correct-horse"
	toxiproxyAPI = "http://127.0.0.1:3474"
	motoURL      = "http://127.0.0.1:3500"
	sesHost      = "email.us-east-1.amazonaws.com"
)

var (
	mailpitPlain    = mailpit{api: "http://127.0.0.1:3825"}
	mailpitStartTLS = mailpit{api: "http://127.0.0.1:3826"}
	mailpitTLS      = mailpit{api: "http://127.0.0.1:3827"}
	smtp4devLogin   = smtp4dev{api: "http://127.0.0.1:3828"}
)

func TestMain(m *testing.M) {
	ca := os.Getenv("EMAILAUTHN_CONTAINERS_CA")
	if ca == "" {
		ca = filepath.Join("..", "..", ".dev", "containers", "cert.pem")
	}
	if _, err := os.Stat(ca); err != nil {
		fmt.Fprintf(os.Stderr, "the test CA %s is missing; run `just test-containers`\n", ca)
		os.Exit(1)
	}
	if err := os.Setenv("SSL_CERT_FILE", ca); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type inbox interface {
	clear(t *testing.T)
	raw(t *testing.T) []byte
	empty(t *testing.T) bool
}

type mailpit struct {
	api string
}

func (p mailpit) clear(t *testing.T) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, p.api+"/api/v1/messages", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func (p mailpit) ids(t *testing.T) []string {
	t.Helper()
	var list struct {
		Messages []struct {
			ID string `json:"ID"`
		} `json:"messages"`
	}
	getJSON(t, p.api+"/api/v1/messages", &list)
	var ids []string
	for _, m := range list.Messages {
		ids = append(ids, m.ID)
	}
	return ids
}

func (p mailpit) raw(t *testing.T) []byte {
	t.Helper()
	ids := waitFor(t, func() []string { return p.ids(t) })
	return getBytes(t, p.api+"/api/v1/message/"+ids[0]+"/raw")
}

func (p mailpit) empty(t *testing.T) bool {
	return len(p.ids(t)) == 0
}

type smtp4dev struct {
	api string
}

func (s smtp4dev) clear(t *testing.T) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodDelete, s.api+"/api/messages/*", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func (s smtp4dev) ids(t *testing.T) []string {
	t.Helper()
	var list struct {
		Results []struct {
			ID string `json:"id"`
		} `json:"results"`
	}
	getJSON(t, s.api+"/api/messages", &list)
	var ids []string
	for _, m := range list.Results {
		ids = append(ids, m.ID)
	}
	return ids
}

func (s smtp4dev) raw(t *testing.T) []byte {
	t.Helper()
	ids := waitFor(t, func() []string { return s.ids(t) })
	return getBytes(t, s.api+"/api/messages/"+ids[0]+"/raw")
}

func (s smtp4dev) empty(t *testing.T) bool {
	return len(s.ids(t)) == 0
}

func waitFor(t *testing.T, list func() []string) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ids := list()
		if len(ids) == 1 {
			return ids
		}
		if len(ids) > 1 || time.Now().After(deadline) {
			t.Fatalf("the inbox holds %d messages, want 1", len(ids))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func getBytes(t *testing.T, endpoint string) []byte {
	t.Helper()
	resp, err := http.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d %v", endpoint, resp.StatusCode, err)
	}
	return body
}

func getJSON(t *testing.T, endpoint string, into any) {
	t.Helper()
	if err := json.Unmarshal(getBytes(t, endpoint), into); err != nil {
		t.Fatalf("decode %s: %v", endpoint, err)
	}
}

const messageID = "0193f1c2-7a4e-7cbb-9d2a-5f0e6c1b2a3d"

func rendered(t *testing.T, locale string) Message {
	t.Helper()
	r, err := emailtmpl.New()
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render(emailtmpl.Message{
		Preset: emailtmpl.CodeAndLink,
		Locale: locale,
		Copy:   r.DefaultCopy(locale, "sign_in"),
		Branding: emailtmpl.Branding{
			ProductName: "Acme Über 認証",
			BrandColor:  "#4f46e5",
			Logo:        emailtmpl.Logo{URL: "https://auth.example.com/api/assets/logo/p/light", Width: 400, Height: 96},
			FooterText:  "Acme GmbH, Straße 1, München",
		},
		Code:    "493817",
		Link:    "https://app.example.com/auth/callback?token=ea_lt_" + strings.Repeat("x", 43),
		Minutes: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	return Message{ID: messageID, To: "user@example.com", Subject: out.Subject, HTML: out.HTML, Text: out.Text}
}

func smtpConfig(s SMTPConfig) Config {
	return Config{Kind: SMTP, FromAddress: "auth@example.com", FromName: "Acme Über, \"Sign-in\" 認証", ReplyTo: "help@example.com", SMTP: s}
}

func TestSMTPDelivers(t *testing.T) {
	tests := map[string]struct {
		smtp   SMTPConfig
		inbox  inbox
		locale string
	}{
		"plain, no auth": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3025, Security: SMTPNone},
			inbox:  mailpitPlain,
			locale: "ja",
		},
		"starttls, AUTH PLAIN": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3587, Security: SMTPStartTLS, Username: "sender", Password: smtpPassword},
			inbox:  mailpitStartTLS,
			locale: "de",
		},
		"implicit tls, AUTH PLAIN": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3465, Security: SMTPTLS, Username: "sender", Password: smtpPassword},
			inbox:  mailpitTLS,
			locale: "pt-BR",
		},
		"starttls, AUTH LOGIN only": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3588, Security: SMTPStartTLS, Username: "sender", Password: smtpPassword},
			inbox:  smtp4devLogin,
			locale: "fr",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tc.inbox.clear(t)
			cfg := smtpConfig(tc.smtp)
			sender, err := New(context.Background(), cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			m := rendered(t, tc.locale)
			id, err := sender.Send(context.Background(), m)
			if err != nil {
				t.Fatal(err)
			}
			got := parseMIME(t, tc.inbox.raw(t))
			checkMIME(t, cfg, m, id, got)
		})
	}
}

type mimeMessage struct {
	header netmail.Header
	raw    []byte
	parts  []mimePart
}

type mimePart struct {
	contentType string
	params      map[string]string
	encoding    string
	body        string
}

func parseMIME(t *testing.T, raw []byte) mimeMessage {
	t.Helper()
	msg, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read message: %v\n%s", err, raw)
	}
	out := mimeMessage{header: msg.Header, raw: raw}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("Content-Type = %q (%v), want multipart/alternative", msg.Header.Get("Content-Type"), err)
	}
	reader := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		contentType, partParams, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			t.Fatal(err)
		}
		encoding := strings.ToLower(part.Header.Get("Content-Transfer-Encoding"))
		var body io.Reader = part
		switch encoding {
		case "quoted-printable":
			body = quotedprintable.NewReader(part)
		case "base64":
			t.Fatalf("part %s is base64; quoted-printable keeps the copy readable in raw source", contentType)
		}
		decoded, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		out.parts = append(out.parts, mimePart{contentType: contentType, params: partParams, encoding: encoding, body: strings.ReplaceAll(string(decoded), "\r\n", "\n")})
	}
	return out
}

func checkMIME(t *testing.T, cfg Config, m Message, providerID string, got mimeMessage) {
	t.Helper()
	header := got.header
	from, err := netmail.ParseAddress(header.Get("From"))
	if err != nil || from.Name != cfg.FromName || from.Address != cfg.FromAddress {
		t.Errorf("From = %q, decoded %+v (%v), want %q <%s>", header.Get("From"), from, err, cfg.FromName, cfg.FromAddress)
	}
	if to, err := netmail.ParseAddress(header.Get("To")); err != nil || to.Address != m.To {
		t.Errorf("To = %q (%v)", header.Get("To"), err)
	}
	if replyTo, err := netmail.ParseAddress(header.Get("Reply-To")); err != nil || replyTo.Address != cfg.ReplyTo {
		t.Errorf("Reply-To = %q (%v)", header.Get("Reply-To"), err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(header.Get("Subject"))
	if err != nil || subject != m.Subject {
		t.Errorf("Subject = %q, decoded %q (%v), want %q", header.Get("Subject"), subject, err, m.Subject)
	}
	if got := header.Get(RefHeader); got != m.ID {
		t.Errorf("%s = %q, want %q", RefHeader, got, m.ID)
	}
	if got := header.Get("Message-Id"); got != "<"+providerID+">" || !strings.HasSuffix(got, "@example.com>") {
		t.Errorf("Message-Id = %q, Send returned %q; want it on the from address's domain", got, providerID)
	}
	for _, received := range header["Received"] {
		if !strings.HasPrefix(received, "from example.com ") {
			t.Errorf("Received = %q; want the from address's domain as the EHLO name", received)
		}
	}
	if _, err := header.Date(); err != nil {
		t.Errorf("Date = %q: %v", header.Get("Date"), err)
	}
	if got := header.Get("MIME-Version"); got != "1.0" {
		t.Errorf("MIME-Version = %q", got)
	}
	for _, absent := range []string{"List-Unsubscribe", "List-Unsubscribe-Post", "Bcc", "User-Agent", "X-Mailer"} {
		if _, ok := header[absent]; ok {
			t.Errorf("unexpected header %s: %q", absent, header.Get(absent))
		}
	}
	lowered := bytes.ToLower(got.raw)
	for _, software := range []string{"emailauthn", "go-mail"} {
		if at := bytes.Index(lowered, []byte(software)); at >= 0 {
			t.Errorf("the message names the software that sent it: …%s…", got.raw[max(at-60, 0):min(at+60, len(got.raw))])
		}
	}

	headerEnd := bytes.Index(got.raw, []byte("\r\n\r\n"))
	if headerEnd < 0 {
		t.Fatal("no CRLF CRLF between the headers and the body")
	}
	for i, b := range got.raw[:headerEnd] {
		if b > 127 {
			t.Fatalf("raw header byte %d is not ASCII: non-ASCII copy must be RFC 2047 encoded\n%s", i, got.raw[:headerEnd])
		}
	}
	for n, line := range strings.Split(string(got.raw), "\r\n") {
		if len(line) > 998 {
			t.Errorf("line %d is %d octets, over RFC 5322's 998", n+1, len(line))
		}
	}

	if len(got.parts) != 2 {
		t.Fatalf("%d MIME parts, want text/plain then text/html", len(got.parts))
	}
	for i, want := range []struct {
		contentType string
		body        string
	}{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		part := got.parts[i]
		if part.contentType != want.contentType || !strings.EqualFold(part.params["charset"], "utf-8") {
			t.Errorf("part %d is %s charset=%s, want %s charset=UTF-8", i, part.contentType, part.params["charset"], want.contentType)
		}
		if part.body != strings.ReplaceAll(want.body, "\r\n", "\n") {
			t.Errorf("part %d (%s) does not decode to what was sent:\n got %q\nwant %q", i, part.contentType, abbreviate(part.body), abbreviate(want.body))
		}
	}
}

func abbreviate(s string) string {
	if len(s) > 400 {
		return s[:400] + "…"
	}
	return s
}

func TestSMTPRefusals(t *testing.T) {
	tests := map[string]struct {
		smtp     SMTPConfig
		to       string
		inbox    inbox
		wantSend bool
		wantIn   string
	}{
		"wrong password": {
			smtp:     SMTPConfig{Host: "localhost", Port: 3587, Security: SMTPStartTLS, Username: "sender", Password: "wrong"},
			inbox:    mailpitStartTLS,
			wantSend: true,
			wantIn:   "535",
		},
		"wrong password, AUTH LOGIN": {
			smtp:     SMTPConfig{Host: "localhost", Port: 3588, Security: SMTPStartTLS, Username: "sender", Password: "wrong"},
			inbox:    smtp4devLogin,
			wantSend: true,
			wantIn:   "535",
		},
		"no credentials where required": {
			smtp:     SMTPConfig{Host: "localhost", Port: 3587, Security: SMTPStartTLS},
			inbox:    mailpitStartTLS,
			wantSend: true,
			wantIn:   "530",
		},
		"recipient refused": {
			smtp:     SMTPConfig{Host: "localhost", Port: 3025, Security: SMTPNone},
			to:       "user@refused.example.net",
			inbox:    mailpitPlain,
			wantSend: true,
			wantIn:   "550",
		},
		"credentials over plaintext": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3025, Security: SMTPNone, Username: "sender", Password: smtpPassword},
			inbox:  mailpitPlain,
			wantIn: "set security to STARTTLS or TLS",
		},
		"starttls required, not offered": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3025, Security: SMTPStartTLS},
			inbox:  mailpitPlain,
			wantIn: "STARTTLS",
		},
		"implicit tls against a starttls port": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3587, Security: SMTPTLS, Username: "sender", Password: smtpPassword},
			inbox:  mailpitStartTLS,
			wantIn: "tls",
		},
		"certificate for another name": {
			smtp:   SMTPConfig{Host: "127.0.0.1", Port: 3587, Security: SMTPStartTLS, Username: "sender", Password: smtpPassword},
			inbox:  mailpitStartTLS,
			wantIn: "certificate",
		},
		"nothing listening": {
			smtp:   SMTPConfig{Host: "localhost", Port: 3099, Security: SMTPNone},
			inbox:  mailpitPlain,
			wantIn: "refused",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tc.inbox.clear(t)
			sender, err := New(context.Background(), smtpConfig(tc.smtp), nil)
			if err != nil {
				t.Fatal(err)
			}
			m := rendered(t, "en")
			if tc.to != "" {
				m.To = tc.to
			}
			_, err = sender.Send(context.Background(), m)
			if err == nil {
				t.Fatal("Send succeeded")
			}
			var refused *SendError
			if got := errors.As(err, &refused); got != tc.wantSend {
				t.Fatalf("error %q is a SendError = %v, want %v", err, got, tc.wantSend)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantIn)) {
				t.Fatalf("error %q does not mention %q", err, tc.wantIn)
			}
			if refused != nil && (refused.Kind != SMTP || refused.Fault != Refused) {
				t.Fatalf("SendError kind = %s, fault %d", refused.Kind, refused.Fault)
			}
			time.Sleep(200 * time.Millisecond)
			if !tc.inbox.empty(t) {
				t.Fatal("the server stored a message")
			}
		})
	}
}

func toxiproxy(t *testing.T, method, path string, body any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, toxiproxyAPI+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(resp.Body)
		t.Fatalf("toxiproxy %s %s: %d %s", method, path, resp.StatusCode, detail)
	}
}

func TestSMTPConnectionFaults(t *testing.T) {
	tests := map[string]struct {
		toxic   map[string]any
		timeout time.Duration
	}{
		"server drops mid-message": {
			toxic:   map[string]any{"type": "limit_data", "stream": "upstream", "attributes": map[string]int{"bytes": 4096}},
			timeout: 5 * time.Second,
		},
		"server stalls": {
			toxic:   map[string]any{"type": "timeout", "stream": "downstream", "attributes": map[string]int{"timeout": 0}},
			timeout: 3 * time.Second,
		},
		"server resets mid-message": {
			toxic:   map[string]any{"type": "reset_peer", "stream": "upstream", "attributes": map[string]int{"timeout": 300}},
			timeout: 5 * time.Second,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			mailpitPlain.clear(t)
			toxiproxy(t, http.MethodPost, "/reset", nil)
			proxy := "mailpit-" + strings.ReplaceAll(name, " ", "-")
			toxiproxy(t, http.MethodPost, "/proxies", map[string]any{"name": proxy, "listen": "0.0.0.0:3026", "upstream": "mailpit:1025", "enabled": true})
			t.Cleanup(func() { toxiproxy(t, http.MethodDelete, "/proxies/"+proxy, nil) })
			toxiproxy(t, http.MethodPost, "/proxies/"+proxy+"/toxics", tc.toxic)

			sender, err := New(context.Background(), smtpConfig(SMTPConfig{Host: "localhost", Port: 3026, Security: SMTPNone}), nil)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), tc.timeout)
			defer cancel()
			start := time.Now()
			_, err = sender.Send(ctx, rendered(t, "ja"))
			if err == nil {
				t.Fatal("Send succeeded over a connection that dropped")
			}
			if elapsed := time.Since(start); elapsed > tc.timeout+time.Second {
				t.Fatalf("Send took %s, past the context's %s", elapsed, tc.timeout)
			}
			var refused *SendError
			if errors.As(err, &refused) {
				t.Fatalf("a dropped connection is reported as the server refusing the email: %v", err)
			}
			time.Sleep(200 * time.Millisecond)
			if !mailpitPlain.empty(t) {
				t.Fatal("the server stored a cut-off message")
			}
		})
	}
}

var toMoto = &http.Client{Transport: reroute{sesHost: motoURL}}

func verifyIdentity(t *testing.T, address string) {
	t.Helper()
	client := sesv2.New(sesv2.Options{
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
		BaseEndpoint: aws.String(motoURL),
	})
	if _, err := client.CreateEmailIdentity(context.Background(), &sesv2.CreateEmailIdentityInput{EmailIdentity: aws.String(address)}); err != nil {
		t.Fatal(err)
	}
}

type motoMessage struct {
	ID           string                         `json:"id"`
	Source       string                         `json:"source"`
	Subject      string                         `json:"subject"`
	Body         string                         `json:"body"`
	Destinations struct{ ToAddresses []string } `json:"destinations"`
}

func motoSent(t *testing.T) []motoMessage {
	t.Helper()
	var data struct {
		SES map[string][]json.RawMessage `json:"ses"`
	}
	getJSON(t, motoURL+"/moto-api/data.json", &data)
	var out []motoMessage
	for _, raw := range data.SES["Message"] {
		var m motoMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		out = append(out, m)
	}
	return out
}

func TestSES(t *testing.T) {
	verifyIdentity(t, "auth@example.com")
	tests := map[string]struct {
		cfg      SESConfig
		from     string
		env      map[string]string
		system   bool
		wantSend bool
		wantIn   string
	}{
		"static keys": {
			cfg:  SESConfig{Region: "us-east-1", AccessKeyID: "AKIATEST", SecretAccessKey: "secret", ConfigurationSet: "emailauthn"},
			from: "auth@example.com",
		},
		"default credential chain": {
			cfg:    SESConfig{Region: "us-east-1"},
			from:   "auth@example.com",
			env:    map[string]string{"AWS_ACCESS_KEY_ID": "AKIAENV", "AWS_SECRET_ACCESS_KEY": "secret", "AWS_EC2_METADATA_DISABLED": "true"},
			system: true,
		},
		"unverified from address": {
			cfg:      SESConfig{Region: "us-east-1", AccessKeyID: "AKIATEST", SecretAccessKey: "secret"},
			from:     "nobody@unverified.example.net",
			wantSend: true,
			wantIn:   "MessageRejected",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			cfg := Config{Kind: SES, FromAddress: tc.from, FromName: "Acme Über", ReplyTo: "help@example.com", SES: tc.cfg}
			build := New
			if tc.system {
				build = NewSystem
			}
			sender, err := build(context.Background(), cfg, toMoto)
			if err != nil {
				t.Fatal(err)
			}
			before := len(motoSent(t))
			m := rendered(t, "ja")
			id, err := sender.Send(context.Background(), m)
			if tc.wantIn != "" {
				var refused *SendError
				if got := errors.As(err, &refused); got != tc.wantSend || err == nil || !strings.Contains(err.Error(), tc.wantIn) {
					t.Fatalf("error = %v, want a SendError (%v) naming %s", err, tc.wantSend, tc.wantIn)
				}
				if refused.Kind != SES || refused.Status != 0 {
					t.Fatalf("unexpected SendError %+v", refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			sent := motoSent(t)
			if len(sent) != before+1 {
				t.Fatalf("SES holds %d messages, want %d", len(sent), before+1)
			}
			got := sent[len(sent)-1]
			if got.ID != id || got.Subject != m.Subject || !slices.Equal(got.Destinations.ToAddresses, []string{m.To}) {
				t.Fatalf("SES stored %+v, sent id %s", got, id)
			}
			from, err := netmail.ParseAddress(got.Source)
			if err != nil || from.Name != cfg.FromName || from.Address != cfg.FromAddress {
				t.Fatalf("SES source %q (%v)", got.Source, err)
			}
			if got.Body != m.HTML {
				t.Fatal("SES stored a different HTML body")
			}
		})
	}
}

var reviewedFeatures = map[string]bool{
	"css-at-font-face": true, "css-at-media": true, "css-border-radius": true, "css-display-none": true,
	"css-max-width": true, "css-overflow": true, "css-text-decoration": true, "css-unit-rem": true,
	"css-white-space": true, "css-word-break": true, "html-body": true, "html-link": true,
	"html-picture": true, "html-srcset": true, "html-style": true,
}

func TestHTMLCompatibility(t *testing.T) {
	r, err := emailtmpl.New()
	if err != nil {
		t.Fatal(err)
	}
	branding := emailtmpl.Branding{ProductName: "Acme", BrandColor: "#4f46e5", Logo: emailtmpl.Logo{URL: "https://auth.example.com/logo.png", Width: 400, Height: 96}}
	tests := map[string]func() (emailtmpl.Rendered, error){
		"code_and_link": func() (emailtmpl.Rendered, error) {
			return r.Render(emailtmpl.Message{Preset: emailtmpl.CodeAndLink, Locale: "en", Copy: r.DefaultCopy("en", "sign_in"), Branding: branding, Code: "493817", Link: "https://app.example.com/cb", Minutes: 10})
		},
		"code_only": func() (emailtmpl.Rendered, error) {
			return r.Render(emailtmpl.Message{Preset: emailtmpl.CodeOnly, Locale: "en", Copy: r.DefaultCopy("en", "sign_in"), Branding: branding, Code: "493817", Minutes: 10})
		},
		"link_only": func() (emailtmpl.Rendered, error) {
			return r.Render(emailtmpl.Message{Preset: emailtmpl.LinkOnly, Locale: "en", Copy: r.DefaultCopy("en", "sign_in"), Branding: branding, Link: "https://app.example.com/cb", Minutes: 10})
		},
		"notice": func() (emailtmpl.Rendered, error) {
			return r.RenderNotice(emailtmpl.Notice{Locale: "en", Branding: branding, Subject: "You were invited", Heading: "Join Acme", Body: "Accept to join.", ButtonLabel: "Accept", Link: "https://auth.example.com/invite", Note: "Ignore this if unexpected."})
		},
		"security_notice": func() (emailtmpl.Rendered, error) {
			return r.RenderSecurityNotice(emailtmpl.SecurityNotice{
				Kind: emailtmpl.PasskeyAdded, Locale: "en", Branding: branding, Passkey: "MacBook Pro", When: time.Date(2026, 12, 12, 14, 5, 0, 0, time.UTC),
				Browser: "Chrome", OS: "macOS", IPAddress: "2001:db8::7334", SupportURL: "https://acme.example/support",
			})
		},
	}
	sender, err := New(context.Background(), smtpConfig(SMTPConfig{Host: "localhost", Port: 3025, Security: SMTPNone}), nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, render := range tests {
		t.Run(name, func(t *testing.T) {
			mailpitPlain.clear(t)
			out, err := render()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sender.Send(context.Background(), Message{ID: messageID, To: "user@example.com", Subject: out.Subject, HTML: out.HTML, Text: out.Text}); err != nil {
				t.Fatal(err)
			}
			ids := waitFor(t, func() []string { return mailpitPlain.ids(t) })
			var report struct {
				Total struct {
					Supported, Partial, Unsupported float64
				}
				Warnings []struct {
					Slug  string
					Score struct{ Unsupported float64 }
				}
			}
			getJSON(t, mailpitPlain.api+"/api/v1/message/"+ids[0]+"/html-check", &report)
			t.Logf("supported %.1f%%, partial %.1f%%, unsupported %.1f%%", report.Total.Supported, report.Total.Partial, report.Total.Unsupported)
			for _, w := range report.Warnings {
				if w.Score.Unsupported > 0 && !reviewedFeatures[w.Slug] {
					t.Errorf("%s is unsupported in %.0f%% of clients and is not among the features the templates were reviewed with", w.Slug, w.Score.Unsupported)
				}
			}
		})
	}
}
