package config

import (
	"fmt"
	"os"
	"strings"
)

// placeholderMarkers are parts of the placeholder values the EVA repositories
// ship in place of secrets. The list and IsPlaceholderSecret are copied from
// eva-licence-server's internal/config/placeholders.go: change them together.
var placeholderMarkers = []string{
	"replace_with",
	"replace-with",
	"changeme",
	"change-me",
	"change_me",
	"change-in-prod",
	"dev-internal-secret",
	"mock-secret",
}

// CheckSecretEnv returns an error naming the variable (never the value) when it
// holds a placeholder. Only APP_ENV=dev is let through: an unset APP_ENV is strict.
func CheckSecretEnv(name string) error {
	if os.Getenv("APP_ENV") != "dev" && IsPlaceholderSecret(os.Getenv(name)) {
		return fmt.Errorf("%s is a placeholder: set a real secret", name)
	}
	return nil
}

// IsPlaceholderSecret reports whether v is a known placeholder rather than a
// real secret, or a ${VAR} reference that was never expanded. A marker counts
// only as a whole part of the value, so "exchange-merchant" is not mistaken
// for "change-me".
func IsPlaceholderSecret(v string) bool {
	if strings.Contains(v, "${") {
		return true
	}
	lower := strings.ToLower(v)
	for _, marker := range placeholderMarkers {
		if containsPart(lower, marker) {
			return true
		}
	}
	return false
}

// containsPart reports whether marker occurs in s with a boundary on both
// sides: the start or end of s, or one of - _ . / :
func containsPart(s, marker string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], marker)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(marker)
		if (start == 0 || isBoundary(s[start-1])) && (end == len(s) || isBoundary(s[end])) {
			return true
		}
		from = start + 1
	}
}

func isBoundary(c byte) bool {
	return c == '-' || c == '_' || c == '.' || c == '/' || c == ':'
}
