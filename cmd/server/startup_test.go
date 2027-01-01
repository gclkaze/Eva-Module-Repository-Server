package server

import (
	"strings"
	"testing"
)

// startError starts the server with no database: db_port=1 is a closed local port, so a start that gets
// past the secret checks fails on the database instead.
func startError(t *testing.T) error {
	t.Helper()
	props := map[string]string{
		"db_hostname": "127.0.0.1",
		"db_port":     "1",
		"db_name":     "startup_test",
		"db_username": "u",
		"db_password": "p",
	}
	return NewEvaModuleRepositoryServer().InitializeWithPropertiesMap(&props)
}

// Start-up without MODREPO_JWT_SECRET must be refused with an error naming the variable, before any
// database is touched.
func TestStartRefusedWithoutJWTSecret(t *testing.T) {
	for _, appEnv := range []string{"", "staging", "dev"} {
		t.Setenv("APP_ENV", appEnv)
		t.Setenv("MODREPO_JWT_SECRET", "")
		err := startError(t)
		if err == nil {
			t.Fatalf("APP_ENV=%q: expected start to be refused without MODREPO_JWT_SECRET, got no error", appEnv)
		}
		if !strings.Contains(err.Error(), "MODREPO_JWT_SECRET") {
			t.Errorf("APP_ENV=%q: expected the error to name MODREPO_JWT_SECRET, got: %v", appEnv, err)
		}
	}
}

// A placeholder secret of any length stops the start unless APP_ENV=dev; the error names the variable only.
func TestStartRefusedWithPlaceholderSecret(t *testing.T) {
	const placeholder = "REPLACE_WITH_A_RANDOM_SECRET_OF_40_CHARS"
	names := []string{"MODREPO_JWT_SECRET", "MODREPO_INTERNAL_SECRET", "MODREPO_LICENCE_SECRET", "MODREPO_DB_PASSWORD"}
	for _, name := range names {
		for _, appEnv := range []string{"", "staging", "dev"} {
			t.Run(name+"/APP_ENV="+appEnv, func(t *testing.T) {
				t.Setenv("APP_ENV", appEnv)
				for _, other := range names {
					t.Setenv(other, "")
				}
				t.Setenv("MODREPO_JWT_SECRET", strings.Repeat("s", 40))
				t.Setenv(name, placeholder)

				err := startError(t)
				if err == nil {
					t.Fatal("expected an error: there is no database")
				}
				if strings.Contains(err.Error(), placeholder) {
					t.Error("the error shows the value")
				}
				refused := strings.Contains(err.Error(), name) && strings.Contains(err.Error(), "placeholder")
				if appEnv == "dev" && refused {
					t.Errorf("dev must accept a placeholder, got: %v", err)
				}
				if appEnv != "dev" && !refused {
					t.Errorf("expected the start to be refused naming %s, got: %v", name, err)
				}
			})
		}
	}
}
