package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties/assert"
)

// The premium download rule against MySQL: the module, its owner and the release creator as the database loads them.
func TestPremiumDownloadInSQL(t *testing.T) {
	modID := NamedModuleVersionsCreated("premium download", []string{"1.0.0"}, t)
	ms := TheTestServer.GetBackend().GetModuleService()
	assert.Equal(t, ms.SetVisibility(modID, models.VisibilityPremium) == nil, true)
	mod, err := ms.GetModule(modID)
	assert.Equal(t, err == nil, true)
	name := mod.RepoName + "@1.0.0"

	const secret = "unit-test-internal-secret-0123456789"
	download := handlers.NewDownloadHandler(TheTestServer.GetBackend().GetDownloadService())
	internal := routes.NewInternalEngine(secret, func(api *gin.RouterGroup) {
		api.GET(routes.DownloadGroup+"/release/:release", download.DownloadPublicRelease)
	})
	get := func(r *gin.Engine, path string, header, value string) int {
		req := httptest.NewRequest(http.MethodGet, routes.APIGroup+routes.DownloadGroup+path, nil)
		req.Header.Set(header, value)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	public := TheTestServer.GetRouter()
	assert.Equal(t, get(public, "/release/"+name, "Accept", "*/*"), http.StatusForbidden)
	assert.Equal(t, get(internal, "/release/"+name, "X-Internal-Secret", secret), http.StatusOK)

	// the uploader is the module's developer; a supervisor gets it too
	_, developer := NamedModuleCreated("premium other", t)
	assert.Equal(t, get(public, "/auth/release/"+name, "Authorization", "Bearer "+developer.AccessToken), http.StatusOK)
	const email, pass = "premium.stranger@example.com", "stranger-password-123"
	_, err = TheTestServer.GetBackend().GetUserService().CreateUserWithRole("stranger", "An", "Other", email, pass, true, models.User.String())
	assert.Equal(t, err == nil, true)
	stranger := UserLogsIn(&models.UserAccount{Email: email}, pass, t, public)
	assert.Equal(t, get(public, "/auth/release/"+name, "Authorization", "Bearer "+stranger.Value.AccessToken), http.StatusForbidden)
	admin := AdminLogin(t)
	assert.Equal(t, get(public, "/auth/release/"+name, "Authorization", "Bearer "+admin.Value.AccessToken), http.StatusOK)
}
