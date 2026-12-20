package handlers

import (
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// S6: the public module and release shapes carry authorHandle and downloads.
func TestPublicShapesHaveAuthorHandleAndDownloads(t *testing.T) {
	r := testRouter(t,
		[]models.Module{testModule(1, "alpha")},
		[]models.ModuleRelease{testRelease(1, 1, "1.0.0", true)})

	checkModule := func(url string, v map[string]any) {
		t.Helper()
		if v["authorHandle"] != "ada" || v["downloads"] != float64(42) {
			t.Errorf("GET %s: module authorHandle=%v downloads=%v, want ada and 42", url, v["authorHandle"], v["downloads"])
		}
	}
	checkRelease := func(url string, v map[string]any) {
		t.Helper()
		if v["authorHandle"] != "ada" || v["downloads"] != float64(7) {
			t.Errorf("GET %s: release authorHandle=%v downloads=%v, want ada and 7", url, v["authorHandle"], v["downloads"])
		}
	}

	url := "/api/modules/1"
	_, body := get(t, r, url)
	checkModule(url, body["value"].(map[string]any))

	url = "/api/modules/info?moduleName=alpha"
	_, body = get(t, r, url)
	module := body["value"].(map[string]any)
	checkModule(url, module)
	checkRelease(url, module["releases_info"].([]any)[0].(map[string]any))

	url = "/api/releases/1/release/1"
	_, body = get(t, r, url)
	checkRelease(url, body["value"].(map[string]any))

	url = "/api/releases/1"
	_, body = get(t, r, url)
	checkRelease(url, body["value"].([]any)[0].(map[string]any))

	url = "/api/releases/latest/alpha"
	_, body = get(t, r, url)
	checkRelease(url, body["value"].(map[string]any))
}
