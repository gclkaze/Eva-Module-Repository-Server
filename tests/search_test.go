package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
)

// searchPage is the answer value of a paged search (a local type, so this file compiles on any commit).
type searchPage struct {
	Items    []dto.ModuleDTO `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
}

func getSearch(t *testing.T, query string) *httptest.ResponseRecorder {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+routes.ModulesGroup+routes.ModuleSearchEndpoint+"?"+query, nil)
	w := httptest.NewRecorder()
	TheTestServer.GetRouter().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET search?%s answered %d: %s", query, w.Code, w.Body.String())
	}
	return w
}

func searchList(t *testing.T, query string) []dto.ModuleDTO {
	t.Helper()
	var res models.RequestResult[[]dto.ModuleDTO]
	if err := json.Unmarshal(getSearch(t, query).Body.Bytes(), &res); err != nil {
		t.Fatalf("search answer is not a list of modules: %v", err)
	}
	return res.Value
}

func countID(items []dto.ModuleDTO, id uint) int {
	n := 0
	for i := range items {
		if items[i].ID == id {
			n++
		}
	}
	return n
}

// S1: page, pageSize and sort give {items,total,page,pageSize}.
func TestSearchPagingEnvelope(t *testing.T) {
	NamedModuleVersionsCreated("zqpagea", []string{"1.0.0"}, t)
	NamedModuleVersionsCreated("zqpageb", []string{"1.0.0"}, t)
	NamedModuleVersionsCreated("zqpagec", []string{"1.0.0"}, t)

	var res models.RequestResult[searchPage]
	body := getSearch(t, "name=zqpage&page=1&pageSize=2&sort=newest").Body.Bytes()
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("with page/pageSize/sort the value must be {items,total,page,pageSize}, got: %s", string(body))
	}
	if res.Value.Total != 3 {
		t.Errorf("total = %d, want 3 (all matches, not just the page)", res.Value.Total)
	}
	if len(res.Value.Items) != 2 {
		t.Errorf("items on page 1 of size 2 = %d, want 2", len(res.Value.Items))
	}
	if res.Value.Page != 1 || res.Value.PageSize != 2 {
		t.Errorf("page/pageSize = %d/%d, want 1/2", res.Value.Page, res.Value.PageSize)
	}
}

// S2: with two name words only the module whose title has BOTH words matches.
func TestSearchAllWordsMustMatch(t *testing.T) {
	both := NamedModuleVersionsCreated("zqalpha zqbravo", []string{"1.0.0"}, t)
	onlyOne := NamedModuleVersionsCreated("zqalpha", []string{"1.0.0"}, t)

	items := searchList(t, "name=zqalpha&name=zqbravo")
	if countID(items, both) != 1 {
		t.Errorf("module with both words appears %d times, want 1", countID(items, both))
	}
	if countID(items, onlyOne) != 0 {
		t.Errorf("module with only one of the two words must not match, but it appears %d times", countID(items, onlyOne))
	}
}

// S3: "latest" is the highest semver among accepted releases, not the most recently accepted.
func TestSearchLatestIsHighestSemver(t *testing.T) {
	modID := NamedModuleVersionsCreated("lat", []string{"1.9.0", "1.10.0", "1.2.0"}, t)
	theMod, err := TheTestServer.GetBackend().GetModuleService().GetModule(modID)
	if err != nil {
		t.Fatalf("module not found: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+routes.ReleasesGroup+"/latest/"+theMod.RepoName, nil)
	w := httptest.NewRecorder()
	TheTestServer.GetRouter().ServeHTTP(w, req)
	var res models.RequestResult[dto.ReleaseDTO]
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != http.StatusOK {
		t.Fatalf("latest answered %d: %s", w.Code, w.Body.String())
	}
	if res.Value.Version != "1.10.0" {
		t.Errorf("latest = %s, want 1.10.0 (the highest semver; 1.9.0 was accepted first and 1.2.0 last, so first-by-id and newest-by-date are both wrong)", res.Value.Version)
	}
}

// S9: a search with no criteria answers all accepted modules, paged, instead of an error.
func TestSearchNoCriteriaAnswersAcceptedModules(t *testing.T) {
	NamedModuleVersionsCreated("zqall", []string{"1.0.0"}, t)

	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+routes.ModulesGroup+routes.ModuleSearchEndpoint+"?pageSize=5", nil)
	w := httptest.NewRecorder()
	TheTestServer.GetRouter().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("search without criteria answered %d, want 200: %s", w.Code, w.Body.String())
	}
	var res models.RequestResult[searchPage]
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("value must be {items,total,page,pageSize}: %s", w.Body.String())
	}
	if res.Value.Total < 1 || len(res.Value.Items) < 1 || len(res.Value.Items) > 5 {
		t.Errorf("total=%d items=%d, want at least the accepted module and at most pageSize 5", res.Value.Total, len(res.Value.Items))
	}
}

// S4: a module whose keywords match twice is listed once.
func TestSearchNoDuplicateResults(t *testing.T) {
	// default keywords are super,module,tagged,suggested; the handle has none of these words
	modID := NamedModuleVersionsCreated("zqdup", []string{"1.0.0"}, t)

	items := searchList(t, "tags=tagged&tags=suggested")
	if n := countID(items, modID); n != 1 {
		t.Errorf("module appears %d times in the results, want exactly 1", n)
	}
}
