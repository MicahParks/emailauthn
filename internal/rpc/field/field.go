package field

import (
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/internal/apierr"
)

const MaxDisplayName = 100

func RequireMask(paths []string, allowed ...string) error {
	if len(paths) == 0 {
		return apierr.InvalidArgument("update_mask is required")
	}
	for _, path := range paths {
		if !slices.Contains(allowed, path) {
			return apierr.InvalidArgument("update_mask path %q cannot be written", path)
		}
	}
	return nil
}

func Label(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		path = path[i+1:]
	}
	words := strings.Split(path, "_")
	for i, word := range words {
		switch word {
		case "uri", "ip":
			words[i] = strings.ToUpper(word)
		}
	}
	return "the " + strings.Join(words, " ")
}

func Masked[T any](paths []string, path string, value T) *T {
	if !slices.Contains(paths, path) {
		return nil
	}
	return &value
}

func DisplayName(raw, path string) (string, error) {
	name := strings.TrimSpace(raw)
	if len([]rune(name)) > MaxDisplayName {
		return "", apierr.InvalidArgument("%s is longer than %d characters", Label(path), MaxDisplayName)
	}
	return name, nil
}

func RequiredDisplayName(raw, path string) (string, error) {
	name, err := DisplayName(raw, path)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", apierr.InvalidArgument("%s is required", Label(path))
	}
	return name, nil
}
