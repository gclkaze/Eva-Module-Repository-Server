package utils

import "regexp"

var orgIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsValidOrgID reports whether s is an organization id as the platform's org-service writes it:
// a canonical lowercase UUID. The Wizard's personal workspace "0" is not one.
func IsValidOrgID(s string) bool { return orgIDRe.MatchString(s) }
