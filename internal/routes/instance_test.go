package routes_test

// INSTANCE-MODREPO-SECRET: a dedicated instance's own secret opens the Wizard's routes for its organization and the
// General channel only; licence-server registers and removes it with its own secret.

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

const (
	instanceSecret = "a-made-up-instance-secret-0123456789"
	otherOrgUUID   = "33333333-3333-4333-8333-333333333333"
)

type memoryCredentials map[string]models.InstanceCredential

func (m memoryCredentials) Put(c models.InstanceCredential) error { m[c.InstanceID] = c; return nil }
func (m memoryCredentials) Delete(id string) error                { delete(m, id); return nil }
func (m memoryCredentials) DeleteByOrg(org string) error {
	for id, c := range m {
		if c.OrgID == org {
			delete(m, id)
		}
	}
	return nil
}
func (m memoryCredentials) OrgBySecretHash(hash string) (string, error) {
	for _, c := range m {
		if c.SecretHash == hash {
			return c.OrgID, nil
		}
	}
	return "", nil
}

func TestInstanceSecret(t *testing.T) {
	creds := memoryCredentials{}
	r := routes.NewInternalEngine(internalSecret, func(api *gin.RouterGroup) {
		api.GET("/probe", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"org": c.GetString(middleware.OrgContextKey)})
		})
	}, creds.OrgBySecretHash)
	routes.AddPurgeRoutes(r, licenceSecret, handlers.NewPurgeHandler(nil))
	routes.AddInstanceCredentialRoutes(r, licenceSecret, handlers.NewInstanceCredentialHandler(creds))

	send := func(method, path, secret, org, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Internal-Secret", secret)
		if org != "" {
			req.Header.Set("X-Org-ID", org)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	probe := routes.APIGroup + "/probe"
	sum := sha256.Sum256([]byte(instanceSecret))
	register := `{"orgId":"` + orgUUID + `","secretSha256":"` + hex.EncodeToString(sum[:]) + `"}`
	const route = "/internal/instance-credentials/eva-i-a"

	if got := send(http.MethodGet, probe, instanceSecret, orgUUID, ""); got != http.StatusUnauthorized {
		t.Errorf("before registration: want 401, got %d", got)
	}
	for name, secret := range map[string]string{"the internal secret": internalSecret, "an instance secret": instanceSecret} {
		if got := send(http.MethodPut, route, secret, "", register); got != http.StatusUnauthorized {
			t.Errorf("register with %s: want 401, got %d", name, got)
		}
	}
	if got := send(http.MethodPut, route, licenceSecret, "", register); got != http.StatusNoContent {
		t.Fatalf("register: want 204, got %d", got)
	}
	for _, c := range []struct {
		name, org string
		want      int
	}{{"own org", orgUUID, http.StatusOK}, {"General", "", http.StatusOK}, {"another org", otherOrgUUID, http.StatusForbidden}} {
		if got := send(http.MethodGet, probe, instanceSecret, c.org, ""); got != c.want {
			t.Errorf("%s: want %d, got %d", c.name, c.want, got)
		}
	}
	for _, rq := range [][2]string{{http.MethodPost, "/internal/purge/delete"}, {http.MethodDelete, route}} {
		if got := send(rq[0], rq[1], instanceSecret, "", "{}"); got != http.StatusUnauthorized {
			t.Errorf("%s %s with an instance secret: want 401, got %d", rq[0], rq[1], got)
		}
	}
	if got := send(http.MethodDelete, route, licenceSecret, "", ""); got != http.StatusNoContent {
		t.Fatalf("remove: want 204, got %d", got)
	}
	if got := send(http.MethodGet, probe, instanceSecret, orgUUID, ""); got != http.StatusUnauthorized {
		t.Errorf("after removal: want 401, got %d", got)
	}
}
