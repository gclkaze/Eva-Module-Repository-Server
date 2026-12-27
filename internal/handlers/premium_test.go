package handlers

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// A premium release is downloaded by the Wizard (internal port), its developer, the release's creator or a release
// supervisor; community modules are served as before.
func TestPremiumDownload(t *testing.T) {
	paid, free := testModule(1, "gold"), testModule(2, "tin")
	paid.Visibility, free.Visibility = models.VisibilityPremium, models.VisibilityCommunity
	rels := []models.ModuleRelease{testRelease(1, 1, "v1.0.0", true), testRelease(2, 2, "v1.0.0", true)}
	for i := range rels {
		rels[i].Statistics = nil // no download counter: the fake repository has no database
		rels[i].CreatorID = 60
	}
	// testModule's developer owner is account 5; account 6 is developer 60, and developer 6 is someone else
	repo := &fakeModuleRepo{modules: []models.Module{paid, free}, accountRoles: map[uint]uint{5: 1, 6: 1, 8: 1, 9: supervisorRoleID, 60: 1},
		developers: map[uint]models.Developer{60: developer(60, 6, "", ""), 6: developer(6, 60, "", "")}}
	r := testRouterWith(t, repo, rels)
	seed(t, repo.releaseFolder, map[string]string{"owner-3/gold/v1.0.0/dist.tar.gz": "gold", "owner-3/tin/v1.0.0/dist.tar.gz": "tin"})

	for _, tc := range []struct {
		name string
		url  string
		user uint
		want int
	}{
		{"public, premium", "/api/download/release/gold@1.0.0", 0, http.StatusForbidden},
		{"public, community", "/api/download/release/tin@1.0.0", 0, http.StatusOK},
		{"internal, premium", "/internal/api/download/release/gold@1.0.0", 0, http.StatusOK},
		{"login, another developer", "/api/download/auth/release/gold@1.0.0", 8, http.StatusForbidden},
		{"login, another developer, community", "/api/download/auth/release/tin@1.0.0", 8, http.StatusOK},
		{"login, the module's developer", "/api/download/auth/release/gold@1.0.0", 5, http.StatusOK},
		{"login, the release's creator", "/api/download/auth/release/gold@1.0.0", 6, http.StatusOK},
		{"login, the account with the creator's developer id", "/api/download/auth/release/gold@1.0.0", 60, http.StatusForbidden},
		{"login, a release supervisor", "/api/download/auth/release/gold@1.0.0", 9, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		req.Header.Set("X-Test-User", strconv.Itoa(int(tc.user)))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: want %d, got %d %s", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}
}
