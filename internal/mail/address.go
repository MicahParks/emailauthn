package mail

import (
	netmail "net/mail"
	"slices"
	"strings"

	"golang.org/x/net/idna"
)

const maxDomainLength = 253

var domainProfile = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.CheckHyphens(false))

func NormalizeAddress(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if len(email) > 254 || strings.ContainsAny(email, " <>()[],;:\\\"") {
		return "", false
	}
	parsed, err := netmail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", false
	}
	local, domain, _ := strings.Cut(email, "@")
	if local == "" || len(local) > 64 || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", false
	}
	return email, true
}

func NormalizeDomain(raw string) (string, bool) {
	domain := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "@"), ".")
	if !lowercaseLDH(domain) || strings.Contains(domain, "xn--") {
		ascii, err := domainProfile.ToASCII(domain)
		if err != nil {
			return "", false
		}
		domain = ascii
	}
	if len(domain) > maxDomainLength || !strings.Contains(domain, ".") {
		return "", false
	}
	for label := range strings.SplitSeq(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' || !lowercaseLDH(label) {
			return "", false
		}
	}
	return domain, true
}

func lowercaseLDH(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '.' {
			return false
		}
	}
	return true
}

func AddressDomain(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return ""
	}
	return domainKey(email[at+1:])
}

func InDomains(domain string, listed []string) bool {
	if domain == "" {
		return false
	}
	return slices.ContainsFunc(listed, func(d string) bool {
		d = domainKey(d)
		return domain == d || strings.HasSuffix(domain, "."+d)
	})
}

func domainKey(raw string) string {
	if domain, ok := NormalizeDomain(raw); ok {
		return domain
	}
	return strings.ToLower(strings.TrimSpace(raw))
}
