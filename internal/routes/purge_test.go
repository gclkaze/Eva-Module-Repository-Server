package routes_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

// MODREPO-PURGE: the purge routes are on the internal engine and need the internal secret
func purgeEngine() *gin.Engine {
	r := routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {})
	routes.AddPurgeRoutes(r, internalSecret, handlers.NewPurgeHandler(nil))
	return r
}

func purgePost(r *gin.Engine, route string, secret string, body string) int {
	req := httptest.NewRequest(http.MethodPost, "/internal/purge/"+route, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Caller", "purge")
	if secret != "" {
		req.Header.Set("X-Internal-Secret", secret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func TestPurgeRoutesNeedTheInternalSecret(t *testing.T) {
	r := purgeEngine()
	body := `{"purgeId":"p1","owner":{"type":"team","id":"t1"}}`
	for _, route := range []string{"prepare", "delete"} {
		for name, secret := range map[string]string{"no secret": "", "wrong secret": "wrong"} {
			if got := purgePost(r, route, secret, body); got != http.StatusUnauthorized {
				t.Errorf("purge/%s with %s: want 401, got %d", route, name, got)
			}
		}
		// the right secret reaches the handler (an invalid body is its 400, a team needs no service)
		if got := purgePost(r, route, internalSecret, "{"); got != http.StatusBadRequest {
			t.Errorf("purge/%s with the secret and a bad body: want 400, got %d", route, got)
		}
		if got := purgePost(r, route, internalSecret, body); got != http.StatusOK {
			t.Errorf("purge/%s with the secret, a team: want 200, got %d", route, got)
		}
	}
}
