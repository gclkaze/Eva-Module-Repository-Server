package handlers

// Q8-13: a developer with a registered key signs module.tar.gz; suggest and accept check it.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
)

func (f fakeDeveloperRepo) FindByUserAccountID(id uint) (*models.Developer, error) {
	for _, d := range f.devs {
		if d.UserID == id {
			return &d, nil
		}
	}
	return nil, nil
}

// developer is one developer record: developer id, account id, organization and registered key.
func developer(id, account uint, org, key string) models.Developer {
	d := models.Developer{UserID: account, OrgID: org, SigningPublicKey: key}
	d.ID = id
	return d
}

// The account id and the developer id differ: the developer of the account is used, not the one with that id.
func TestOrgReleaseUsesTheDeveloperOfTheAccount(t *testing.T) {
	public, priv := devKey(t)
	devs := map[uint]models.Developer{60: developer(60, 6, orgA, public), 6: developer(6, 99, orgB, "")}
	e := newIntegrityEnvFor(t, nil, orgModule(1, "alpha", orgA), "orgs/"+orgA+"/1", devs)
	file := []byte("the module package")
	if err := os.WriteFile(filepath.Join(e.devCopy, "module.tar.gz"), file, 0o644); err != nil {
		t.Fatal(err)
	}
	suggest := func(signature string) (int, string) {
		form := url.Values{"modId": {"1"}, "version": {"1.0.0"}, "developerSignature": {signature}}
		return send(e.router, "POST", "/api/as/modules/suggest", map[string]string{"X-Test-User": "6"}, form)
	}
	if code, body := suggest(""); code != 422 || !strings.Contains(body, "developer_signature_required") {
		t.Fatalf("unsigned: %d %s, want 422 developer_signature_required", code, body)
	}
	if code, body := suggest(devSignature(priv, "1.0.0", file)); code != 200 {
		t.Fatalf("signed: %d %s", code, body)
	}
	if rel, _ := e.repo.FindByID(1); rel.CreatorID != 60 {
		t.Errorf("creator = %d, want the account's developer 60", rel.CreatorID)
	}
	code, body := send(e.router, "POST", "/internal/api/org/accept/release/1", map[string]string{"X-Org-ID": orgA, "X-Org-Role": "admin"}, nil)
	if code != 200 {
		t.Errorf("accept: %d %s", code, body)
	}
}

func (f fakeDeveloperRepo) SetSigningKey(id uint, key string, replace bool) (bool, error) {
	d, ok := f.devs[id]
	if !ok || (!replace && d.SigningPublicKey != "") {
		return false, nil
	}
	d.SigningPublicKey = key
	f.devs[id] = d
	return true, nil
}

// devKey is a throwaway developer key: the public half as it is registered, and the private one.
func devKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pub), priv
}

func devSignature(priv ed25519.PrivateKey, version string, file []byte) string {
	sum := sha256.Sum256(file)
	msg := services.DeveloperMessage("alpha", version, hex.EncodeToString(sum[:]))
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg))
}

// devEnv is the integrity env whose module holds module.tar.gz; the owner (account 5) has publicKey.
func devEnv(t *testing.T, publicKey string) (*integrityEnv, map[uint]models.Developer, []byte) {
	t.Helper()
	devs := map[uint]models.Developer{5: developer(5, 5, "", publicKey)}
	e := newIntegrityEnvFor(t, nil, testModule(1, "alpha"), "dev/0/1", devs)
	file := []byte("the module package")
	if err := os.WriteFile(filepath.Join(e.devCopy, "module.tar.gz"), file, 0o644); err != nil {
		t.Fatal(err)
	}
	return e, devs, file
}

func (e *integrityEnv) suggestSigned(version, signature string) (int, string) {
	form := url.Values{"modId": {"1"}, "version": {version}, "developerSignature": {signature}}
	return send(e.router, "POST", "/api/modules/suggest", nil, form)
}

func (e *integrityEnv) acceptBody() (int, string) {
	return send(e.router, "POST", "/api/supervise/accept/release/1", nil, nil)
}

// The same literal belongs in EMM's test, so the two message builders cannot drift.
func TestDeveloperMessage(t *testing.T) {
	got := string(services.DeveloperMessage("sampler", "1.2.0", "ABCD"))
	if want := "eva-module-dev-v1\nsampler\n1.2.0\nabcd"; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestSuggestChecksTheDeveloperSignature(t *testing.T) {
	public, priv := devKey(t)
	_, other := devKey(t)
	file := []byte("the module package")
	for name, c := range map[string]struct{ signature, code string }{
		"missing":       {"", "developer_signature_required"},
		"not base64":    {"%%%", "developer_signature_invalid"},
		"another key":   {devSignature(other, "1.0.0", file), "developer_signature_invalid"},
		"other version": {devSignature(priv, "1.0.1", file), "developer_signature_invalid"},
		"other file":    {devSignature(priv, "1.0.0", []byte("x")), "developer_signature_invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			e, _, _ := devEnv(t, public)
			code, body := e.suggestSigned("1.0.0", c.signature)
			if code != http.StatusUnprocessableEntity || !strings.Contains(body, c.code) {
				t.Errorf("suggest: %d %s, want 422 %s", code, body, c.code)
			}
			if len(e.repo.releases) != 0 || len(e.distFiles()) != 0 {
				t.Error("a refused suggest left a release behind")
			}
		})
	}
	t.Run("no module.tar.gz", func(t *testing.T) {
		e, _, _ := devEnv(t, public)
		os.Remove(filepath.Join(e.devCopy, "module.tar.gz"))
		if code, body := e.suggestSigned("1.0.0", devSignature(priv, "1.0.0", file)); code != 422 || !strings.Contains(body, "developer_signature_invalid") {
			t.Errorf("suggest: %d %s, want 422 developer_signature_invalid", code, body)
		}
	})
	t.Run("good", func(t *testing.T) {
		e, _, _ := devEnv(t, public)
		if code, body := e.suggestSigned("1.0.0", devSignature(priv, "1.0.0", file)); code != 200 {
			t.Fatalf("suggest: %d %s", code, body)
		}
		if code, body := e.acceptBody(); code != 200 {
			t.Fatalf("accept: %d %s", code, body)
		}
	})
}

func TestAcceptChecksTheDeveloperSignatureAgain(t *testing.T) {
	public, priv := devKey(t)
	newPublic, _ := devKey(t)
	refused := func(t *testing.T, e *integrityEnv, want string) {
		t.Helper()
		code, body := e.acceptBody()
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, want) {
			t.Errorf("accept: %d %s, want 422 %s", code, body, want)
		}
		if rel, _ := e.repo.FindByID(1); rel.Status.Label != "pending" {
			t.Errorf("the release is %q, want pending", rel.Status.Label)
		}
	}

	t.Run("key registered after suggest", func(t *testing.T) {
		e, devs, _ := devEnv(t, "")
		if code, body := e.suggestSigned("1.0.0", ""); code != 200 {
			t.Fatalf("suggest: %d %s", code, body)
		}
		devs[5] = developer(5, 5, "", public)
		refused(t, e, "developer_signature_required")
	})
	t.Run("key replaced after suggest", func(t *testing.T) {
		e, devs, file := devEnv(t, public)
		if code, body := e.suggestSigned("1.0.0", devSignature(priv, "1.0.0", file)); code != 200 {
			t.Fatalf("suggest: %d %s", code, body)
		}
		devs[5] = developer(5, 5, "", newPublic)
		refused(t, e, "developer_signature_invalid")
	})
	// back to pending builds the dist from the folder as it is now: a swapped package is caught
	t.Run("package swapped", func(t *testing.T) {
		e, _, file := devEnv(t, public)
		e.suggestSigned("1.0.0", devSignature(priv, "1.0.0", file))
		if code, body := e.acceptBody(); code != 200 {
			t.Fatalf("accept: %d %s", code, body)
		}
		os.WriteFile(filepath.Join(e.devCopy, "module.tar.gz"), []byte("swapped"), 0o644)
		if _, err := e.releases.ChangeToPendingModuleRelease(5, 1); err != nil {
			t.Fatal(err)
		}
		refused(t, e, "developer_signature_invalid")
	})
}

func TestWithoutADeveloperKeyNothingChanges(t *testing.T) {
	e, _, _ := devEnv(t, "")
	if code, body := e.suggestSigned("1.0.0", "not even base64"); code != 200 {
		t.Fatalf("suggest: %d %s", code, body)
	}
	if code, body := e.acceptBody(); code != 200 {
		t.Fatalf("accept: %d %s", code, body)
	}
	if rel, _ := e.repo.FindByID(1); rel.DeveloperSignature != "" {
		t.Error("a signature is stored for a developer without a key")
	}
}

func TestRegisterAndReplaceTheDeveloperKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	devs := map[uint]models.Developer{5: developer(5, 5, "", "")}
	users := services.NewUserService(fakeDeveloperRepo{devs: devs}, fakeAccountRepo{}, nil, nil, properties.NewProperties())
	r := gin.New()
	r.POST("/key", asUser((&AuthHandler{userService: users}).RegisterDeveloperKey))
	r.POST("/admin/:userId", NewSuperviseHandler(users).SetDeveloperKey)
	first, _ := devKey(t)
	second, _ := devKey(t)

	post := func(path, key string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"publicKey":"`+key+`"}`))
		req.Header.Set("X-Test-User", "5")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, body := post("/key", "c2hvcnQ="); code != 400 || !strings.Contains(body, "developer_key_invalid") {
		t.Errorf("a short key: %d %s", code, body)
	}
	if code, body := post("/key", first); code != 200 || devs[5].SigningPublicKey != first {
		t.Fatalf("first key: %d %s", code, body)
	}
	if code, body := post("/key", second); code != 409 || !strings.Contains(body, "developer_key_exists") || devs[5].SigningPublicKey != first {
		t.Errorf("a second key: %d %s", code, body)
	}
	if code, body := post("/admin/5", second); code != 200 || devs[5].SigningPublicKey != second {
		t.Errorf("admin replace: %d %s", code, body)
	}
	if code, _ := post("/admin/9", second); code != 404 {
		t.Errorf("unknown developer: %d, want 404", code)
	}
}
