package routes_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

const licenceSecret = "unit-test-licence-secret-0123456789abc"

// MODREPO-PURGE: the purge routes are on the internal engine and take the licence server's secret only
func purgeEngine() *gin.Engine {
	r := routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {
		api.GET("/probe", func(c *gin.Context) { c.Status(http.StatusOK) })
	})
	routes.AddPurgeRoutes(r, licenceSecret, handlers.NewPurgeHandler(nil))
	return r
}

func secretCall(r *gin.Engine, method string, path string, secret string, body string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Caller", "purge")
	if secret != "" {
		req.Header.Set("X-Internal-Secret", secret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestPurgeRoutesTakeTheLicenceSecretOnly(t *testing.T) {
	r := purgeEngine()
	body := `{"purgeId":"p1","owner":{"type":"team","id":"t1"}}`
	for _, route := range []string{"prepare", "delete"} {
		path := "/internal/purge/" + route
		// the Wizard's internal secret is refused like a wrong one
		for name, secret := range map[string]string{"no secret": "", "wrong secret": "wrong", "the internal secret": internalSecret} {
			if got := secretCall(r, http.MethodPost, path, secret, body); got != http.StatusUnauthorized {
				t.Errorf("purge/%s with %s: want 401, got %d", route, name, got)
			}
		}
		// the licence secret reaches the handler (an invalid body is its 400, a team needs no service)
		if got := secretCall(r, http.MethodPost, path, licenceSecret, "{"); got != http.StatusBadRequest {
			t.Errorf("purge/%s with the licence secret and a bad body: want 400, got %d", route, got)
		}
		if got := secretCall(r, http.MethodPost, path, licenceSecret, body); got != http.StatusOK {
			t.Errorf("purge/%s with the licence secret, a team: want 200, got %d", route, got)
		}
	}
}

// the other internal routes stay on the internal secret: the licence secret does not open them
func TestOtherInternalRoutesRefuseTheLicenceSecret(t *testing.T) {
	r := purgeEngine()
	for secret, want := range map[string]int{internalSecret: http.StatusOK, licenceSecret: http.StatusUnauthorized} {
		if got := secretCall(r, http.MethodGet, routes.APIGroup+"/probe", secret, ""); got != want {
			t.Errorf("an internal route: want %d, got %d", want, got)
		}
	}
}

func TestLicenceSecretFromEnvNeedsAStrongValue(t *testing.T) {
	t.Setenv(middleware.LicenceSecretEnv, "short")
	if middleware.LicenceSecretFromEnv() != "" {
		t.Errorf("a short secret: want none (no purge routes), got one")
	}
	t.Setenv(middleware.LicenceSecretEnv, licenceSecret)
	if middleware.LicenceSecretFromEnv() != licenceSecret {
		t.Errorf("a long enough secret: want it returned")
	}
}
