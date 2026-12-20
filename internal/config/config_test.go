package config

import (
	"testing"

	"github.com/magiconair/properties"
)

// The JWT secret comes from the environment (MODREPO_JWT_SECRET), never from a committed file.
func TestCommittedPropertiesHoldNoJWTSecret(t *testing.T) {
	files := []string{"application.properties", "../../tests/application_test.properties"}
	for _, f := range files {
		p := properties.MustLoadFile(f, properties.UTF8)
		if _, found := p.Get("jwt_secret"); found {
			t.Errorf("%s still has the key jwt_secret", f)
		}
	}
}
