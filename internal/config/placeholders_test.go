package config

import "testing"

func TestIsPlaceholderSecret(t *testing.T) {
	for _, v := range []string{
		"REPLACE_WITH_A_RANDOM_SECRET_OF_40_CHARS",
		"replace-with-a-secret",
		"changeme",
		"change-me",
		"my_change_me_value",
		"x-change-in-prod",
		"dev-internal-secret",
		"mock-secret",
		"${MODREPO_JWT_SECRET}",
	} {
		if !IsPlaceholderSecret(v) {
			t.Errorf("want %q taken for a placeholder", v)
		}
	}
	for _, v := range []string{"", "exchange-merchant", "k3J9vQ2mPz7Lw8Rt5Yb1Nc6Hd4Fg0SaX"} {
		if IsPlaceholderSecret(v) {
			t.Errorf("want %q taken for a real value", v)
		}
	}
}
