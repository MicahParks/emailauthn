package dnscheck

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/MicahParks/emailauthn/internal/mail"
)

type zone struct {
	txt    map[string][]string
	mx     map[string][]string
	cname  map[string]string
	broken map[string]bool
}

func (z zone) LookupCNAME(_ context.Context, name string) (string, error) {
	if target, ok := z.cname[name]; ok {
		return target, nil
	}
	return name + ".", nil
}

func (z zone) LookupTXT(_ context.Context, name string) ([]string, error) {
	if z.broken[name] {
		return nil, errors.New("server misbehaving")
	}
	records, ok := z.txt[name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	return records, nil
}

func (z zone) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	hosts, ok := z.mx[name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	out := make([]*net.MX, len(hosts))
	for i, h := range hosts {
		out[i] = &net.MX{Host: h}
	}
	return out, nil
}

func TestCheck(t *testing.T) {
	healthy := zone{
		txt: map[string][]string{
			"send.example.com":              {"v=spf1 include:amazonses.com ~all"},
			"example.com":                   {"google-site-verification=abc"},
			"resend._domainkey.example.com": {"v=DKIM1; k=rsa; p=MIGfMA0G", "CSqGSIb3"},
			"_dmarc.example.com":            {"v=DMARC1; p=reject; rua=mailto:d@example.com"},
		},
		mx: map[string][]string{"example.com": {"mx1.example.com."}},
	}
	tests := map[string]struct {
		zone      zone
		domain    string
		provider  mail.Kind
		selectors []string
		want      map[Kind]Status
	}{
		"healthy resend": {
			zone: healthy, domain: "Example.com.", provider: mail.Resend,
			want: map[Kind]Status{SPF: Pass, DKIM: Pass, DMARC: Pass, MX: Pass},
		},
		"resend's own send subdomain, by CNAME": {
			zone: zone{
				txt: map[string][]string{
					"send.example.com":              {"v=spf1 ip4:192.0.2.0/24 ~all"},
					"resend._domainkey.example.com": {"p=MIGfMA0G"},
					"_dmarc.example.com":            {"v=DMARC1; p=reject"},
				},
				cname: map[string]string{"send.example.com": "send.forge.rmta.net."},
				mx:    map[string][]string{"example.com": {"mx1.example.com."}},
			},
			domain: "example.com", provider: mail.Resend,
			want: map[Kind]Status{SPF: Pass, DKIM: Pass, DMARC: Pass, MX: Pass},
		},
		"resend's IPs without its CNAME": {
			zone:   zone{txt: map[string][]string{"send.example.com": {"v=spf1 ip4:192.0.2.0/24 ~all"}}},
			domain: "example.com", provider: mail.Resend,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"a CNAME that only looks like resend's": {
			zone: zone{
				txt:   map[string][]string{"send.example.com": {"v=spf1 ip4:192.0.2.0/24 ~all"}},
				cname: map[string]string{"send.example.com": "send.notrmta.net."},
			},
			domain: "example.com", provider: mail.Resend,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"nothing published": {
			zone: zone{}, domain: "example.com", provider: mail.SendGrid,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"two spf records, monitoring dmarc": {
			zone: zone{txt: map[string][]string{
				"example.com":        {"v=spf1 include:sendgrid.net ~all", "v=spf1 include:_spf.google.com ~all"},
				"_dmarc.example.com": {"v=DMARC1; p=none"},
			}},
			domain: "example.com", provider: mail.SendGrid,
			want: map[Kind]Status{SPF: Fail, DKIM: Warn, DMARC: Warn, MX: Warn},
		},
		"spf for another provider, +all": {
			zone: zone{txt: map[string][]string{
				"example.com":        {"v=spf1 include:mailgun.org +all"},
				"_dmarc.example.com": {"v=DMARC1; p=quarantine"},
			}},
			domain: "example.com", provider: mail.Mailgun,
			want: map[Kind]Status{SPF: Fail, DKIM: Warn, DMARC: Pass, MX: Warn},
		},
		"spf without the provider": {
			zone:   zone{txt: map[string][]string{"example.com": {"v=spf1 include:_spf.google.com ~all"}}},
			domain: "example.com", provider: mail.Postmark,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"custom selector": {
			zone: zone{txt: map[string][]string{
				"20241101pm._domainkey.example.com": {"k=rsa; p=MIGfMA0G"},
			}},
			domain: "example.com", provider: mail.Postmark, selectors: []string{" 20241101PM "},
			want: map[Kind]Status{SPF: Warn, DKIM: Pass, DMARC: Fail, MX: Warn},
		},
		"revoked dkim key": {
			zone:   zone{txt: map[string][]string{"s1._domainkey.example.com": {"v=DKIM1; k=rsa; p="}}},
			domain: "example.com", provider: mail.SendGrid,
			want: map[Kind]Status{SPF: Warn, DKIM: Fail, DMARC: Fail, MX: Warn},
		},
		"dmarc inherited from the parent": {
			zone:   zone{txt: map[string][]string{"_dmarc.example.com": {"v=DMARC1; p=reject"}}},
			domain: "mail.example.com", provider: mail.SES,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Pass, MX: Warn},
		},
		"two dmarc records": {
			zone:   zone{txt: map[string][]string{"_dmarc.example.com": {"v=DMARC1; p=reject", "v=DMARC1; p=none"}}},
			domain: "example.com", provider: mail.SES,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"dmarc without a policy": {
			zone:   zone{txt: map[string][]string{"_dmarc.example.com": {"v=DMARC1; rua=mailto:d@example.com"}}},
			domain: "example.com", provider: mail.SES,
			want: map[Kind]Status{SPF: Warn, DKIM: Warn, DMARC: Fail, MX: Warn},
		},
		"resolver failing": {
			zone:   zone{broken: map[string]bool{"example.com": true, "_dmarc.example.com": true, "s1._domainkey.example.com": true}},
			domain: "example.com", provider: mail.SendGrid,
			want: map[Kind]Status{SPF: Unknown, DKIM: Unknown, DMARC: Unknown, MX: Warn},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			findings := Check(context.Background(), tc.zone, tc.domain, tc.provider, tc.selectors)
			if len(findings) != len(tc.want) {
				t.Fatalf("%d findings, want %d", len(findings), len(tc.want))
			}
			for _, f := range findings {
				if f.Status != tc.want[f.Kind] {
					t.Errorf("%s = %s (%s), want %s", f.Kind, f.Status, f.Message, tc.want[f.Kind])
				}
				if f.Message == "" || (f.Status != Pass && f.Recommendation == "") {
					t.Errorf("%s finding lacks its message or recommendation: %+v", f.Kind, f)
				}
			}
		})
	}
}
