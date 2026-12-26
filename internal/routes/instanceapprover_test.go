package routes_test

// A dedicated instance's release decision needs its approver's login token, verified by licence-server's instance
// gateway; a claimed role counts for nothing. The shared Wizard's call is as before.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

func TestInstanceApprover(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := path.Base(r.URL.Path)
		if r.Header.Get("X-Internal-Secret") != instanceSecret || r.URL.Path != "/internal/orgs/"+orgUUID+"/approvers/"+user {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Header.Get("X-User-Token") != "admins-token" || user != "u-admin" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"userId":"u-admin","role":"admin"}`))
	}))
	defer gateway.Close()

	sum := sha256.Sum256([]byte(instanceSecret))
	creds := memoryCredentials{"eva-i-a": models.InstanceCredential{InstanceID: "eva-i-a", OrgID: orgUUID, SecretHash: hex.EncodeToString(sum[:])}}
	engine := func(url string) *gin.Engine {
		t.Setenv(middleware.InstanceGatewayURLEnv, url)
		approver := middleware.InstanceApprover()
		return routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {
			api.POST("/decide", approver, func(c *gin.Context) {
				c.String(http.StatusOK, c.GetString(middleware.OrgRoleContextKey)+" "+c.GetString(middleware.OrgContextKey))
			})
		}, creds.OrgBySecretHash)
	}
	send := func(r *gin.Engine, secret, user, token string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, routes.APIGroup+"/decide", nil)
		req.Header.Set("X-Internal-Secret", secret)
		req.Header.Set("X-Org-ID", orgUUID)
		req.Header.Set("X-Org-Role", "owner")
		req.Header.Set("X-User-ID", user)
		if token != "" {
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	r := engine(gateway.URL)
	for name, c := range map[string]struct {
		user, token string
		want        int
	}{
		"a claimed owner without a token": {"u-admin", "", http.StatusForbidden},
		"a non-admin's token":             {"u-member", "admins-token", http.StatusForbidden},
		"another token":                   {"u-admin", "made-up", http.StatusForbidden},
		"an admin's token":                {"u-admin", "admins-token", http.StatusOK},
	} {
		code, body := send(r, instanceSecret, c.user, c.token)
		if code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
		if code == http.StatusOK && body != "admin "+orgUUID {
			t.Errorf("%s: the role and org are %q, want the gateway's", name, body)
		}
	}
	if code, body := send(r, internalSecret, "u-1", ""); code != http.StatusOK || body != "owner "+orgUUID {
		t.Errorf("the shared Wizard: %d %q", code, body)
	}
	if code, _ := send(engine(""), instanceSecret, "u-admin", "admins-token"); code != http.StatusServiceUnavailable {
		t.Errorf("no gateway URL: %d, want 503", code)
	}
}
