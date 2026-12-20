package handlers

import (
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// S8: every public read route answers 404 (not 500, not 200 with null) for an unknown module or release.
func TestPublicReadRoutesAnswer404ForUnknowns(t *testing.T) {
	r := testRouter(t,
		[]models.Module{testModule(1, "alpha"), testModule(2, "noaccepted")},
		[]models.ModuleRelease{
			testRelease(1, 1, "1.0.0", true),
			testRelease(2, 2, "1.0.0", false),
		})

	for _, url := range []string{
		"/api/modules/99",
		"/api/modules/info?moduleName=nosuchmodule",
		"/api/modules/info?moduleName=nosuchmodule@1.0.0",
		"/api/modules/info?moduleName=alpha@9.9.9",
		"/api/modules/info?moduleName=noaccepted",
		"/api/releases/latest/nosuchmodule",
		"/api/releases/latest/noaccepted",
		"/api/releases/99",
		"/api/releases/99/release/1",
		"/api/releases/1/release/99",
		"/api/releases/99/search?tags=a",
		"/api/download/release/nosuchmodule@1.0.0",
		"/api/download/release/alpha@9.9.9",
	} {
		if code, _ := get(t, r, url); code != 404 {
			t.Errorf("GET %s: status %d, want 404", url, code)
		}
	}

	// the known ones still answer 200
	for _, url := range []string{"/api/modules/1", "/api/modules/info?moduleName=alpha", "/api/releases/1", "/api/releases/1/release/1", "/api/releases/latest/alpha"} {
		if code, _ := get(t, r, url); code != 200 {
			t.Errorf("GET %s: status %d, want 200", url, code)
		}
	}
}
