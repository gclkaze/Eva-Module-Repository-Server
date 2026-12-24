package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// Q8-09: the public search filters by visibility and shows it; a Maintainer sets it (the route's permission
// check is in routes/router.go).
func TestSearchFiltersByVisibility(t *testing.T) {
	free, paid := testModule(1, "freemod"), testModule(2, "paidmod")
	free.Visibility, paid.Visibility = models.VisibilityCommunity, models.VisibilityPremium
	r := testRouter(t, []models.Module{free, paid}, []models.ModuleRelease{testRelease(11, 1, "v1.0.0", true), testRelease(12, 2, "v1.0.0", true)})

	for query, want := range map[string]int{"": 2, "?visibility=premium": 1, "?visibility=community": 1} {
		code, body := get(t, r, "/api/modules/search"+query)
		value, _ := body["value"].(map[string]any)
		items, _ := value["items"].([]any)
		if code != http.StatusOK || len(items) != want {
			t.Fatalf("search %q: got %d with %d items, want %d", query, code, len(items), want)
		}
	}
	_, body := get(t, r, "/api/modules/search?visibility=premium")
	item := body["value"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["visibility"] != models.VisibilityPremium {
		t.Fatalf("the premium item says visibility %v", item["visibility"])
	}
	if code, _ := get(t, r, "/api/modules/search?visibility=other"); code != http.StatusBadRequest {
		t.Fatalf("unknown visibility: got %d", code)
	}
}

func TestSetVisibility(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "freemod")}}
	r := testRouterWith(t, repo, nil)

	post := func(url, visibility string) int {
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader("visibility="+visibility))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := post("/api/supervise/visibility/1", "premium"); code != http.StatusOK {
		t.Fatalf("set premium: got %d", code)
	}
	if len(repo.updated) != 1 || repo.updated[0].Visibility != models.VisibilityPremium {
		t.Fatalf("saved modules: %+v", repo.updated)
	}
	if code := post("/api/supervise/visibility/1", "gold"); code != http.StatusBadRequest {
		t.Fatalf("unknown value: got %d", code)
	}
	if code := post("/api/supervise/visibility/9", "premium"); code != http.StatusNotFound {
		t.Fatalf("unknown module: got %d", code)
	}
}
