package tests

import (
	"strings"
	"testing"
)

// The test setup must refuse a database whose name does not contain _test, because CleanDB drops tables.
func TestSetupRefusesDatabaseWithoutTestInName(t *testing.T) {
	t.Setenv("MODREPO_DB_NAME", "eva_modules")
	_, err := writeTestProperties()
	if err == nil {
		t.Fatal("writeTestProperties accepted MODREPO_DB_NAME=eva_modules, want a refusal")
	}
	if !strings.Contains(err.Error(), "MODREPO_DB_NAME") || !strings.Contains(err.Error(), "_test") {
		t.Fatalf("refusal must name MODREPO_DB_NAME and _test, got: %v", err)
	}
}
