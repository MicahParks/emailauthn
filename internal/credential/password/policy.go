package password

import (
	"bufio"
	_ "embed"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	MinLengthWithMFA = 8
	minDistinct      = 4
	minContextWord   = 4
)

//go:embed blocklist.txt
var blocklistText string

var blocklist = sync.OnceValue(func() map[string]struct{} {
	out := map[string]struct{}{}
	scanner := bufio.NewScanner(strings.NewReader(blocklistText))
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && !strings.HasPrefix(line, "#") {
			out[line] = struct{}{}
		}
	}
	return out
})

func Normalize(password string) string {
	return norm.NFKC.String(password)
}

type Rules struct {
	MinLength int
	Context   []string
}

func Check(password string, r Rules) error {
	normalized := Normalize(password)
	length := utf8.RuneCountInString(normalized)
	switch {
	case length < r.MinLength:
		return tooWeak(RuleMinLength, "a password needs at least %d characters", r.MinLength)
	case length > wire.PasswordMaxLength:
		return tooWeak(RuleMaxLength, "a password may have at most %d characters", wire.PasswordMaxLength)
	case strings.ContainsFunc(normalized, unicode.IsControl):
		return tooWeak(RuleCharacter, "a password may not contain control characters such as tabs or line breaks")
	}
	lower := strings.ToLower(normalized)
	if _, common := blocklist()[lower]; common {
		return tooWeak(RuleCommon, "this password is one of the most common; choose another")
	}
	distinct := map[rune]struct{}{}
	for _, c := range lower {
		distinct[c] = struct{}{}
	}
	if len(distinct) < minDistinct {
		return tooWeak(RuleRepetitive, "this password repeats too few characters; choose another")
	}
	rest := lower
	for _, word := range r.Context {
		rest = strings.ReplaceAll(rest, word, "")
	}
	if rest != lower && utf8.RuneCountInString(rest) < r.MinLength {
		return tooWeak(RuleContext, "this password is built from your email address or this service's name; choose another")
	}
	return nil
}

func ContextWords(names []string, addresses []string) []string {
	var out []string
	add := func(word string) {
		word = strings.ToLower(Normalize(strings.TrimSpace(word)))
		if utf8.RuneCountInString(word) >= minContextWord && !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
	}
	for _, name := range names {
		add(name)
		add(strings.Join(split(name), ""))
		for _, word := range split(name) {
			add(word)
		}
	}
	for _, address := range addresses {
		local, domain, _ := strings.Cut(address, "@")
		add(local)
		for _, word := range split(local) {
			add(word)
		}
		labels := strings.Split(domain, ".")
		for _, label := range labels[:max(len(labels)-1, 0)] {
			add(label)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}
