package password

import (
	"slices"
	"strings"
	"testing"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
)

func TestNormalize(t *testing.T) {
	tests := map[string]struct {
		in   string
		want string
	}{
		"ascii":             {"plain password", "plain password"},
		"fullwidth":         {"ｐａｓｓ", "pass"},
		"ligature":          {"ﬁne", "fine"},
		"composed e acute":  {"café", "café"},
		"superscript two":   {"x²", "x2"},
		"no-break space":    {"a b", "a b"},
		"already composed":  {"café", "café"},
		"roman numeral two": {"Ⅱ", "II"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Normalize(tc.in); got != tc.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	context := ContextWords([]string{"Acme Rockets", "Acme Rockets Staging"}, []string{"jane.doe@example.com"})
	tests := map[string]struct {
		password string
		rules    Rules
		rule     string
	}{
		"long enough":             {"tangerine orbit ladder", Rules{MinLength: 15}, ""},
		"one short":               {"tangerine orbi", Rules{MinLength: 15}, RuleMinLength},
		"eight with mfa":          {"zq7!vR2m", Rules{MinLength: MinLengthWithMFA}, ""},
		"seven with mfa":          {"zq7!vR2", Rules{MinLength: MinLengthWithMFA}, RuleMinLength},
		"counts code points":      {"ñandú ✓ crème brûlée", Rules{MinLength: 20}, ""},
		"counts after NFKC":       {"ﬁ ﬂ ﬃ ﬄ ²³", Rules{MinLength: 15}, ""},
		"128 code points":         {strings.Repeat("abcdefgh", 16), Rules{MinLength: 15}, ""},
		"129 code points":         {strings.Repeat("abcdefgh", 16) + "x", Rules{MinLength: 15}, RuleMaxLength},
		"long after NFKC":         {strings.Repeat("\ufdfa", 8), Rules{MinLength: 15}, RuleMaxLength},
		"spaces allowed":          {"   tangerine   orbit   ", Rules{MinLength: 15}, ""},
		"tab refused":             {"tangerine\torbit ladder", Rules{MinLength: 15}, RuleCharacter},
		"newline refused":         {"tangerine orbit\nladder", Rules{MinLength: 15}, RuleCharacter},
		"common":                  {"password1234", Rules{MinLength: 8}, RuleCommon},
		"common any case":         {"PassWord1234", Rules{MinLength: 8}, RuleCommon},
		"common fullwidth":        {"ｐａｓｓｗｏｒｄ１２３４", Rules{MinLength: 8}, RuleCommon},
		"repetitive":              {"aaaaaaaaaaaaaaaa", Rules{MinLength: 15}, RuleRepetitive},
		"three symbols repeated":  {"abcabcabcabcabcabc", Rules{MinLength: 15}, RuleRepetitive},
		"project name padded":     {"AcmeRockets2026!", Rules{MinLength: 15, Context: context}, RuleContext},
		"local part padded":       {"jane.doe-1234567", Rules{MinLength: 15, Context: context}, RuleContext},
		"domain label padded":     {"example-example!", Rules{MinLength: 15, Context: context}, RuleContext},
		"context word plus words": {"acme tangerine orbit ladder", Rules{MinLength: 15, Context: context}, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := Check(tc.password, tc.rules)
			if tc.rule == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if got := apierr.ReasonOf(err); got != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK {
				t.Fatalf("reason %v (%v), want PASSWORD_TOO_WEAK", got, err)
			}
			if got := RuleOf(err); got != tc.rule {
				t.Fatalf("rule %q, want %q", got, tc.rule)
			}
		})
	}
}

func TestContextWords(t *testing.T) {
	got := ContextWords([]string{"Acme Rockets", "Go"}, []string{"Jane.Doe@mail.example.co.uk", "x@y.io"})
	for _, want := range []string{"acme rockets", "acmerockets", "rockets", "acme", "jane.doe", "jane", "mail", "example"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, absent := range []string{"go", "doe", "co", "uk", "io", "x"} {
		if slices.Contains(got, absent) {
			t.Errorf("%q is too short to be a context word: %q", absent, got)
		}
	}
	for i := 1; i < len(got); i++ {
		if len(got[i]) > len(got[i-1]) {
			t.Fatalf("not longest first: %q", got)
		}
	}
}

func TestBlocklist(t *testing.T) {
	list := blocklist()
	if len(list) < 30000 {
		t.Fatalf("the blocklist holds %d entries", len(list))
	}
	for word := range list {
		if word != strings.ToLower(Normalize(word)) || len([]rune(word)) < MinLengthWithMFA {
			t.Fatalf("entry %q is not lowercase NFKC of at least %d characters", word, MinLengthWithMFA)
		}
	}
}
