package routes_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

const internalSecret = "unit-test-internal-secret-0123456789"
const probePath = routes.APIGroup + routes.ModulesGroup + routes.ModuleLatestEndpoint

// internalEngine is the real internal engine with one probe route that reports the org the middleware found
func internalEngine() *gin.Engine {
	return routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {
		api.GET(routes.ModulesGroup+routes.ModuleLatestEndpoint, func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"org": c.GetUint(middleware.OrgContextKey)})
		})
	})
}

func internalGet(r *gin.Engine, headers map[string]string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest(http.MethodGet, probePath, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestInternalPortNeedsTheSecret(t *testing.T) {
	r := internalEngine()
	for _, tc := range []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"no secret", map[string]string{}, http.StatusUnauthorized},
		{"wrong secret", map[string]string{"X-Internal-Secret": "wrong"}, http.StatusUnauthorized},
		{"org without the secret", map[string]string{"X-Org-ID": "7"}, http.StatusUnauthorized},
		{"right secret", map[string]string{"X-Internal-Secret": internalSecret}, http.StatusOK},
	} {
		if got := internalGet(r, tc.headers).Code; got != tc.want {
			t.Errorf("internal port, %s: want %d, got %d", tc.name, tc.want, got)
		}
	}
}

func TestInternalPortTakesTheOrgFromTheHeader(t *testing.T) {
	r := internalEngine()
	w := internalGet(r, map[string]string{"X-Internal-Secret": internalSecret, "X-Org-ID": "7"})
	var body struct{ Org uint }
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusOK || body.Org != 7 {
		t.Errorf("secret + X-Org-ID 7: want 200 and org 7, got %d and org %d", w.Code, body.Org)
	}
	w = internalGet(r, map[string]string{"X-Internal-Secret": internalSecret})
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusOK || body.Org != 0 {
		t.Errorf("secret without X-Org-ID: want 200 and no org, got %d and org %d", w.Code, body.Org)
	}
	for _, bad := range []string{"abc", "0", "-1"} {
		if got := internalGet(r, map[string]string{"X-Internal-Secret": internalSecret, "X-Org-ID": bad}).Code; got != http.StatusBadRequest {
			t.Errorf("X-Org-ID %q: want 400, got %d", bad, got)
		}
	}
}

// the internal path has no login: an account that must change its password is refused on the public port (403)
// and does not matter on the internal one
func TestInternalPathBypassesMustChangePassword(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addUser(t)
	_, tokens := e.login(t, userEmail, userPassword)
	markMustChangePassword(e.accounts.byEmail[userEmail])
	if got := e.getProtected(tokens.AccessToken); got != http.StatusForbidden {
		t.Fatalf("public port, must-change account: want 403, got %d", got)
	}
	if got := internalGet(internalEngine(), map[string]string{"X-Internal-Secret": internalSecret}).Code; got != http.StatusOK {
		t.Errorf("internal port with the secret and no login: want 200, got %d", got)
	}
}

func TestInternalPort(t *testing.T) {
	for in, want := range map[string]string{":8110": ":9110", "127.0.0.1:33380": "127.0.0.1:34380"} {
		if got, err := routes.InternalPort(in); err != nil || got != want {
			t.Errorf("InternalPort(%s): want %s, got %s (%v)", in, want, got, err)
		}
	}
	if _, err := routes.InternalPort("8110"); err == nil {
		t.Errorf("InternalPort(8110) without a colon: want an error")
	}
}

func TestInternalSecretFromEnvNeedsAStrongValue(t *testing.T) {
	t.Setenv(middleware.InternalSecretEnv, "short")
	if got := middleware.InternalSecretFromEnv(); got != "" {
		t.Errorf("a short secret: want none (no internal port), got one")
	}
	t.Setenv(middleware.InternalSecretEnv, internalSecret)
	if got := middleware.InternalSecretFromEnv(); got != internalSecret {
		t.Errorf("a long enough secret: want it returned")
	}
}

// the public port never reads X-Org-ID and never uses the internal-secret middleware: only the files
// of the internal port may mention them
func TestPublicCodeNeverReadsTheOrgHeader(t *testing.T) {
	allowed := map[string][]string{
		"X-Org-ID":      {"internal/middleware/internal.go"},
		"InternalAuth(": {"internal/middleware/internal.go", "internal/routes/internal.go"},
	}
	filepath.Walk("../..", func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, _ := os.ReadFile(p)
		rel := filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(p), "../../"))
		for needle, files := range allowed {
			if !strings.Contains(string(src), needle) {
				continue
			}
			ok := false
			for _, f := range files {
				ok = ok || f == rel
			}
			if !ok {
				t.Errorf("%s mentions %s: only the internal port's files may", rel, needle)
			}
		}
		return nil
	})
}

func TestDeveloperGetsTheOrgLink(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addAdmin(t)
	_, admin := e.login(t, "admin.person@example.com", userPassword)

	body := map[string]any{"email": developerEmail, "handle": "orgdev", "firstName": "Dev", "lastName": "Person", "temporaryPassword": temporaryPassword, "orgId": 7}
	if w := e.postWithToken(createDeveloperPath, admin.AccessToken, body); w.Code != http.StatusCreated {
		t.Fatalf("create a developer with an org: want 201, got %d", w.Code)
	}
	if w := e.createDeveloper(admin.AccessToken, "plain."+developerEmail, "plaindev"); w.Code != http.StatusCreated {
		t.Fatalf("create a developer without an org: want 201, got %d", w.Code)
	}
	if got := len(e.developers.created); got != 2 {
		t.Fatalf("developers created: want 2, got %d", got)
	}
	if got := orgOf(e.developers.created[0]); got != 7 {
		t.Errorf("developer created with orgId 7: want org link 7, got %d", got)
	}
	if got := orgOf(e.developers.created[1]); got != 0 {
		t.Errorf("developer created without orgId: want no org link (0), got %d", got)
	}
}

// orgOf reads the org link through the developer's JSON, so this file compiles on a develop without the field
func orgOf(d *models.Developer) uint {
	b, _ := json.Marshal(d)
	var m struct {
		OrgID uint `json:"org_id"`
	}
	_ = json.Unmarshal(b, &m)
	return m.OrgID
}
