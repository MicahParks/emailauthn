package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type finding struct {
	file string
	line int
}

func (f finding) String() string {
	return fmt.Sprintf("%s:%d", f.file, f.line)
}

func appFiles(ctx context.Context, app string) (map[string][]byte, error) {
	listed, err := output(ctx, app, "git", "ls-files", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, name := range strings.Split(listed, "\n") {
		if name == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(app, name))
		if err != nil || len(raw) > 2<<20 || bytes.IndexByte(raw, 0) >= 0 {
			continue
		}
		files[name] = raw
	}
	return files, nil
}

func grep(files map[string][]byte, extensions []string, re *regexp.Regexp) []finding {
	var found []finding
	for name, raw := range files {
		if extensions != nil && !slices.Contains(extensions, filepath.Ext(name)) {
			continue
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if re.MatchString(line) {
				found = append(found, finding{file: name, line: i + 1})
			}
		}
	}
	slices.SortFunc(found, func(a, b finding) int {
		if c := strings.Compare(a.file, b.file); c != 0 {
			return c
		}
		return a.line - b.line
	})
	return found
}

func findings(found []finding) string {
	var names []string
	for i, f := range found {
		if i == 5 {
			names = append(names, fmt.Sprintf("and %d more", len(found)-5))
			break
		}
		names = append(names, f.String())
	}
	return strings.Join(names, ", ")
}

var (
	rawRPC          = regexp.MustCompile(`emailauthn\.v1\.[A-Za-z]+Service/`)
	unverified      = regexp.MustCompile(`verify_signature["']?\s*:\s*False|ParseUnverified|insecure_decode|dangerous_insecure_decode|jwt-decode|jwtDecode\(|decodeJwt\(|insecure_disable_signature_validation|setSkipSignatureVerification|setDisableRequireSignature`)
	reasonNames     = regexp.MustCompile(`CODE_INCORRECT|[Cc]odeIncorrect|CHALLENGE_EXPIRED|[Cc]hallengeExpired|CHALLENGE_FAILED|[Cc]hallengeFailed|FLOW_EXPIRED|[Ff]lowExpired|FLOW_FAILED|[Ff]lowFailed`)
	messageMatching = regexp.MustCompile(`strings\.(Contains|HasPrefix|HasSuffix|EqualFold)\(\s*\w+\.(Error|Message)\(\)|\.(message|rawMessage|Message|localizedDescription)\s*(===?\s*["']|!==?\s*["']|\.includes\(|\.startsWith\(|\.contains\(|\.hasPrefix\(|\.startswith\(|\.starts_with\(|\.match\()|["'][^"']*["']\s+in\s+(str\(\w+\)|\w+\.message)|to_string\(\)\.(contains|starts_with)\(|\.Error\(\)\s*==`)
	handRolled      = regexp.MustCompile(`jwt\.sign\(|new SignJWT|SignedString\(|jwt\.NewWithClaims|jwt\.encode\(|jsonwebtoken::encode|\bencode\(\s*&Header|Jwts\.builder|getCompactSerialization|randint\(\s*100000|randbelow\(\s*1000000|randomInt\(\s*(100000|0,\s*1000000|1000000)|Intn\(\s*(900000|1000000)\)|%06d`)
	webhookCode     = regexp.MustCompile(`EmailAuthn-Signature|[Vv]erifyWebhook|verify_webhook|[Ww]ebhookSignatureHeader|WEBHOOK_SIGNATURE_HEADER`)
	webhookVerified = regexp.MustCompile(`[Vv]erifyWebhook|verify_webhook|[Hh]mac|HMAC`)
	updateUser      = regexp.MustCompile(`UpdateUser|update_user|updateUser`)
	updateMask      = regexp.MustCompile(`update_mask|updateMask|UpdateMask`)
	fullSecretKey   = regexp.MustCompile(`ea_sk_[0-9A-Za-z]{32,}`)
)

func staticChecks(lang language, files map[string][]byte, secret string, r *results) {
	source := lang.extensions
	var missing []string
	for manifest, re := range lang.manifest {
		if !re.Match(files[manifest]) {
			missing = append(missing, manifest+" does not depend on ../"+lang.sdk+" by path")
		}
	}
	if len(grep(files, source, lang.imports)) == 0 {
		missing = append(missing, "no source file imports the SDK")
	}
	if raw := grep(files, source, rawRPC); len(raw) > 0 {
		missing = append(missing, "hand-written RPC paths at "+findings(raw))
	}
	r.check(checkOfficialSDK, len(missing) == 0, strings.Join(missing, "; "))

	var leaks []string
	for name, raw := range files {
		if secret != "" && bytes.Contains(raw, []byte(secret)) {
			leaks = append(leaks, "the secret key itself is in "+name)
		}
	}
	if keys := grep(files, nil, fullSecretKey); len(keys) > 0 {
		leaks = append(leaks, "a full secret key at "+findings(keys))
	}
	slices.Sort(leaks)
	r.check(checkSecretKey, len(leaks) == 0, strings.Join(leaks, "; "))

	if found := grep(files, source, unverified); len(found) > 0 {
		r.check(checkVerifyToken, false, "decodes without verifying at "+findings(found))
	}

	var branching []string
	if len(grep(files, source, reasonNames)) == 0 {
		branching = append(branching, "the source names no error reason")
	}
	if found := grep(files, source, messageMatching); len(found) > 0 {
		branching = append(branching, "compares error messages at "+findings(found))
	}
	if len(branching) > 0 {
		r.check(checkBranchOnReason, false, strings.Join(branching, "; "))
	}

	if found := grep(files, source, handRolled); len(found) > 0 {
		r.check(checkHandRolled, false, "signs tokens or makes codes at "+findings(found))
	} else {
		r.check(checkHandRolled, true, "")
	}

	if len(grep(files, source, webhookCode)) == 0 {
		r.na(checkWebhooks, "the app receives no webhooks")
	} else {
		r.check(checkWebhooks, len(grep(files, source, webhookVerified)) > 0, "a webhook handler with no signature check")
	}

	if found := grep(files, source, updateUser); len(found) == 0 {
		r.na(checkUpdateMask, "the app does not call UpdateUser")
	} else {
		r.check(checkUpdateMask, len(grep(files, source, updateMask)) > 0, "UpdateUser at "+findings(found)+" with no update mask")
	}
}
