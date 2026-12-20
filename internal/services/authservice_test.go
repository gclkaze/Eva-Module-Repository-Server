package services

import (
	"strings"
	"testing"
)

func TestJWTSecretFromEnvRefusesMissingSecret(t *testing.T) {
	t.Setenv(JWTSecretEnv, "")
	_, err := JWTSecretFromEnv()
	if err == nil {
		t.Fatal("expected an error when the secret is unset")
	}
	if !strings.Contains(err.Error(), JWTSecretEnv) {
		t.Errorf("error should name %s, got: %v", JWTSecretEnv, err)
	}
}

func TestJWTSecretFromEnvRefusesShortSecretWithoutLeakingIt(t *testing.T) {
	short := "too-short-secret"
	t.Setenv(JWTSecretEnv, short)
	_, err := JWTSecretFromEnv()
	if err == nil {
		t.Fatal("expected an error for a short secret")
	}
	if strings.Contains(err.Error(), short) {
		t.Error("error must not contain the secret value")
	}
}

func TestJWTSecretFromEnvAcceptsLongEnoughSecret(t *testing.T) {
	want := strings.Repeat("x", MinJWTSecretLength)
	t.Setenv(JWTSecretEnv, want)
	got, err := JWTSecretFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Error("the secret was not taken from the environment")
	}
}
