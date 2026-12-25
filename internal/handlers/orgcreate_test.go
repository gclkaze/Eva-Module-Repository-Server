package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gin-gonic/gin"
)

// Q8-08-CREATE: an organization's module is created by a developer linked to the organization (Developer.OrgID) and
// managed by the linked developers. The organization is the developer's own record, never a field of the request.
// Developer 5 is not linked, 6 is linked to orgA (handle "bob"), 7 to orgB.

func linkedDevelopers() map[uint]models.Developer {
	d := func(id uint, handle string, org string) models.Developer {
		dev := models.Developer{Handle: handle, OrgID: org, UserID: id}
		dev.ID = id
		return dev
	}
	return map[uint]models.Developer{5: d(5, "ada", ""), 6: d(6, "bob", orgA), 7: d(7, "cy", orgB)}
}

// asForm posts a multipart form (and one file when file is not empty) as the given developer
func asForm(r *gin.Engine, path string, user uint, fields map[string]string, file string) (int, string) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	if file != "" {
		part, _ := w.CreateFormFile("file", file)
		part.Write([]byte("x = 1"))
	}
	w.Close()
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Test-User", strconv.Itoa(int(user)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func orgCreateEnv(t *testing.T) (*gin.Engine, *fakeModuleRepo) {
	t.Helper()
	repo := &fakeModuleRepo{
		modules:    []models.Module{testModule(1, "alpha"), orgModule(2, "secretlib", orgA)},
		developers: linkedDevelopers(),
	}
	return testRouterWith(t, repo, nil), repo
}

// "for my organization" without an organization link is a 400 with a clear message
func TestUploadForOrgNeedsALinkedDeveloper(t *testing.T) {
	r, _ := orgCreateEnv(t)
	code, body := asForm(r, "/api/as/modules/upload", 5, map[string]string{"title": "T", "repr": "newmod", "forOrg": "1"}, "a.eva")
	if code != http.StatusBadRequest || !strings.Contains(body, "not linked to an organization") {
		t.Errorf("developer without an org uploading for the org: want 400 and a message about the missing link, got %d %s", code, body)
	}
	// an unknown account is not linked either
	code, _ = asForm(r, "/api/as/modules/upload", 99, map[string]string{"title": "T", "repr": "newmod", "forOrg": "1"}, "a.eva")
	if code != http.StatusBadRequest {
		t.Errorf("unknown developer uploading for the org: want 400, got %d", code)
	}
}

func TestLinkedDeveloperUpdatesTheOrgModule(t *testing.T) {
	r, repo := orgCreateEnv(t)
	form := map[string]string{"modId": "2", "title": "Secret", "repr": "secretlib", "description": "d"}
	for _, tc := range []struct {
		name string
		user uint
		org  string // an organization id in the request: it must change nothing
		want int
	}{
		{"a developer linked to the owning org", 6, "", http.StatusOK},
		{"a developer linked to another org", 7, "", http.StatusForbidden},
		{"a developer with no org", 5, "", http.StatusForbidden},
		{"a developer with no org naming the org in the form", 5, orgA, http.StatusForbidden},
	} {
		f := map[string]string{}
		for k, v := range form {
			f[k] = v
		}
		if tc.org != "" {
			f["orgId"] = tc.org
		}
		if code, body := asForm(r, "/api/as/modules/update", tc.user, f, "a.eva"); code != tc.want {
			t.Errorf("update by %s: want %d, got %d %s", tc.name, tc.want, code, body)
		}
	}
	if len(repo.updated) != 1 {
		t.Fatalf("saved %d times, want 1 (the linked developer only)", len(repo.updated))
	}
	// the source folder of an org module: <module folder>/orgs/<org id>/<module id>
	if _, err := os.Stat(filepath.Join(repo.moduleFolder, "orgs", orgA, "2", "a.eva")); err != nil {
		t.Errorf("the uploaded file is not in the organization's source folder: %v", err)
	}
}

func TestLinkedDeveloperDeletesTheOrgModule(t *testing.T) {
	r, repo := orgCreateEnv(t)
	form := map[string]string{"id": "2"}
	for _, user := range []uint{7, 5} {
		if code, _ := asForm(r, "/api/as/modules/delete", user, form, ""); code != http.StatusForbidden {
			t.Errorf("delete of the org module by developer %d: want 403, got %d", user, code)
		}
	}
	if code, body := asForm(r, "/api/as/modules/delete", 6, form, ""); code != http.StatusOK {
		t.Errorf("delete of the org module by a linked developer: want 200, got %d %s", code, body)
	}
	_ = repo
}

// suggest by a linked developer: the release's creator is that developer; the org's admin approves it, the platform's
// supervise route refuses it
func TestLinkedDeveloperSuggestsAnOrgRelease(t *testing.T) {
	mod := orgModule(1, "alpha", orgA)
	e := newIntegrityEnvFor(t, nil, mod, "orgs/"+orgA+"/1", linkedDevelopers())
	suggest := func(user uint) int {
		req := httptest.NewRequest(http.MethodPost, "/api/as/modules/suggest", strings.NewReader(url.Values{"modId": {"1"}, "version": {"1.0.0"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Test-User", strconv.Itoa(int(user)))
		rec := httptest.NewRecorder()
		e.router.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := suggest(7); code != http.StatusForbidden {
		t.Errorf("suggest by a developer of another org: want 403, got %d", code)
	}
	if code := suggest(6); code != http.StatusOK {
		t.Fatalf("suggest by a linked developer: want 200, got %d", code)
	}
	if len(e.repo.releases) != 1 || e.repo.releases[0].Creator.Handle != "bob" {
		t.Fatalf("releases %+v, want one created by developer bob", e.repo.releases)
	}
	if got := e.accept(t, "1"); got != http.StatusForbidden {
		t.Errorf("platform supervise accept of an org release: want 403, got %d", got)
	}
	req := httptest.NewRequest(http.MethodPost, "/internal/api/org/accept/release/1", nil)
	req.Header.Set("X-Org-ID", orgA)
	req.Header.Set("X-Org-Role", "admin")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || e.repo.releases[0].Status.Label != "accepted" {
		t.Errorf("org admin accept: want 200 and accepted, got %d and %q", rec.Code, e.repo.releases[0].Status.Label)
	}
}

// the owner or admin of an organization lists the pending releases of that organization's modules only, oldest first
func TestPendingOrgReleasesList(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC) }
	rel := func(id, modID uint, version string, statusID uint, label string, at time.Time) models.ModuleRelease {
		r := models.ModuleRelease{ModuleID: modID, Version: version, StatusID: statusID, Status: models.ModuleReleaseStatus{Label: label}}
		r.ID = id
		r.CreatedAt = at
		r.Creator = models.Developer{Handle: "bob", FirstName: "Bob", LastName: "B"}
		return r
	}
	mod2 := orgModule(2, "otherorg", orgB)
	mod3 := testModule(3, "general")
	mod4 := orgModule(4, "second", orgA)
	rels := []models.ModuleRelease{
		rel(1, 4, "2.0.0", pendingStatusID, "pending", day(21)), // orgA, later
		rel(2, 1, "1.0.0", pendingStatusID, "pending", day(20)), // orgA, earlier
		rel(3, 1, "0.9.0", acceptedStatusID, "accepted", day(19)),
		rel(4, 2, "1.0.0", pendingStatusID, "pending", day(20)), // another org
		rel(5, 3, "1.0.0", pendingStatusID, "pending", day(20)), // General
	}
	e := newIntegrityEnvFor(t, rels, orgModule(1, "alpha", orgA), "orgs/"+orgA+"/1", linkedDevelopers(), mod2, mod3, mod4)
	list := func(org, role string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "/internal/api/org/pending/releases", nil)
		req.Header.Set("X-Org-ID", org)
		req.Header.Set("X-Org-Role", role)
		rec := httptest.NewRecorder()
		e.router.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	code, body := list(orgA, "admin")
	if code != http.StatusOK {
		t.Fatalf("org admin: want 200, got %d %s", code, body)
	}
	var res struct {
		Result bool `json:"result"`
		Value  struct {
			Releases []map[string]any `json:"releases"`
		} `json:"value"`
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil || !res.Result {
		t.Fatalf("not the {result,message,value} shape: %s", body)
	}
	got := res.Value.Releases
	if len(got) != 2 || got[0]["releaseId"] != float64(2) || got[1]["releaseId"] != float64(1) {
		t.Fatalf("own org's pending releases, oldest first: want ids [2 1], got %s", body)
	}
	if got[0]["module"] != "alpha" || got[0]["title"] != "alpha" || got[0]["version"] != "1.0.0" || got[0]["developer"] != "bob" || got[0]["submittedAt"] != "2026-12-20T10:00:00Z" {
		t.Errorf("row shape: %v", got[0])
	}
	if strings.Contains(body, "Bob") {
		t.Errorf("only the handle may be shown: %s", body)
	}
	// another org sees its own only
	if code, body := list(orgB, "owner"); code != http.StatusOK || !strings.Contains(body, `"releaseId":4`) || strings.Contains(body, `"releaseId":2`) {
		t.Errorf("org B owner: want only release 4, got %d %s", code, body)
	}
	for _, tc := range []struct{ org, role string }{{orgA, "member"}, {orgA, ""}, {"", "admin"}} {
		if code, _ := list(tc.org, tc.role); code != http.StatusForbidden {
			t.Errorf("caller org %q role %q: want 403, got %d", tc.org, tc.role, code)
		}
	}
	// an org without pending releases gets an empty list
	if code, body := list("0c9d2a41-0000-4f5b-8a10-6d2e9b4c1f77", "admin"); code != http.StatusOK || !strings.Contains(body, `"releases":[]`) {
		t.Errorf("org with nothing pending: want 200 and an empty list, got %d %s", code, body)
	}
}
