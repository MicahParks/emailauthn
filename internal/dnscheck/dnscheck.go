package dnscheck

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/internal/mail"
)

type Kind string

const (
	SPF   Kind = "spf"
	DKIM  Kind = "dkim"
	DMARC Kind = "dmarc"
	MX    Kind = "mx"
)

type Status string

const (
	Pass    Status = "pass"
	Warn    Status = "warn"
	Fail    Status = "fail"
	Unknown Status = "unknown"
)

type Finding struct {
	Kind           Kind   `json:"kind"`
	Status         Status `json:"status"`
	Host           string `json:"host"`
	Value          string `json:"value"`
	Message        string `json:"message"`
	Recommendation string `json:"recommendation"`
}

type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupCNAME(ctx context.Context, name string) (string, error)
}

type providerHints struct {
	label     string
	spfHost   string
	spfToken  string
	spfCNAME  string
	selectors []string
}

var hints = map[mail.Kind]providerHints{
	mail.Resend:   {label: "Resend", spfHost: "send.", spfToken: "amazonses.com", spfCNAME: "rmta.net", selectors: []string{"resend"}},
	mail.SES:      {label: "Amazon SES", spfToken: "amazonses.com"},
	mail.Mailgun:  {label: "Mailgun", spfToken: "mailgun.org", selectors: []string{"k1", "mx", "smtp", "pic", "mailo"}},
	mail.SendGrid: {label: "SendGrid", spfToken: "sendgrid.net", selectors: []string{"s1", "s2"}},
	mail.Postmark: {label: "Postmark", spfToken: "mtasv.net"},
	mail.SMTP:     {label: "your SMTP server", selectors: []string{"default", "selector1", "selector2", "google", "k1"}},
}

func notFound(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

func lookupTXT(ctx context.Context, r Resolver, host, prefix string) ([]string, error) {
	records, err := r.LookupTXT(ctx, host)
	if err != nil && !notFound(err) {
		return nil, err
	}
	var matching []string
	for _, record := range records {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(record)), prefix) {
			matching = append(matching, strings.TrimSpace(record))
		}
	}
	return matching, nil
}

func Check(ctx context.Context, r Resolver, domain string, provider mail.Kind, selectors []string) []Finding {
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	hint := hints[provider]
	return []Finding{
		checkDKIM(ctx, r, domain, hint, selectors),
		checkSPF(ctx, r, domain, hint),
		checkDMARC(ctx, r, domain),
		checkMX(ctx, r, domain),
	}
}

func unknown(kind Kind, host string, err error) Finding {
	return Finding{Kind: kind, Status: Unknown, Host: host, Message: "The DNS lookup failed: " + err.Error(), Recommendation: "Run the check again."}
}

func checkSPF(ctx context.Context, r Resolver, domain string, hint providerHints) Finding {
	host := hint.spfHost + domain
	records, err := lookupTXT(ctx, r, host, "v=spf1")
	if err != nil {
		return unknown(SPF, host, err)
	}
	managedBy := providerCNAME(ctx, r, host, hint.spfCNAME)
	switch {
	case len(records) > 1:
		return Finding{Kind: SPF, Status: Fail, Host: host, Value: strings.Join(records, " | "),
			Message:        fmt.Sprintf("%s publishes %d SPF records. Receivers treat more than one as a permanent error.", host, len(records)),
			Recommendation: "Merge them into a single TXT record that starts with v=spf1."}
	case len(records) == 0:
		return Finding{Kind: SPF, Status: Warn, Host: host,
			Message:        fmt.Sprintf("%s has no SPF record. Mail can still pass DMARC on DKIM alone.", host),
			Recommendation: fmt.Sprintf("Add the SPF record %s gives you for this domain.", hint.label)}
	case managedBy == "" && hint.spfToken != "" && !strings.Contains(strings.ToLower(records[0]), hint.spfToken):
		return Finding{Kind: SPF, Status: Warn, Host: host, Value: records[0],
			Message:        fmt.Sprintf("The SPF record does not mention %s (%s).", hint.label, hint.spfToken),
			Recommendation: fmt.Sprintf("If %s sends with a return-path on its own subdomain this is fine; otherwise add its include.", hint.label)}
	case strings.Contains(strings.ToLower(records[0]), "+all"):
		return Finding{Kind: SPF, Status: Fail, Host: host, Value: records[0],
			Message:        "The SPF record ends in +all, which authorizes every server on the internet.",
			Recommendation: "End the record with ~all or -all."}
	}
	if managedBy != "" {
		return Finding{Kind: SPF, Status: Pass, Host: host, Value: records[0],
			Message: fmt.Sprintf("%s points to %s's %s, which publishes the SPF record.", host, hint.label, managedBy)}
	}
	return Finding{Kind: SPF, Status: Pass, Host: host, Value: records[0], Message: "One SPF record, and it authorizes your provider."}
}

func providerCNAME(ctx context.Context, r Resolver, host, suffix string) string {
	if suffix == "" {
		return ""
	}
	target, err := r.LookupCNAME(ctx, host)
	if err != nil {
		return ""
	}
	target = strings.ToLower(strings.TrimSuffix(target, "."))
	if !strings.HasSuffix(target, "."+suffix) {
		return ""
	}
	return target
}

func checkDKIM(ctx context.Context, r Resolver, domain string, hint providerHints, selectors []string) Finding {
	tried := slices.Clone(selectors)
	for _, s := range hint.selectors {
		if !slices.Contains(tried, s) {
			tried = append(tried, s)
		}
	}
	var lookupErr error
	for _, selector := range tried {
		selector = strings.ToLower(strings.TrimSpace(selector))
		if selector == "" {
			continue
		}
		host := selector + "._domainkey." + domain
		records, err := r.LookupTXT(ctx, host)
		if err != nil {
			if !notFound(err) {
				lookupErr = err
			}
			continue
		}
		record := strings.Join(records, "")
		compact := strings.ReplaceAll(strings.ToLower(record), " ", "")
		if !strings.Contains(compact, "p=") {
			continue
		}
		if strings.Contains(compact, "p=;") || strings.HasSuffix(compact, "p=") {
			return Finding{Kind: DKIM, Status: Fail, Host: host, Value: record,
				Message:        fmt.Sprintf("The DKIM key at selector %q has an empty p= value, which means it was revoked.", selector),
				Recommendation: fmt.Sprintf("Publish the current key from %s.", hint.label)}
		}
		return Finding{Kind: DKIM, Status: Pass, Host: host, Value: record, Message: fmt.Sprintf("A DKIM key is published at selector %q.", selector)}
	}
	host := "*._domainkey." + domain
	if lookupErr != nil {
		return unknown(DKIM, host, lookupErr)
	}
	message := "No DKIM key was found."
	if len(tried) > 0 {
		message = fmt.Sprintf("No DKIM key was found at the selectors tried: %s.", strings.Join(tried, ", "))
	}
	return Finding{Kind: DKIM, Status: Warn, Host: host, Message: message,
		Recommendation: fmt.Sprintf("Add the DKIM records %s gives you. If they are published under another selector, enter it and check again.", hint.label)}
}

func checkDMARC(ctx context.Context, r Resolver, domain string) Finding {
	labels := strings.Split(domain, ".")
	var host string
	var records []string
	for i := 0; i+2 <= len(labels); i++ {
		host = "_dmarc." + strings.Join(labels[i:], ".")
		found, err := lookupTXT(ctx, r, host, "v=dmarc1")
		if err != nil {
			return unknown(DMARC, host, err)
		}
		if len(found) > 0 {
			records = found
			break
		}
	}
	switch {
	case len(records) == 0:
		return Finding{Kind: DMARC, Status: Fail, Host: "_dmarc." + domain,
			Message:        "No DMARC record. Gmail and Yahoo require one from bulk senders, and without it anyone can spoof this domain.",
			Recommendation: fmt.Sprintf("Add a TXT record at _dmarc.%s, starting with: v=DMARC1; p=none; rua=mailto:dmarc@%s", domain, domain)}
	case len(records) > 1:
		return Finding{Kind: DMARC, Status: Fail, Host: host, Value: strings.Join(records, " | "),
			Message:        fmt.Sprintf("%s publishes %d DMARC records. Receivers ignore DMARC entirely when there is more than one.", host, len(records)),
			Recommendation: "Keep exactly one."}
	}
	policy := ""
	for part := range strings.SplitSeq(records[0], ";") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		if strings.EqualFold(strings.TrimSpace(key), "p") {
			policy = strings.ToLower(strings.TrimSpace(value))
		}
	}
	switch policy {
	case "quarantine", "reject":
		return Finding{Kind: DMARC, Status: Pass, Host: host, Value: records[0], Message: fmt.Sprintf("DMARC is enforced with p=%s.", policy)}
	case "none":
		return Finding{Kind: DMARC, Status: Warn, Host: host, Value: records[0],
			Message:        "DMARC is published with p=none: receivers report failures but still deliver spoofed mail.",
			Recommendation: "Once the reports show your real mail passing, move to p=quarantine and then p=reject."}
	}
	return Finding{Kind: DMARC, Status: Fail, Host: host, Value: records[0],
		Message:        "The DMARC record has no valid p= policy.",
		Recommendation: "Set p=none, p=quarantine, or p=reject."}
}

func checkMX(ctx context.Context, r Resolver, domain string) Finding {
	records, err := r.LookupMX(ctx, domain)
	if err != nil && !notFound(err) {
		return unknown(MX, domain, err)
	}
	if len(records) == 0 {
		return Finding{Kind: MX, Status: Warn, Host: domain,
			Message:        "This domain has no MX record, so it cannot receive replies, and some receivers distrust senders that cannot receive.",
			Recommendation: "Add an MX record, or send from a domain that has one."}
	}
	hosts := make([]string, len(records))
	for i, record := range records {
		hosts[i] = strings.TrimSuffix(record.Host, ".")
	}
	return Finding{Kind: MX, Status: Pass, Host: domain, Value: strings.Join(hosts, ", "), Message: "The domain can receive mail."}
}
