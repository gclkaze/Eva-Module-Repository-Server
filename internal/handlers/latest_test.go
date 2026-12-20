package handlers

import (
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// S7: GET /api/modules/latest?names=a,b answers {"latest":[{name,version,releaseId,releasedAt}]}.
func TestLatestVersionsRoute(t *testing.T) {
	r := testRouter(t,
		[]models.Module{testModule(1, "alpha"), testModule(2, "beta"), testModule(3, "gamma")},
		[]models.ModuleRelease{
			testRelease(1, 1, "1.10.0", true), // highest semver, although older than 1.9.0
			testRelease(2, 1, "1.9.0", true),
			testRelease(3, 1, "2.0.0", false), // not accepted: ignored
			testRelease(4, 2, "v0.2.0", true),
			testRelease(5, 3, "1.0.0", false), // no accepted release: absent
		})

	code, body := get(t, r, "/api/modules/latest?names=alpha,beta,gamma,unknown,Alpha")
	if code != 200 {
		t.Fatalf("status %d, want 200", code)
	}
	if body["result"] != true {
		t.Errorf("result = %v, want true (usual envelope)", body["result"])
	}
	list := body["value"].(map[string]any)["latest"].([]any)
	if len(list) != 2 {
		t.Fatalf("got %d entries %v, want alpha and beta only", len(list), list)
	}
	byName := map[string]map[string]any{}
	for _, e := range list {
		m := e.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if a := byName["alpha"]; a["version"] != "1.10.0" || a["releaseId"] != float64(1) || a["releasedAt"] != "2026-01-01T10:00:00Z" {
		t.Errorf("alpha = %v, want version 1.10.0, releaseId 1, releasedAt 2026-01-01T10:00:00Z", a)
	}
	if b := byName["beta"]; b["version"] != "v0.2.0" || b["releaseId"] != float64(4) {
		t.Errorf("beta = %v, want version v0.2.0, releaseId 4", b)
	}
}

func TestLatestVersionsRouteChecksNames(t *testing.T) {
	r := testRouter(t, nil, nil)

	if code, body := get(t, r, "/api/modules/latest"); code != 400 || body["result"] != false {
		t.Errorf("no names: status %d body %v, want 400 and the error envelope", code, body)
	}

	var names []string
	for i := 0; i < 101; i++ {
		names = append(names, "m"+strings.Repeat("x", i))
	}
	if code, _ := get(t, r, "/api/modules/latest?names="+strings.Join(names, ",")); code != 400 {
		t.Errorf("101 names: status %d, want 400", code)
	}

	code, body := get(t, r, "/api/modules/latest?names=unknown")
	if code != 200 || len(body["value"].(map[string]any)["latest"].([]any)) != 0 {
		t.Errorf("unknown name: status %d body %v, want 200 and an empty list", code, body)
	}
}
