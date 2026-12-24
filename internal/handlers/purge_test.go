package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
	"gorm.io/gorm"
)

// MODREPO-PURGE: the purge routes remove an organization's modules, releases, files and owner row, and nothing else.
// Owners: 4 is organization A, 5 organization B, 3 a developer (public modules). Release status 1 is pending, 3 accepted.

const purgePendingID = 1

type purgeOwners struct {
	repositories.ModuleOwnerRepository
	owners  []models.ModuleOwner
	deleted []uint
}

func (f *purgeOwners) FindOrg(t *models.ModuleOwnerType, orgRef string) (*models.ModuleOwner, error) {
	for i := range f.owners {
		if f.owners[i].OrgRef == orgRef {
			return &f.owners[i], nil
		}
	}
	return nil, nil
}

func (f *purgeOwners) Purge(id uint) error {
	f.deleted = append(f.deleted, id)
	for i := range f.owners {
		if f.owners[i].ID == id {
			f.owners = append(f.owners[:i], f.owners[i+1:]...)
			break
		}
	}
	return nil
}

type purgeOwnerTypes struct {
	repositories.ModuleOwnerTypesRepository
}

func (purgeOwnerTypes) FindByLabel(label string) (*models.ModuleOwnerType, error) {
	return &models.ModuleOwnerType{Label: label}, nil
}

// purgeModules and purgeReleases hold every row, the soft-deleted ones too; Purge removes rows, it does not mark them
type purgeModules struct {
	repositories.ModuleRepository
	modules  []models.Module
	releases *purgeReleases
}

func (f *purgeModules) FindAllByOwner(o *models.ModuleOwner) ([]models.Module, error) {
	var out []models.Module
	for _, m := range f.modules {
		if m.OwnerID == o.ID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *purgeModules) Purge(id uint) error {
	f.releases.releases = slices.DeleteFunc(f.releases.releases, func(r models.ModuleRelease) bool { return r.ModuleID == id })
	f.modules = slices.DeleteFunc(f.modules, func(m models.Module) bool { return m.ID == id })
	return nil
}

type purgeReleases struct {
	repositories.ReleaseRepository
	releases []models.ModuleRelease
}

func (f *purgeReleases) GetModuleReleasesWithDeleted(modID uint) ([]models.ModuleRelease, error) {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.ModuleID == modID {
			out = append(out, r)
		}
	}
	return out, nil
}

type purgeStatuses struct {
	repositories.ReleaseStatusRepository
}

func (purgeStatuses) GetStatus(t repositories.ReleaseStatusTypeDef) (*models.ModuleReleaseStatus, error) {
	st := &models.ModuleReleaseStatus{Label: t.String()}
	st.ID = acceptedStatusID
	if t == repositories.Pending {
		st.ID = purgePendingID
	}
	return st, nil
}

type purgeEnv struct {
	r             *gin.Engine
	owners        *purgeOwners
	modules       *purgeModules
	releases      *purgeReleases
	moduleFolder  string
	releaseFolder string
}

func purgeModule(id uint, owner uint, org string, repr string) models.Module {
	m := models.Module{Title: repr, Repr: repr, RepoName: repr, OwnerID: owner}
	m.ID = id
	m.Owner = models.ModuleOwner{OrgRef: org, Type: models.ModuleOwnerType{Label: "Dev"}}
	if org != "" {
		m.Owner.Type.Label = "Organization"
	}
	m.Owner.ID = owner
	return m
}

func purgeRelease(id uint, modID uint, status uint) models.ModuleRelease {
	r := models.ModuleRelease{ModuleID: modID, Version: "1.0.0", StatusID: status}
	r.ID = id
	return r
}

func newPurgeEnv(t *testing.T) *purgeEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := &purgeEnv{}
	e.owners = &purgeOwners{owners: []models.ModuleOwner{
		{OrgRef: orgA, Type: models.ModuleOwnerType{Label: "Organization"}},
		{OrgRef: orgB, Type: models.ModuleOwnerType{Label: "Organization"}},
	}}
	e.owners.owners[0].ID, e.owners.owners[1].ID = 4, 5
	// organization A also has a module and a pending release that an earlier delete only marked deleted
	gone := gorm.DeletedAt{Time: time.Now(), Valid: true}
	oldModule, oldRelease := purgeModule(5, 4, orgA, "old"), purgeRelease(15, 1, purgePendingID)
	oldModule.DeletedAt, oldRelease.DeletedAt = gone, gone
	e.releases = &purgeReleases{releases: []models.ModuleRelease{
		purgeRelease(10, 1, acceptedStatusID), purgeRelease(11, 1, purgePendingID), purgeRelease(12, 2, acceptedStatusID),
		purgeRelease(13, 3, acceptedStatusID), purgeRelease(14, 4, acceptedStatusID), oldRelease,
	}}
	e.modules = &purgeModules{releases: e.releases, modules: []models.Module{
		purgeModule(1, 4, orgA, "alpha"), purgeModule(2, 4, orgA, "beta"), // organization A
		purgeModule(3, 5, orgB, "gamma"), // organization B
		purgeModule(4, 3, "", "pub"),     // a public module of a developer
		oldModule,
	}}

	p := properties.NewProperties()
	e.moduleFolder, e.releaseFolder = t.TempDir(), t.TempDir()
	p.Set("module_folder", e.moduleFolder)
	p.Set("release_folder", e.releaseFolder)
	p.Set("dev_folder", "dev")
	userService := services.NewUserService(fakeDeveloperRepo{}, fakeAccountRepo{}, nil, nil, p)
	ownership := services.NewModuleOwnershipService(e.owners, purgeOwnerTypes{}, fakeDevOwnerRepo{})
	releaseService := services.NewReleaseService(e.releases, purgeStatuses{}, ownership, userService, p, nil)
	moduleService, err := services.NewModuleService(e.modules, userService, p, ownership, fakeKeywordRepo{}, releaseService)
	if err != nil {
		t.Fatal(err)
	}

	// a source folder and a release file per module
	for _, f := range e.files() {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	h := NewPurgeHandler(moduleService)
	e.r = gin.New()
	e.r.POST("/internal/purge/prepare", h.Prepare)
	e.r.POST("/internal/purge/delete", h.Delete)
	return e
}

// files are one source file and one release file per module: A (alpha, beta), B (gamma), the developer's (pub)
func (e *purgeEnv) files() map[string]string {
	src := func(org string, id string) string { return filepath.Join(e.moduleFolder, "orgs", org, id, "a.eva") }
	rel := func(owner string, repr string) string {
		return filepath.Join(e.releaseFolder, "owner-"+owner, repr, "1.0.0", "dist.tar.gz")
	}
	return map[string]string{
		"src alpha": src(orgA, "1"), "src beta": src(orgA, "2"), "src gamma": src(orgB, "3"),
		"rel alpha": rel("4", "alpha"), "rel beta": rel("4", "beta"), "rel gamma": rel("5", "gamma"), "rel pub": rel("3", "pub"),
	}
}

func (e *purgeEnv) exists(name string) bool {
	_, err := os.Stat(e.files()[name])
	return err == nil
}

func (e *purgeEnv) post(route string, body string) (int, map[string]any) {
	req := httptest.NewRequest(http.MethodPost, "/internal/purge/"+route, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func purgeBody(ownerType string, id string) string {
	b, _ := json.Marshal(map[string]any{"purgeId": "p1", "owner": map[string]string{"type": ownerType, "id": id}})
	return string(b)
}

// wantCounts compares the "counts" of an answer with the expected modules, releases, pending releases and owners
func wantCounts(t *testing.T, what string, out map[string]any, modules, releases, pending, owners float64) {
	t.Helper()
	counts, _ := out["counts"].(map[string]any)
	want := map[string]float64{"modules": modules, "releases": releases, "pendingReleases": pending, "owners": owners}
	for k, v := range want {
		if counts[k] != v {
			t.Errorf("%s: counts[%s] = %v, want %v (all: %v)", what, k, counts[k], v, counts)
		}
	}
}

func (e *purgeEnv) assertNothingDeleted(t *testing.T, what string) {
	t.Helper()
	if len(e.modules.modules) != 5 || len(e.releases.releases) != 6 || len(e.owners.deleted) != 0 {
		t.Errorf("%s: %d modules, %d releases, %d owners deleted, want nothing deleted (5, 6, 0)", what, len(e.modules.modules), len(e.releases.releases), len(e.owners.deleted))
	}
	for name := range e.files() {
		if !e.exists(name) {
			t.Errorf("%s: file %s is gone", what, name)
		}
	}
}

func TestPurgePrepareCountsAndWritesNothing(t *testing.T) {
	e := newPurgeEnv(t)
	code, out := e.post("prepare", purgeBody("org", orgA))
	if code != http.StatusOK || out["ready"] != true {
		t.Fatalf("prepare: want 200 ready, got %d %v", code, out)
	}
	if blockers, ok := out["blockers"].([]any); !ok || len(blockers) != 0 {
		t.Errorf("prepare: blockers = %v, want an empty list", out["blockers"])
	}
	// a pending release in review is no blocker: it is counted with the others
	wantCounts(t, "prepare org A", out, 3, 4, 1, 1)
	e.assertNothingDeleted(t, "prepare")
}

func TestPurgeDeleteRemovesTheOrgAndNothingElse(t *testing.T) {
	e := newPurgeEnv(t)
	code, out := e.post("delete", purgeBody("org", orgA))
	if code != http.StatusOK || out["done"] != true {
		t.Fatalf("delete: want 200 done, got %d %v", code, out)
	}
	wantCounts(t, "delete org A", out, 3, 4, 1, 1)

	// organization A is gone: modules, releases (the pending one too), source and package files, owner row
	if len(e.modules.modules) != 2 || e.modules.modules[0].ID != 3 || e.modules.modules[1].ID != 4 {
		t.Errorf("modules left: %+v, want organization B's module 3 and the public module 4", e.modules.modules)
	}
	if len(e.releases.releases) != 2 || e.releases.releases[0].ID != 13 || e.releases.releases[1].ID != 14 {
		t.Errorf("releases left: %+v, want 13 and 14", e.releases.releases)
	}
	if len(e.owners.deleted) != 1 || e.owners.deleted[0] != 4 {
		t.Errorf("owner rows deleted: %v, want only organization A's (4)", e.owners.deleted)
	}
	for _, name := range []string{"src alpha", "src beta", "rel alpha", "rel beta"} {
		if e.exists(name) {
			t.Errorf("file %s of organization A is still there", name)
		}
	}
	// another organization's and a public module's data is untouched
	for _, name := range []string{"src gamma", "rel gamma", "rel pub"} {
		if !e.exists(name) {
			t.Errorf("file %s of another owner was removed", name)
		}
	}

	// delete again: idempotent, done with zero counts, nothing more removed
	code, out = e.post("delete", purgeBody("org", orgA))
	if code != http.StatusOK || out["done"] != true {
		t.Fatalf("second delete: want 200 done, got %d %v", code, out)
	}
	wantCounts(t, "second delete org A", out, 0, 0, 0, 0)
	if len(e.modules.modules) != 2 || len(e.releases.releases) != 2 || len(e.owners.deleted) != 1 {
		t.Errorf("second delete changed data: %d modules, %d releases, %d owners deleted", len(e.modules.modules), len(e.releases.releases), len(e.owners.deleted))
	}
}

// an organization the server holds nothing for, a team and a user: done, zero counts, no data touched
func TestPurgeOwnersTheServerHoldsNothingFor(t *testing.T) {
	e := newPurgeEnv(t)
	other := "0a0a0a0a-1b1b-4c1c-8d1d-2e2e2e2e2e2e"
	for _, tc := range []struct{ name, ownerType, id string }{
		{"an organization with no data", "org", other},
		{"a team", "team", "t1"},
		{"a user", "user", "u1"},
	} {
		for _, route := range []string{"prepare", "delete"} {
			code, out := e.post(route, purgeBody(tc.ownerType, tc.id))
			if code != http.StatusOK {
				t.Fatalf("%s %s: want 200, got %d %v", route, tc.name, code, out)
			}
			wantCounts(t, route+" "+tc.name, out, 0, 0, 0, 0)
		}
	}
	e.assertNothingDeleted(t, "owners with no data")
}

func TestPurgeRefusesInvalidRequests(t *testing.T) {
	e := newPurgeEnv(t)
	for name, body := range map[string]string{
		"not json":              "{",
		"empty body":            "",
		"no purge id":           `{"owner":{"type":"org","id":"` + orgA + `"}}`,
		"no owner id":           purgeBody("org", ""),
		"unknown owner type":    purgeBody("galaxy", "g1"),
		"no owner type":         purgeBody("", "x"),
		"an org id, no UUID":    purgeBody("org", "7"),
		"an org id in capitals": purgeBody("org", strings.ToUpper(orgA)),
	} {
		for _, route := range []string{"prepare", "delete"} {
			if code, _ := e.post(route, body); code != http.StatusBadRequest {
				t.Errorf("%s with %s: want 400, got %d", route, name, code)
			}
		}
	}
	e.assertNothingDeleted(t, "invalid requests")
}
