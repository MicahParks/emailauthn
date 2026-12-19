package main

import (
	"regexp"
	"testing"
)

func TestPatterns(t *testing.T) {
	tests := map[string]struct {
		pattern *regexp.Regexp
		line    string
		match   bool
	}{
		"the app's own message":          {messageMatching, `fail(StatusCode::BAD_REQUEST, "That code is not right. Try again.")`, false},
		"a switch on the reason":         {messageMatching, `case ErrorReason.CODE_INCORRECT:`, false},
		"Go strings.Contains":            {messageMatching, `if strings.Contains(err.Error(), "attempts left") {`, true},
		"TypeScript includes":            {messageMatching, `if (error.message.includes("expired")) {`, true},
		"a message compared to a string": {messageMatching, `if (error.message === "Code expired") {`, true},
		"a Connect response's message":   {messageMatching, `guard check.message != nil else {`, false},
		"Python in":                      {messageMatching, `if "not right" in str(error):`, true},
		"Kotlin equality":                {messageMatching, `if (e.message == "that code is not right") {`, true},
		"PyJWT without a signature":      {unverified, `jwt.decode(token, options={"verify_signature": False})`, true},
		"jose decodeJwt":                 {unverified, `const claims = decodeJwt(token);`, true},
		"PyJWT verified":                 {unverified, `jwt.decode(token, key, algorithms=["RS256", "EdDSA"])`, false},
		"jsonwebtoken signing":           {handRolled, `let token = jsonwebtoken::encode(&header, &claims, &key)?;`, true},
		"a six-digit code":               {handRolled, `code = f"{secrets.randbelow(1000000):06d}"`, true},
		"verifying with jsonwebtoken":    {handRolled, `jsonwebtoken::decode::<Claims>(token, &key, &validation)`, false},
		"a full secret key":              {fullSecretKey, `EMAILAUTHN_API_KEY=ea_sk_AbCdEfGh12345678AbCdEfGh12345678`, true},
		"a placeholder secret key":       {fullSecretKey, `EMAILAUTHN_API_KEY=ea_sk_...`, false},
		"a named placeholder":            {fullSecretKey, `EMAILAUTHN_API_KEY=ea_sk_your_secret_key_goes_here`, false},
		"an RPC path by hand":            {rawRPC, `fetch(base + "/emailauthn.v1.FlowService/CreateFlow")`, true},
		"the SDK's generated namespace":  {rawRPC, `import { FlowService } from "emailauthn";`, false},
		"a Swift reason case":            {reasonNames, `case .codeIncorrect:`, true},
		"a header constant, unverified":  {webhookCode, `headers.get(WEBHOOK_SIGNATURE_HEADER)`, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := test.pattern.MatchString(test.line); got != test.match {
				t.Fatalf("%s on %q = %v, want %v", test.pattern, test.line, got, test.match)
			}
		})
	}
}
