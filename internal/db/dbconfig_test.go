package db

import (
	"strings"
	"testing"

	"github.com/magiconair/properties"
)

// The database settings come from MODREPO_DB_* with no properties file value for them.
func TestDatabaseConfigFromEnvironment(t *testing.T) {
	t.Setenv("MODREPO_DB_HOST", "db.example.test")
	t.Setenv("MODREPO_DB_PORT", "3307")
	t.Setenv("MODREPO_DB_NAME", "modrepo")
	t.Setenv("MODREPO_DB_USER", "modrepo_user")
	t.Setenv("MODREPO_DB_PASSWORD", "not-a-real-password")

	c := NewEvaModuleRepositoryDatabaseConfig()
	if err := c.LoadFromProperties(properties.NewProperties()); err != nil {
		t.Fatalf("settings from the environment alone were refused: %v", err)
	}
	conn := c.GetConnectionString()
	if !strings.Contains(conn, "@tcp(db.example.test:3307)/modrepo?") {
		t.Error("the connection string does not use MODREPO_DB_HOST, MODREPO_DB_PORT and MODREPO_DB_NAME")
	}
	if !strings.HasPrefix(conn, "modrepo_user:") {
		t.Error("the connection string does not use MODREPO_DB_USER")
	}
	if c.GetDBName() != "modrepo" {
		t.Errorf("database name = %q, want modrepo", c.GetDBName())
	}
}

// With no host anywhere the server does not start on some default host.
func TestDatabaseConfigWithoutHostIsRefused(t *testing.T) {
	t.Setenv("MODREPO_DB_HOST", "")
	t.Setenv("MODREPO_DB_NAME", "modrepo")
	t.Setenv("MODREPO_DB_USER", "modrepo_user")
	t.Setenv("MODREPO_DB_PASSWORD", "not-a-real-password")

	err := NewEvaModuleRepositoryDatabaseConfig().LoadFromProperties(properties.NewProperties())
	if err == nil || !strings.Contains(err.Error(), "MODREPO_DB_HOST") {
		t.Errorf("error = %v, want one naming MODREPO_DB_HOST", err)
	}
}
