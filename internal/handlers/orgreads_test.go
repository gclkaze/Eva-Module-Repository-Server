package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gin-gonic/gin"
)

// Q8-08-S3: the channel of a read call. The Wizard asks for the Org channel on the internal port with the org
// headers (General calls stay on the public port, unchanged): internal + org = that org's modules only, never General
// and never another org's; internal without an org = General; the public port = General, whatever headers it gets.
// The scope itself is SQL (repositories.ownerScope, tests/ MySQL cases); the fake repository applies the same rule
// (inChannel), so these tests prove that every read route passes the channel of the call down to it.

// channelEnv: General "alpha" (1), orgA "orga" (2), orgB "orgb" (3), and the name "shared" in General (4) and in orgA (5)
func channelEnv(t *testing.T) *gin.Engine {
	t.Helper()
	mods := []models.Module{testModule(1, "alpha"), orgModule(2, "orga", orgA), orgModule(3, "orgb", orgB), testModule(4, "shared"), orgModule(5, "shared", orgA)}
	mods[1].OwnerID, mods[2].OwnerID, mods[4].OwnerID = 12, 13, 12
	mods[3].OwnerID = 3
	var rels []models.ModuleRelease
	for _, m := range mods {
		r := testRelease(10+m.ID, m.ID, "v1.0.0", true)
		r.Statistics = nil
		rels = append(rels, r)
	}
	repo := &fakeModuleRepo{modules: mods}
	r, _ := testRouterWithRepo(t, repo, rels)
	for _, m := range mods {
		seed(t, repo.releaseFolder, map[string]string{fmt.Sprintf("owner-%d/%s/v1.0.0/dist.tar.gz", m.OwnerID, m.RepoName): "the dist"})
	}
	return r
}

type caller struct {
	name   string
	prefix string // the engine: the public port or the internal one
	org    string // X-Org-ID the Wizard sends ("" = none)
}

var (
	publicPort   = caller{"public port", "/api", ""}
	publicHeader = caller{"public port with an org header", "/api", orgA} // never read
	internalGen  = caller{"internal, no org", "/internal/api", ""}
	internalA    = caller{"internal, org A", "/internal/api", orgA}
	internalB    = caller{"internal, org B", "/internal/api", orgB}
)

func (c caller) get(r *gin.Engine, path string) (int, string) {
	return send(r, http.MethodGet, c.prefix+path, map[string]string{"X-Org-ID": c.org, "X-Org-Role": "member"}, nil)
}

// routes that answer one module: 200 when it is in the caller's channel, 404 when it is not
func singleRoutes(mod string, id uint) map[string]string {
	return map[string]string{
		"module by id":         fmt.Sprintf("/modules/%d", id),
		"module info":          "/modules/info?moduleName=" + mod,
		"release info":         "/modules/info?moduleName=" + mod + "@1.0.0",
		"latest release":       "/releases/latest/" + mod,
		"releases of a module": fmt.Sprintf("/releases/%d", id),
		"one release":          fmt.Sprintf("/releases/%d/release/%d", id, 10+id),
		"release search":       fmt.Sprintf("/releases/%d/search?tags=x", id),
		"download":             "/download/release/" + mod + "@1.0.0",
	}
}

func TestReadRoutesFollowTheChannel(t *testing.T) {
	r := channelEnv(t)
	for _, tc := range []struct {
		module string
		id     uint
		seen   []caller // who sees it; everybody else gets 404
	}{
		{"alpha", 1, []caller{publicPort, publicHeader, internalGen}},
		{"orga", 2, []caller{internalA}},
		{"orgb", 3, []caller{internalB}},
	} {
		for route, path := range singleRoutes(tc.module, tc.id) {
			for _, c := range []caller{publicPort, publicHeader, internalGen, internalA, internalB} {
				want := http.StatusNotFound
				for _, s := range tc.seen {
					if s == c {
						want = http.StatusOK
					}
				}
				if code, body := c.get(r, path); code != want {
					t.Errorf("%s of %s as %s: GET %s: want %d, got %d %s", route, tc.module, c.name, path, want, code, body)
				}
			}
		}
	}
}

// two modules with one name (General and an org's): each channel gets its own
func TestSameNameInTwoChannels(t *testing.T) {
	r := channelEnv(t)
	for _, tc := range []struct {
		c      caller
		wantID string
	}{{publicPort, `"id":4`}, {internalGen, `"id":4`}, {internalA, `"id":5`}} {
		code, body := tc.c.get(r, "/modules/info?moduleName=shared")
		if code != http.StatusOK || !strings.Contains(body, tc.wantID) {
			t.Errorf("info of shared as %s: want 200 with %s, got %d %s", tc.c.name, tc.wantID, code, body)
		}
	}
	if code, _ := internalB.get(r, "/modules/info?moduleName=shared"); code != http.StatusNotFound {
		t.Errorf("info of shared as org B: want 404, got %d", code)
	}
}

// the routes that list modules (the S7 latest versions, the S9 empty search, both word searches)
func TestListRoutesFollowTheChannel(t *testing.T) {
	r := channelEnv(t)
	names := []string{"alpha", "orga", "orgb"}
	for _, route := range []struct{ name, path string }{
		{"latest versions", "/modules/latest?names=alpha,orga,orgb"},
		{"empty search", "/modules/search"},
		{"name search", "/modules/search?name=or&name=al"},
		{"free text search", "/modules/search?q=or&q=al"},
		{"keyword search", "/modules/search-tags?tags=or,al"},
	} {
		for _, tc := range []struct {
			c    caller
			want []string
		}{
			{publicPort, []string{"alpha"}},
			{publicHeader, []string{"alpha"}},
			{internalGen, []string{"alpha"}},
			{internalA, []string{"orga"}},
			{internalB, []string{"orgb"}},
		} {
			code, body := tc.c.get(r, route.path)
			if code != http.StatusOK {
				t.Errorf("%s as %s: want 200, got %d %s", route.name, tc.c.name, code, body)
				continue
			}
			for _, n := range names {
				// the latest and search answers carry the repo name as "repoName" or "name"
				has := strings.Contains(body, `"`+n+`"`)
				wanted := false
				for _, w := range tc.want {
					wanted = wanted || w == n
				}
				if has != wanted {
					t.Errorf("%s as %s: module %s listed=%v, want %v (%s)", route.name, tc.c.name, n, has, wanted, body)
				}
			}
		}
	}
}

// S5: an organization's module shows owner type org and the organization's id, and no author handle; a developer's module is unchanged
func TestOrgModuleShowsItsOwnerType(t *testing.T) {
	r := channelEnv(t)
	_, body := internalA.get(r, "/modules/2")
	for _, want := range []string{`"ownerType":"org"`, `"orgId":"` + orgA + `"`, `"authorHandle":""`} {
		if !strings.Contains(body, want) {
			t.Errorf("org module by id: want %s in %s", want, body)
		}
	}
	_, body = internalA.get(r, "/modules/info?moduleName=orga")
	// (the releases listed in the answer have their own creator handle; the module's own comes right before "downloads")
	if !strings.Contains(body, `"ownerType":"org"`) || !strings.Contains(body, `"authorHandle":"","downloads"`) {
		t.Errorf("org module info: want owner type org and no developer handle, got %s", body)
	}
	_, body = publicPort.get(r, "/modules/1")
	if !strings.Contains(body, `"authorHandle":"ada"`) || strings.Contains(body, "ownerType") || strings.Contains(body, "orgId") {
		t.Errorf("developer module: want the handle and no owner type, got %s", body)
	}
}
