package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
)

// Release integrity (R2): suggest builds dist.tar.gz, the public release carries its sha256,
// and a second accepted release of one version of a module is refused with 409.
// The tests drive the real handlers and services over in-memory repositories (fakes_test.go has the others).

const pendingStatusID = 1

// integrityStatusRepo gives every status its own id, as the database does.
type integrityStatusRepo struct{ repositories.ReleaseStatusRepository }

func (integrityStatusRepo) GetStatus(t repositories.ReleaseStatusTypeDef) (*models.ModuleReleaseStatus, error) {
	st := &models.ModuleReleaseStatus{Label: t.String()}
	switch t.String() {
	case repositories.Pending.String():
		st.ID = pendingStatusID
	case repositories.Accepted.String():
		st.ID = acceptedStatusID
	default:
		st.ID = 9
	}
	return st, nil
}

type integrityStatRepo struct{ repositories.ReleaseStatisticsRepository }

func (integrityStatRepo) Create(rel *models.ModuleRelease) (*models.ReleaseStatistics, error) {
	return &models.ReleaseStatistics{}, nil
}

type integrityReleaseRepo struct {
	repositories.ReleaseRepository
	releases []models.ModuleRelease
	modules  []models.Module // to tell whose a release is
}

// GetOrgReleasesWithStatus answers like the SQL: the releases with the status of the modules the organization owns, oldest first
func (f *integrityReleaseRepo) GetOrgReleasesWithStatus(orgRef string, statusID uint) ([]models.ModuleRelease, error) {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		for _, m := range f.modules {
			if m.ID == r.ModuleID && m.Owner.IsOrganization() && m.Owner.OrgRef == orgRef && r.StatusID == statusID {
				out = append(out, r)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (f *integrityReleaseRepo) Create(rel *models.ModuleRelease) error {
	rel.ID = uint(len(f.releases) + 1)
	f.releases = append(f.releases, *rel)
	return nil
}

func (f *integrityReleaseRepo) FindByID(id uint) (*models.ModuleRelease, error) {
	for i := range f.releases {
		if f.releases[i].ID == id {
			return &f.releases[i], nil
		}
	}
	return nil, nil
}

func (f *integrityReleaseRepo) Update(mr *models.ModuleRelease) error {
	for i := range f.releases {
		if f.releases[i].ID == mr.ID {
			f.releases[i] = *mr
		}
	}
	return nil
}

func (f *integrityReleaseRepo) GetModuleReleasesWithStatus(modID uint, statusID uint) ([]models.ModuleRelease, error) {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.ModuleID == modID && r.StatusID == statusID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *integrityReleaseRepo) GetModuleReleaseByVersionAndStatus(modID uint, version string, statusID uint) (*models.ModuleRelease, error) {
	for _, r := range f.releases {
		if r.ModuleID == modID && r.Version == version && r.StatusID == statusID {
			return &r, nil
		}
	}
	return nil, nil
}

// FindByModuleIDAndVersionExceptOne and DeleteModuleRelease are what accept used to replace an older release of the version.
func (f *integrityReleaseRepo) FindByModuleIDAndVersionExceptOne(id uint, modID uint, version string) (*models.ModuleRelease, error) {
	for _, r := range f.releases {
		if r.ID != id && r.ModuleID == modID && r.Version == version {
			return &r, nil
		}
	}
	return nil, nil
}

func (f *integrityReleaseRepo) DeleteModuleRelease(userID uint, modID uint, releaseID uint) (bool, error) {
	for i := range f.releases {
		if f.releases[i].ID == releaseID {
			f.releases = append(f.releases[:i], f.releases[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (f *integrityReleaseRepo) GetModuleRelease(modID uint, releaseID uint) (*models.ModuleRelease, error) {
	for _, r := range f.releases {
		if r.ModuleID == modID && r.ID == releaseID {
			return &r, nil
		}
	}
	return nil, nil
}

func (f *integrityReleaseRepo) GetModuleReleases(modID uint) ([]models.ModuleRelease, error) {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.ModuleID == modID && r.ReleasedAt != nil {
			out = append(out, r)
		}
	}
	return out, nil
}

type integrityEnv struct {
	router        *gin.Engine
	repo          *integrityReleaseRepo
	releaseFolder string
	releases      *services.ReleaseService
	devCopy       string // the working copy of module 1
}

// newIntegrityEnv serves module 1 (owner user 5) whose working copy holds one file, with the given releases already stored.
func newIntegrityEnv(t *testing.T, releases []models.ModuleRelease) *integrityEnv {
	return newIntegrityEnvFor(t, releases, testModule(1, "alpha"), "dev/5/1", nil)
}

// newIntegrityEnvFor serves module mod (id 1) whose working copy is at srcRel under the module folder;
// developers are the accounts the developer lookup knows.
func newIntegrityEnvFor(t *testing.T, releases []models.ModuleRelease, mod models.Module, srcRel string, developers map[uint]models.Developer, more ...models.Module) *integrityEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	modRepo := &fakeModuleRepo{modules: append([]models.Module{mod}, more...)}
	p := properties.NewProperties()
	modRepo.moduleFolder = t.TempDir()
	modRepo.releaseFolder = t.TempDir()
	p.Set("module_folder", modRepo.moduleFolder)
	p.Set("release_folder", modRepo.releaseFolder)
	p.Set("dev_folder", "dev")

	// the working copy of module 1: developer 0 (the fake owner lookup), module 1
	devCopy := filepath.Join(modRepo.moduleFolder, filepath.FromSlash(srcRel))
	if err := os.MkdirAll(devCopy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(devCopy, "a.eva"), []byte("x = 1\ny = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := &integrityReleaseRepo{releases: releases, modules: modRepo.modules}
	userService := services.NewUserService(fakeDeveloperRepo{devs: developers}, fakeAccountRepo{}, nil, nil, p)
	ownershipService := services.NewModuleOwnershipService(nil, nil, fakeDevOwnerRepo{})
	releaseService := services.NewReleaseService(repo, integrityStatusRepo{}, ownershipService, userService, p, integrityStatRepo{})
	moduleService, err := services.NewModuleService(modRepo, userService, p, ownershipService, fakeKeywordRepo{}, releaseService)
	if err != nil {
		t.Fatal(err)
	}
	moduleHandler := NewModuleHandler(moduleService)
	releaseHandler := NewReleaseHandler(releaseService)

	r := gin.New()
	api := r.Group("/api")
	api.POST("/modules/suggest", func(c *gin.Context) {
		c.Set("userId", uint(5)) // the module owner
		moduleHandler.SuggestRelease(c)
	})
	api.POST("/as/modules/suggest", asUser(moduleHandler.SuggestRelease))
	api.POST("/supervise/accept/release/:releaseId", releaseHandler.AcceptRelease)
	inner := r.Group("/internal/api")
	inner.Use(func(c *gin.Context) {
		c.Set("orgId", c.GetHeader("X-Org-ID"))
		c.Set("orgRole", c.GetHeader("X-Org-Role"))
		c.Next()
	})
	inner.POST("/org/accept/release/:releaseId", releaseHandler.AcceptOrgRelease)
	inner.GET("/org/pending/releases", releaseHandler.PendingOrgReleases)
	api.GET("/releases/:id", releaseHandler.GetModuleReleases)
	api.GET("/releases/:id/release/:releaseId", releaseHandler.GetModuleRelease)
	return &integrityEnv{router: r, repo: repo, releaseFolder: modRepo.releaseFolder, releases: releaseService, devCopy: devCopy}
}

func (e *integrityEnv) post(t *testing.T, path string, form url.Values) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec.Code
}

func (e *integrityEnv) suggest(t *testing.T, version string) int {
	return e.post(t, "/api/modules/suggest", url.Values{"modId": {"1"}, "version": {version}})
}

func (e *integrityEnv) accept(t *testing.T, releaseID string) int {
	return e.post(t, "/api/supervise/accept/release/"+releaseID, nil)
}

// distFiles lists every dist.tar.gz under the release folder.
func (e *integrityEnv) distFiles() []string {
	var found []string
	filepath.WalkDir(e.releaseFolder, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "dist.tar.gz" {
			found = append(found, path)
		}
		return nil
	})
	return found
}

func pendingRelease(id uint, version string) models.ModuleRelease {
	r := models.ModuleRelease{ModuleID: 1, Version: version, StatusID: pendingStatusID, Status: models.ModuleReleaseStatus{Label: "pending"}}
	r.ID = id
	return r
}

func acceptedRelease(id uint, version string) models.ModuleRelease {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	r := models.ModuleRelease{ModuleID: 1, Version: version, ReleasedAt: &at, StatusID: acceptedStatusID, Status: models.ModuleReleaseStatus{Label: "accepted"}}
	r.ID = id
	return r
}

// R2: dist.tar.gz is built when the release is suggested.
func TestSuggestBuildsDist(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	if code := e.suggest(t, "1.0.0"); code != http.StatusOK {
		t.Fatalf("suggest: status %d, want 200", code)
	}
	if len(e.distFiles()) == 0 {
		t.Error("no dist.tar.gz exists right after suggest")
	}
}

// R2: the public release carries the sha256 of the dist.tar.gz that is served.
func TestPublicReleaseHasSha256(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	if code := e.suggest(t, "1.0.0"); code != http.StatusOK {
		t.Fatalf("suggest: status %d, want 200", code)
	}
	if code := e.accept(t, "1"); code != http.StatusOK {
		t.Fatalf("accept: status %d, want 200", code)
	}
	dists := e.distFiles()
	if len(dists) != 1 {
		t.Fatalf("%d dist.tar.gz files after accept, want 1", len(dists))
	}
	data, err := os.ReadFile(dists[0])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := hex.EncodeToString(sum[:])

	_, body := get(t, e.router, "/api/releases/1/release/1")
	if got := body["value"].(map[string]any)["sha256"]; got != want {
		t.Errorf("public release sha256 = %v, want %s (the sha256 of dist.tar.gz)", got, want)
	}
}

// R2: a second accepted release of the same version is refused; the first one stays as it was.
func TestSecondAcceptedReleaseOfAVersionIsRefused(t *testing.T) {
	e := newIntegrityEnv(t, []models.ModuleRelease{acceptedRelease(1, "1.0.0"), pendingRelease(2, "1.0.0")})
	if code := e.accept(t, "2"); code != http.StatusConflict {
		t.Errorf("accept of a second release of version 1.0.0: status %d, want 409", code)
	}
	first, _ := e.repo.FindByID(1)
	if first == nil || first.Status.Label != "accepted" {
		t.Error("the first accepted release of version 1.0.0 is gone or no longer accepted")
	}
}

// R2: a version that the module has accepted cannot be suggested again.
func TestSuggestOfAnAcceptedVersionIsRefused(t *testing.T) {
	e := newIntegrityEnv(t, []models.ModuleRelease{acceptedRelease(1, "1.0.0")})
	if code := e.suggest(t, "1.0.0"); code != http.StatusConflict {
		t.Errorf("suggest of accepted version 1.0.0: status %d, want 409", code)
	}
}

// Many accepted versions of one module stay: two different versions both remain accepted.
func TestTwoAcceptedVersionsBothStay(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	for i, version := range []string{"1.0.0", "1.1.0"} {
		if code := e.suggest(t, version); code != http.StatusOK {
			t.Fatalf("suggest %s: status %d, want 200", version, code)
		}
		if code := e.accept(t, string(rune('1'+i))); code != http.StatusOK {
			t.Fatalf("accept %s: status %d, want 200", version, code)
		}
	}
	_, body := get(t, e.router, "/api/releases/1")
	releases, _ := body["value"].([]any)
	if len(releases) != 2 {
		t.Errorf("%d accepted releases listed, want 2", len(releases))
	}
	if len(e.distFiles()) != 2 {
		t.Errorf("%d dist.tar.gz files, want 2 (one per version)", len(e.distFiles()))
	}
}
