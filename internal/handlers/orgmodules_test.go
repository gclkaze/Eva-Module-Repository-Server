package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gin-gonic/gin"
)

// Q8-08-S2: organization-owned modules. Module 1 "alpha" is a developer's (owner: developer 5); module 2 "secretlib"
// belongs to organization orgA. The server keeps no member list: on the internal port it trusts the org and role the
// Wizard sends (see internal/routes/internal_test.go for the real middleware).

const (
	orgA = "5b1f1c9e-6a54-4b9a-9f0e-2d1c8a7e3b10"
	orgB = "0c9d2a41-7e33-4f5b-8a10-6d2e9b4c1f77"
)

// setOrgRef sets the owner's organization by field name, so this file also compiles on the commit before the field existed
func setOrgRef(o *models.ModuleOwner, ref string) {
	if f := reflect.ValueOf(o).Elem().FieldByName("OrgRef"); f.IsValid() {
		f.SetString(ref)
	}
}

func orgModule(id uint, repoName string, org string) models.Module {
	m := testModule(id, repoName)
	m.OwnerID = 4
	// EntityID 5 equals the developer's id on purpose: an organization owner must never match a developer by id
	m.Owner = models.ModuleOwner{EntityID: 5, Type: models.ModuleOwnerType{Label: "Organization"}}
	m.Owner.ID = 4
	setOrgRef(&m.Owner, org)
	return m
}

func pending(id uint, modID uint, version string) models.ModuleRelease {
	r := testRelease(id, modID, version, false)
	r.Status = models.ModuleReleaseStatus{Label: "pending"}
	r.ReleasedAt = nil
	return r
}

// orgEnv: a developer module and an organization module, each with an accepted release 1.0.0 and a pending 2.0.0
func orgEnv(t *testing.T) (*gin.Engine, *fakeReleaseRepo) {
	t.Helper()
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "alpha"), orgModule(2, "secretlib", orgA)}}
	rels := []models.ModuleRelease{
		testRelease(1, 1, "v1.0.0", true), pending(2, 1, "v2.0.0"),
		testRelease(3, 2, "v1.0.0", true), pending(4, 2, "v2.0.0"),
	}
	for i := range rels {
		rels[i].Statistics = nil
	}
	r, relRepo := testRouterWithRepo(t, repo, rels)
	return r, relRepo
}

func send(r *gin.Engine, method string, path string, headers map[string]string, form url.Values) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// a public route never returns an organization-owned module; the developer's module is the control
func TestPublicReadRoutesNeverReturnAnOrgModule(t *testing.T) {
	r, _ := orgEnv(t)
	for _, tc := range []struct{ name, orgURL, devURL string }{
		{"module by id", "/api/modules/2", "/api/modules/1"},
		{"module info", "/api/modules/info?moduleName=secretlib", "/api/modules/info?moduleName=alpha"},
		{"release latest", "/api/releases/latest/secretlib", "/api/releases/latest/alpha"},
		{"releases of a module", "/api/releases/2", "/api/releases/1"},
		{"one release", "/api/releases/2/release/3", "/api/releases/1/release/1"},
		{"release search", "/api/releases/2/search?tags=x", "/api/releases/1/search?tags=x"},
		{"public download", "/api/download/release/secretlib@1.0.0", "/api/download/release/alpha@1.0.0"},
	} {
		if code, body := send(r, http.MethodGet, tc.devURL, nil, nil); code == http.StatusNotFound {
			t.Errorf("%s: the developer's module answers 404 (%s): the test URL is wrong", tc.name, body)
		}
		if code, body := send(r, http.MethodGet, tc.orgURL, nil, nil); code != http.StatusNotFound {
			t.Errorf("%s: GET %s: want 404 for an organization module, got %d %s", tc.name, tc.orgURL, code, body)
		}
	}
	// the S7 latest route leaves the unknown name out instead of answering 404
	code, body := send(r, http.MethodGet, "/api/modules/latest?names=secretlib,alpha", nil, nil)
	if code != http.StatusOK || strings.Contains(body, "secretlib") || !strings.Contains(body, "alpha") {
		t.Errorf("latest versions: want 200 with alpha only, got %d %s", code, body)
	}
}

// the public (supervise) accept and reject leave an organization's releases to its own admins
func TestPlatformApprovalRefusesAnOrgRelease(t *testing.T) {
	r, rels := orgEnv(t)
	if code, _ := send(r, http.MethodPost, "/api/supervise/accept/release/4", nil, nil); code != http.StatusForbidden {
		t.Errorf("supervise accept of an org release: want 403, got %d", code)
	}
	if code, _ := send(r, http.MethodPost, "/api/supervise/reject/release/4", nil, nil); code != http.StatusForbidden {
		t.Errorf("supervise reject of an org release: want 403, got %d", code)
	}
	if st := statusOf(rels, 4); st != "pending" {
		t.Errorf("the org release is %q after the refused calls, want pending", st)
	}
	// General releases stay with the platform admin
	if code, _ := send(r, http.MethodPost, "/api/supervise/accept/release/2", nil, nil); code != http.StatusOK {
		t.Errorf("supervise accept of a General release: want 200, got %d", code)
	}
}

func statusOf(rels *fakeReleaseRepo, id uint) string {
	for _, r := range rels.releases {
		if r.ID == id {
			return r.Status.Label
		}
	}
	return "?"
}

func orgCall(r *gin.Engine, action string, releaseID string, org string, role string) int {
	h := map[string]string{"X-Org-ID": org, "X-Org-Role": role}
	code, _ := send(r, http.MethodPost, "/internal/api/org/"+action+"/release/"+releaseID, h, nil)
	return code
}

// approval on the internal port: owner or admin of the owning organization only
func TestOrgAdminApprovesOwnOrgReleases(t *testing.T) {
	for _, tc := range []struct {
		name, org, role string
		want            int
	}{
		{"a member of the org", orgA, "member", http.StatusForbidden},
		{"no role", orgA, "", http.StatusForbidden},
		{"an admin of another org", orgB, "admin", http.StatusForbidden},
		{"an owner of another org", orgB, "owner", http.StatusForbidden},
		{"no org at all", "", "admin", http.StatusForbidden},
		{"an admin of the owning org", orgA, "admin", http.StatusOK},
	} {
		r, rels := orgEnv(t)
		if got := orgCall(r, "accept", "4", tc.org, tc.role); got != tc.want {
			t.Errorf("accept by %s: want %d, got %d", tc.name, tc.want, got)
		}
		wantStatus := "pending"
		if tc.want == http.StatusOK {
			wantStatus = "accepted"
		}
		if got := statusOf(rels, 4); got != wantStatus {
			t.Errorf("accept by %s: the release is %q, want %q", tc.name, got, wantStatus)
		}
	}
	r, rels := orgEnv(t)
	if got := orgCall(r, "accept", "4", orgA, "owner"); got != http.StatusOK {
		t.Errorf("accept by the owner of the owning org: want 200, got %d", got)
	}
	r, rels = orgEnv(t)
	if got := orgCall(r, "reject", "4", orgB, "admin"); got != http.StatusForbidden || statusOf(rels, 4) != "pending" {
		t.Errorf("reject by an admin of another org: want 403 and a pending release, got %d and %q", got, statusOf(rels, 4))
	}
	if got := orgCall(r, "reject", "4", orgA, "admin"); got != http.StatusOK {
		t.Errorf("reject by an admin of the owning org: want 200, got %d", got)
	}
	// an organization's admin cannot approve a General (developer-owned) release
	r, rels = orgEnv(t)
	if got := orgCall(r, "accept", "2", orgA, "admin"); got != http.StatusForbidden || statusOf(rels, 2) != "pending" {
		t.Errorf("accept of a General release by an org admin: want 403 and pending, got %d and %q", got, statusOf(rels, 2))
	}
	if got := orgCall(r, "accept", "99", orgA, "admin"); got != http.StatusNotFound {
		t.Errorf("accept of an unknown release: want 404, got %d", got)
	}
}

// the ownership check: a member of the owning organization passes it, a developer with the same id or another
// organization's member does not (the folder part of an organization module is not built yet: ErrOrgModuleNoSource)
func TestOwnershipCheckAcceptsOrgMembersOnly(t *testing.T) {
	r, _ := orgEnv(t)
	form := url.Values{"id": {"2"}}
	const passedTheCheck = http.StatusNotImplemented // the check let the member through; the developer folder part is not built
	const refused = http.StatusForbidden
	for _, tc := range []struct {
		name, path, org string
		want            int
	}{
		{"a member of the owning org", "/internal/api/modules/delete", orgA, passedTheCheck},
		{"a member of another org", "/internal/api/modules/delete", orgB, refused},
		{"a caller without an org", "/internal/api/modules/delete", "", refused},
		{"developer 5 on the public port", "/api/modules/delete", "", refused},
	} {
		code, body := send(r, http.MethodPost, tc.path, map[string]string{"X-Org-ID": tc.org, "X-Org-Role": "member"}, form)
		if code != tc.want {
			t.Errorf("delete of the org module by %s: want %d, got %d %s", tc.name, tc.want, code, body)
		}
	}
}
