package server

import (
	"strings"
	"testing"
)

// Start-up without MODREPO_JWT_SECRET must be refused with an error naming the variable, before any
// database is touched. db_port=1 is a closed local port, so a start that goes on fails on the database
// instead and this assertion fails.
func TestStartRefusedWithoutJWTSecret(t *testing.T) {
	t.Setenv("MODREPO_JWT_SECRET", "")
	props := map[string]string{
		"db_hostname": "127.0.0.1",
		"db_port":     "1",
		"db_name":     "startup_test",
		"db_username": "u",
		"db_password": "p",
	}
	s := NewEvaModuleRepositoryServer()
	err := s.InitializeWithPropertiesMap(&props)
	if err == nil {
		t.Fatal("expected start to be refused without MODREPO_JWT_SECRET, got no error")
	}
	if !strings.Contains(err.Error(), "MODREPO_JWT_SECRET") {
		t.Errorf("expected the error to name MODREPO_JWT_SECRET, got: %v", err)
	}
}
