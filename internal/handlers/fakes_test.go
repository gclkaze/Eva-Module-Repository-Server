package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
)

// The tests drive the real handlers and services over in-memory repositories (no database).
// Embedded interfaces stay nil: a test that reaches a method it did not fake panics.

type fakeModuleRepo struct {
	repositories.ModuleRepository
	modules []models.Module
}

func (f *fakeModuleRepo) FindByID(id uint, preload bool) (*models.Module, error) {
	for i := range f.modules {
		if f.modules[i].ID == id {
			return &f.modules[i], nil
		}
	}
	return nil, nil
}

func (f *fakeModuleRepo) FindByNameOrReprNameOrRepoName(name string) (*models.Module, error) {
	for i := range f.modules {
		if f.modules[i].RepoName == name {
			return &f.modules[i], nil
		}
	}
	return nil, nil
}

func (f *fakeModuleRepo) GetAuthorAndDownloads(moduleID uint) (string, uint64, error) {
	return "ada", 42, nil
}

type fakeReleaseRepo struct {
	repositories.ReleaseRepository
	releases []models.ModuleRelease
}

func (f *fakeReleaseRepo) forModule(modID uint, accepted bool) []models.ModuleRelease {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.ModuleID == modID && (!accepted || r.StatusID == acceptedStatusID) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeReleaseRepo) GetModuleRelease(modID uint, releaseID uint) (*models.ModuleRelease, error) {
	for _, r := range f.forModule(modID, false) {
		if r.ID == releaseID {
			return &r, nil
		}
	}
	return nil, nil
}

func (f *fakeReleaseRepo) GetModuleReleases(modID uint) ([]models.ModuleRelease, error) {
	return f.forModule(modID, false), nil
}

func (f *fakeReleaseRepo) GetModuleReleasesWithStatus(modID uint, statusID uint) ([]models.ModuleRelease, error) {
	return f.forModule(modID, true), nil
}

func (f *fakeReleaseRepo) GetModuleReleaseByVersion(modID uint, version string) (*models.ModuleRelease, error) {
	for _, r := range f.forModule(modID, false) {
		if r.Version == version {
			return &r, nil
		}
	}
	return nil, nil
}

func (f *fakeReleaseRepo) GetModuleReleaseByVersionAndStatus(modID uint, version string, statusID uint) (*models.ModuleRelease, error) {
	for _, r := range f.forModule(modID, true) {
		if r.Version == version {
			return &r, nil
		}
	}
	return nil, nil
}

func (f *fakeReleaseRepo) GetLastModuleRelease(modID uint, statusID uint) (*models.ModuleRelease, error) {
	rels := f.forModule(modID, true)
	if len(rels) == 0 {
		return nil, nil
	}
	return &rels[0], nil
}

func (f *fakeReleaseRepo) SearchModuleReleasesByTags(modID uint, tags []string) ([]models.ModuleRelease, error) {
	return f.forModule(modID, true), nil
}

type fakeStatusRepo struct{ repositories.ReleaseStatusRepository }

const acceptedStatusID = 3

func (fakeStatusRepo) GetStatus(t repositories.ReleaseStatusTypeDef) (*models.ModuleReleaseStatus, error) {
	st := &models.ModuleReleaseStatus{Label: t.String()}
	st.ID = acceptedStatusID
	return st, nil
}

// testRouter serves the public read routes of routes/router.go.
func testRouter(t *testing.T, mods []models.Module, rels []models.ModuleRelease) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	p := properties.NewProperties()
	p.Set("module_folder", t.TempDir())
	p.Set("release_folder", t.TempDir())
	p.Set("dev_folder", "dev")

	releaseService := services.NewReleaseService(&fakeReleaseRepo{releases: rels}, fakeStatusRepo{}, nil, nil, p, nil)
	moduleService, err := services.NewModuleService(&fakeModuleRepo{modules: mods}, nil, p, nil, nil, releaseService)
	if err != nil {
		t.Fatal(err)
	}
	moduleHandler := NewModuleHandler(moduleService)
	releaseHandler := NewReleaseHandler(releaseService)
	downloadHandler := NewDownloadHandler(services.NewDownloadService(moduleService, p))

	r := gin.New()
	api := r.Group("/api")
	api.GET("/modules/:id", moduleHandler.FindByID)
	api.GET("/modules/info", moduleHandler.GetModuleInfo)
	api.GET("/modules/latest", moduleHandler.GetLatestVersions)
	api.GET("/releases/latest/:module", releaseHandler.GetModuleLatestRelease)
	api.GET("/releases/:id", releaseHandler.GetModuleReleases)
	api.GET("/releases/:id/release/:releaseId", releaseHandler.GetModuleRelease)
	api.GET("/releases/:id/search", releaseHandler.SearchByKeywords)
	api.GET("/download/release/:release", downloadHandler.DownloadPublicRelease)
	return r
}

func testModule(id uint, repoName string) models.Module {
	m := models.Module{Title: repoName, Repr: repoName, Description: "d", RepoName: repoName}
	m.ID = id
	return m
}

func testRelease(id uint, modID uint, version string, accepted bool) models.ModuleRelease {
	at := time.Date(2026, 1, int(id), 10, 0, 0, 0, time.UTC)
	r := models.ModuleRelease{ModuleID: modID, Version: version, ReleasedAt: &at}
	r.ID = id
	if accepted {
		r.StatusID = acceptedStatusID
		r.Status = models.ModuleReleaseStatus{Label: "accepted"}
	}
	r.Creator = models.Developer{Handle: "ada"}
	r.Statistics = &models.ReleaseStatistics{DownloadCount: 7}
	return r
}

func get(t *testing.T, r *gin.Engine, url string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s: body is not JSON: %q", url, rec.Body.String())
	}
	return rec.Code, body
}
