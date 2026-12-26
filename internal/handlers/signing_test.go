package handlers

// Q8-13: accept hashes the stored release again and signs it.

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
)

func (f *integrityReleaseRepo) GetReleasesWithStatus(statusID uint) ([]models.ModuleRelease, error) {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.StatusID == statusID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *integrityReleaseRepo) SetSignature(id uint, signature string) error {
	r, _ := f.FindByID(id)
	r.Signature = signature
	return nil
}

// signingEnv is the integrity env with a throwaway signing key.
func signingEnv(t *testing.T, mod models.Module, srcRel string) (*integrityEnv, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	e := newIntegrityEnvFor(t, nil, mod, srcRel, linkedDevelopers())
	e.releases.SetSigningKey(priv)
	return e, pub
}

func verifies(pub ed25519.PublicKey, rel *models.ModuleRelease, channel, name string) bool {
	sig, err := base64.StdEncoding.DecodeString(rel.Signature)
	return err == nil && ed25519.Verify(pub, services.SignedMessage(channel, name, rel.Version, rel.Sha256), sig)
}

// The same literal is in eva-wizard's test, so the two message builders cannot drift.
func TestSignedMessage(t *testing.T) {
	got := string(services.SignedMessage("org:0b7f", "sampler", "1.2.0", "ABCD"))
	if want := "eva-module-v1\norg:0b7f\nsampler\n1.2.0\nabcd"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestAcceptSignsAGeneralRelease(t *testing.T) {
	e, pub := signingEnv(t, testModule(1, "alpha"), "dev/5/1")
	if code := e.suggest(t, "1.0.0"); code != 200 {
		t.Fatalf("suggest: %d", code)
	}
	if code := e.accept(t, "1"); code != 200 {
		t.Fatalf("accept: %d", code)
	}
	rel, _ := e.repo.FindByID(1)
	if !verifies(pub, rel, "general", "alpha") {
		t.Error("the accepted release has no valid signature of the General channel")
	}
	_, body := get(t, e.router, "/api/releases/1/release/1")
	if got := body["value"].(map[string]any)["signature"]; got != rel.Signature {
		t.Errorf("listed signature = %v, want the stored one", got)
	}
}

func TestAcceptSignsAnOrgReleaseWithItsOrg(t *testing.T) {
	e, pub := signingEnv(t, orgModule(1, "alpha", orgA), "orgs/"+orgA+"/1")
	e.repo.releases = []models.ModuleRelease{pendingRelease(1, "1.0.0")}
	// build its files through the service, as ChangeToPending does for an accepted release
	e.repo.releases[0].Status.Label = "canceled"
	if _, err := e.releases.ChangeToPendingModuleRelease(5, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.releases.AcceptOrgModuleRelease(services.Caller{OrgID: orgA, OrgRole: "admin"}, 1); err != nil {
		t.Fatal(err)
	}
	rel, _ := e.repo.FindByID(1)
	if !verifies(pub, rel, "org:"+orgA, "alpha") {
		t.Error("the accepted release has no valid signature of the org's channel")
	}
	if verifies(pub, rel, "general", "alpha") {
		t.Error("an org release's signature verifies as General")
	}
}

func TestAcceptRefusesAChangedFile(t *testing.T) {
	for name, change := range map[string]func(string) error{
		"changed": func(p string) error { return os.WriteFile(p, []byte("other"), 0o644) },
		"gone":    os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := signingEnv(t, testModule(1, "alpha"), "dev/5/1")
			if code := e.suggest(t, "1.0.0"); code != 200 {
				t.Fatalf("suggest: %d", code)
			}
			if err := change(e.distFiles()[0]); err != nil {
				t.Fatal(err)
			}
			code, body := send(e.router, "POST", "/api/supervise/accept/release/1", nil, nil)
			if code != 409 || !strings.Contains(body, "release_file_changed") {
				t.Errorf("accept: %d %s, want 409 release_file_changed", code, body)
			}
			rel, _ := e.repo.FindByID(1)
			if rel.Status.Label != "pending" || rel.Signature != "" {
				t.Errorf("the release is %q, signed %v; want pending and unsigned", rel.Status.Label, rel.Signature != "")
			}
		})
	}
}

func TestAcceptWithoutAKeyIsUnsigned(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	if code := e.suggest(t, "1.0.0"); code != 200 {
		t.Fatalf("suggest: %d", code)
	}
	if code := e.accept(t, "1"); code != 200 {
		t.Fatalf("accept: %d", code)
	}
	if rel, _ := e.repo.FindByID(1); rel.Signature != "" {
		t.Error("a release is signed without a key")
	}
	if _, _, err := e.releases.SignAcceptedReleases(); err == nil {
		t.Error("sign-releases without a key did not fail")
	}
}

func TestCancelAndToPendingClearTheSignature(t *testing.T) {
	for name, undo := range map[string]func(*services.ReleaseService) (uint, error){
		"cancel":  func(s *services.ReleaseService) (uint, error) { return s.CancelModuleRelease(5, 1) },
		"pending": func(s *services.ReleaseService) (uint, error) { return s.ChangeToPendingModuleRelease(5, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := signingEnv(t, testModule(1, "alpha"), "dev/5/1")
			e.suggest(t, "1.0.0")
			e.accept(t, "1")
			if _, err := undo(e.releases); err != nil {
				t.Fatal(err)
			}
			if rel, _ := e.repo.FindByID(1); rel.Signature != "" {
				t.Error("the signature is still there")
			}
		})
	}
}

// sign-releases signs what was accepted before the key, again after a rotation, and skips a changed file.
func TestSignAcceptedReleases(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	for i, version := range []string{"1.0.0", "1.1.0"} {
		e.suggest(t, version)
		e.accept(t, string(rune('1'+i)))
	}
	changed := e.distFiles()
	slices.Sort(changed) // 1.0.0 first
	if err := os.WriteFile(changed[1], []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, round := range []string{"first key", "rotated key"} {
		pub, priv, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		e.releases.SetSigningKey(priv)
		signed, skipped, err := e.releases.SignAcceptedReleases()
		if err != nil || signed != 1 || len(skipped) != 1 || skipped[0] != 2 {
			t.Fatalf("%s: signed %d, skipped %v, err %v; want 1 signed and release 2 skipped", round, signed, skipped, err)
		}
		first, _ := e.repo.FindByID(1)
		second, _ := e.repo.FindByID(2)
		if !verifies(pub, first, "general", "alpha") || second.Signature != "" {
			t.Errorf("%s: release 1 must be signed by the key and release 2 left unsigned", round)
		}
	}
}

func TestUnsignedNotice(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	e.suggest(t, "1.0.0")
	e.accept(t, "1")
	if line, err := e.releases.UnsignedNotice(); line != "" || err != nil {
		t.Errorf("without a key: %q, %v; want nothing", line, err)
	}
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	e.releases.SetSigningKey(priv)
	line, err := e.releases.UnsignedNotice()
	if err != nil || !strings.HasPrefix(line, "unsigned accepted releases: 1;") {
		t.Errorf("one unsigned: %q, %v", line, err)
	}
	if _, _, err := e.releases.SignAcceptedReleases(); err != nil {
		t.Fatal(err)
	}
	if line, err := e.releases.UnsignedNotice(); line != "" || err != nil {
		t.Errorf("all signed: %q, %v; want nothing", line, err)
	}
}

func TestSigningKeyFromEnv(t *testing.T) {
	t.Setenv(services.SigningKeyEnv, "")
	if key, err := services.SigningKeyFromEnv(); key != nil || err != nil {
		t.Errorf("unset: key %v, err %v; want neither", key != nil, err)
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		t.Setenv(services.SigningKeyEnv, bad)
		_, err := services.SigningKeyFromEnv()
		if err == nil || !strings.Contains(err.Error(), services.SigningKeyEnv) || strings.Contains(err.Error(), bad) {
			t.Errorf("a bad value: err %v, want one naming the variable and not the value", err)
		}
	}
}

// generate-signing-key writes two halves that belong together and never overwrites.
func TestGenerateSigningKey(t *testing.T) {
	dir := t.TempDir()
	private, public, err := services.GenerateSigningKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(private) != dir || filepath.Dir(public) != dir {
		t.Fatal("written outside the folder")
	}
	seed, _ := os.ReadFile(private)
	t.Setenv(services.SigningKeyEnv, string(seed))
	key, err := services.SigningKeyFromEnv()
	if err != nil || key == nil {
		t.Fatalf("the written key does not load: %v", err)
	}
	pub, _ := os.ReadFile(public)
	if base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != string(pub) {
		t.Error("the public half does not belong to the private one")
	}
	if _, _, err := services.GenerateSigningKey(dir); err == nil {
		t.Error("an existing key was overwritten")
	}
}
