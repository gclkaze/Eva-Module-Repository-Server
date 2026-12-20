package utils

import (
	"strings"

	"golang.org/x/mod/semver"
)

// HighestVersionIndex answers the index of the highest semver in versions (with or without a leading v), -1 if empty.
func HighestVersionIndex(versions []string) int {
	best := -1
	for i, v := range versions {
		if best == -1 || semver.Compare(withV(v), withV(versions[best])) > 0 {
			best = i
		}
	}
	return best
}

func withV(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}
