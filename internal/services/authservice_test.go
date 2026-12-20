package services

import (
	"strings"
	"testing"

	"github.com/magiconair/properties"
)

func newAuthServiceForTest() (*AuthService, error) {
	return NewAuthService(nil, nil, nil, properties.NewProperties())
}

func TestNewAuthServiceRefusesMissingSecret(t *testing.T) {
	t.Setenv(JWTSecretEnv, "")
	_, err := newAuthServiceForTest()
	if err == nil {
		t.Fatal("expected an error when the secret is unset")
	}
	if !strings.Contains(err.Error(), JWTSecretEnv) {
		t.Errorf("error should name %s, got: %v", JWTSecretEnv, err)
	}
}

func TestNewAuthServiceRefusesShortSecretWithoutLeakingIt(t *testing.T) {
	short := "too-short-secret"
	t.Setenv(JWTSecretEnv, short)
	_, err := newAuthServiceForTest()
	if err == nil {
		t.Fatal("expected an error for a short secret")
	}
	if strings.Contains(err.Error(), short) {
		t.Error("error must not contain the secret value")
	}
}

func TestNewAuthServiceAcceptsLongEnoughSecret(t *testing.T) {
	t.Setenv(JWTSecretEnv, strings.Repeat("x", MinJWTSecretLength))
	auth, err := newAuthServiceForTest()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if auth.GetJWTSecret() != strings.Repeat("x", MinJWTSecretLength) {
		t.Error("the secret was not taken from the environment")
	}
}
