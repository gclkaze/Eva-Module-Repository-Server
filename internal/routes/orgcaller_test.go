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
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

// Q8-08-S2: the internal engine hands the Wizard's role and user to the handlers, and refuses a role it does not know.

func orgCallerEngine() *gin.Engine {
	return routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {
		api.GET("/probe", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"role": c.GetString(middleware.OrgRoleContextKey), "user": c.GetString(middleware.OrgUserContextKey)})
		})
	})
}

func orgCallerGet(r *gin.Engine, headers map[string]string) (int, map[string]string) {
	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+"/probe", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestInternalEngineHandsOverRoleAndUser(t *testing.T) {
	r := orgCallerEngine()
	code, body := orgCallerGet(r, map[string]string{"X-Internal-Secret": internalSecret, "X-Org-Role": "admin", "X-User-ID": "u-123"})
	if code != http.StatusOK || body["role"] != "admin" || body["user"] != "u-123" {
		t.Errorf("secret + role admin + user u-123: want 200, admin, u-123, got %d %v", code, body)
	}
	for _, role := range []string{"owner", "member", ""} {
		if code, body := orgCallerGet(r, map[string]string{"X-Internal-Secret": internalSecret, "X-Org-Role": role}); code != http.StatusOK || body["role"] != role {
			t.Errorf("role %q: want 200 and that role, got %d %v", role, code, body)
		}
	}
	for _, role := range []string{"root", "Admin", "superuser"} {
		if code, _ := orgCallerGet(r, map[string]string{"X-Internal-Secret": internalSecret, "X-Org-Role": role}); code != http.StatusBadRequest {
			t.Errorf("role %q: want 400, got %d", role, code)
		}
	}
	// a role without the secret is no credential
	if code, _ := orgCallerGet(r, map[string]string{"X-Org-Role": "admin", "X-User-ID": "u-123"}); code != http.StatusUnauthorized {
		t.Errorf("role without the secret: want 401, got %d", code)
	}
}

// the public port never reads the role or user headers, and the organization approval handlers are wired on the internal engine only
func TestPublicCodeNeverReadsTheOrgRoleHeader(t *testing.T) {
	allowed := map[string][]string{
		"X-Org-Role":       {"internal/middleware/orgcaller.go"},
		"OrgCaller(":       {"internal/middleware/orgcaller.go", "internal/routes/internal.go"},
		"AcceptOrgRelease": {"internal/handlers/releasehandler.go", "internal/routes/router.go"},
		"RejectOrgRelease": {"internal/handlers/releasehandler.go", "internal/routes/router.go"},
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
	// router.go wires the approval routes in addInternalRoutes, which only the internal engine uses
	src, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	i := strings.Index(text, "func (router *EvaModuleRepositoryRouter) addInternalRoutes")
	if i < 0 || strings.Count(text, "AcceptOrgRelease") != 1 || strings.Index(text, "AcceptOrgRelease") < i {
		t.Error("router.go: AcceptOrgRelease must appear once, inside addInternalRoutes")
	}
	// the pending-releases list is wired there too, so the public port answers 404 for it
	if strings.Count(text, "PendingOrgReleases") != 1 || strings.Index(text, "PendingOrgReleases") < i {
		t.Error("router.go: PendingOrgReleases must appear once, inside addInternalRoutes")
	}
	if strings.Count(text, "NewInternalEngine(secret, router.addInternalRoutes, instances.OrgBySecretHash)") != 1 {
		t.Error("router.go: the internal engine must be built with addInternalRoutes")
	}
}
