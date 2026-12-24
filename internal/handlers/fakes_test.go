package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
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
	updated []models.Module // modules saved through Update

	developers   map[uint]models.Developer // the developers the service knows (by id)
	accountRoles map[uint]uint             // the user accounts the service knows (id -> role id)

	// folders of the services, set by testRouterWith
	moduleFolder  string
	releaseFolder string
}

// fakeDeveloperRepo knows the developers it is given (nil map: none)
type fakeDeveloperRepo struct {
	repositories.DeveloperRepository
	devs map[uint]models.Developer
}

func (f fakeDeveloperRepo) FindByID(id uint) (*models.Developer, error) {
	if d, ok := f.devs[id]; ok {
		return &d, nil
	}
	return nil, nil
}

// asUser runs a handler as the developer named by the X-Test-User header (the real login middleware sets "userId")
func asUser(h gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, _ := strconv.Atoi(c.GetHeader("X-Test-User"))
		c.Set("userId", uint(id))
		h(c)
	}
}

type fakeKeywordRepo struct{ repositories.KeywordRepository }

func (fakeKeywordRepo) FindByLabel(label string) (*models.Keyword, error) { return nil, nil }
func (fakeKeywordRepo) Create(k *models.Keyword) error                    { return nil }

type fakeDevOwnerRepo struct{ repositories.DeveloperModuleOwnerRepository }

func (fakeDevOwnerRepo) FindByDevAndModOwner(mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error) {
	return &models.DeveloperModuleOwner{}, nil
}

// fakeAccountRepo knows the users it is given (user id -> role id; nil map: none), so by default every user has no
// permissions and the module owner check decides.
type fakeAccountRepo struct {
	repositories.UserAccountRepository
	roles map[uint]uint
}

func (f fakeAccountRepo) GetByID(id uint) (*models.UserAccount, error) {
	if role, ok := f.roles[id]; ok {
		return &models.UserAccount{RoleID: role}, nil
	}
	return nil, nil
}

// fakeRoleRepo: role supervisorRoleID may change release statuses, any other role may do nothing
type fakeRoleRepo struct{ repositories.UserRoleRepository }

const supervisorRoleID = 2

func (fakeRoleRepo) FindByID(id uint) (*models.UserRole, error) {
	role := &models.UserRole{}
	if id == supervisorRoleID {
		role.Permissions = []models.UserPermission{{Value: models.ChangeReleaseStatuses.String()}}
	}
	return role, nil
}

func (f *fakeModuleRepo) FindByID(id uint, preload bool) (*models.Module, error) {
	for i := range f.modules {
		if f.modules[i].ID == id {
			return &f.modules[i], nil
		}
	}
	return nil, nil
}

// inChannel is what repositories.ownerScope does in SQL: org "" is General (no organization module),
// an organization id is the Org channel (that organization's modules only)
func inChannel(m *models.Module, org string) bool {
	if org == "" {
		return !m.Owner.IsOrganization()
	}
	return m.Owner.IsOrganization() && m.Owner.OrgRef == org
}

func (f *fakeModuleRepo) FindByNameOrReprNameOrRepoName(name string, org string) (*models.Module, error) {
	for i := range f.modules {
		if f.modules[i].RepoName == name && inChannel(&f.modules[i], org) {
			return &f.modules[i], nil
		}
	}
	return nil, nil
}

// matching returns the modules of the channel whose repo name contains one of the words (all of them without words)
func (f *fakeModuleRepo) matching(words []string, org string) []models.Module {
	var out []models.Module
	for i := range f.modules {
		if !inChannel(&f.modules[i], org) {
			continue
		}
		hit := len(words) == 0
		for _, w := range words {
			hit = hit || strings.Contains(f.modules[i].RepoName, w)
		}
		if hit {
			out = append(out, f.modules[i])
		}
	}
	return out
}

func (f *fakeModuleRepo) SearchByKeywords(tags []string, org string) ([]models.Module, error) {
	return f.matching(tags, org), nil
}

func (f *fakeModuleRepo) SearchByComponents(nameTags []string, descrTags []string, tags []string, q []string, sort string, page int, pageSize int, visibility string, org string) ([]models.Module, int64, error) {
	words := append(append(append(append([]string{}, nameTags...), descrTags...), tags...), q...)
	var found []models.Module
	for _, m := range f.matching(words, org) {
		if visibility == "" || m.Visibility == visibility {
			found = append(found, m)
		}
	}
	return found, int64(len(found)), nil
}

// ReprExistsExcept answers like the repository: another module of the same owner has the repr.
func (f *fakeModuleRepo) ReprExistsExcept(ownerID uint, id uint, repr string) (bool, error) {
	for i := range f.modules {
		if f.modules[i].OwnerID == ownerID && f.modules[i].Repr == repr && f.modules[i].ID != id {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeModuleRepo) Delete(id uint) (bool, error) {
	for i := range f.modules {
		if f.modules[i].ID == id {
			f.modules = append(f.modules[:i], f.modules[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeModuleRepo) Update(mod *models.Module) error {
	f.updated = append(f.updated, *mod)
	return nil
}

// GetAuthorAndDownloads answers like the SQL: a developer owner has a handle, an organization owner has its id
func (f *fakeModuleRepo) GetAuthorAndDownloads(moduleID uint) (string, string, uint64, error) {
	for i := range f.modules {
		if f.modules[i].ID == moduleID && f.modules[i].Owner.IsOrganization() {
			return "", f.modules[i].Owner.OrgRef, 42, nil
		}
	}
	return "ada", "", 42, nil
}

type fakeReleaseRepo struct {
	repositories.ReleaseRepository
	releases []models.ModuleRelease
}

// GetModuleReleasesIDs: the module's releases are not deleted one by one here
func (f *fakeReleaseRepo) GetModuleReleasesIDs(id uint) ([]uint, error) { return nil, nil }

func (f *fakeReleaseRepo) forModule(modID uint, accepted bool) []models.ModuleRelease {
	var out []models.ModuleRelease
	for _, r := range f.releases {
		if r.ModuleID == modID && (!accepted || r.StatusID == acceptedStatusID) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeReleaseRepo) GetReleaseCountForModule(modID uint, statusID uint) (int64, error) {
	return int64(len(f.forModule(modID, true))), nil
}

func (f *fakeReleaseRepo) FindByID(id uint) (*models.ModuleRelease, error) {
	for i := range f.releases {
		if f.releases[i].ID == id {
			return &f.releases[i], nil
		}
	}
	return nil, nil
}

func (f *fakeReleaseRepo) FindByModuleIDAndVersionExceptOne(id uint, modID uint, version string) (*models.ModuleRelease, error) {
	return nil, nil
}

func (f *fakeReleaseRepo) Update(mr *models.ModuleRelease) error {
	for i := range f.releases {
		if f.releases[i].ID == mr.ID {
			f.releases[i] = *mr
		}
	}
	return nil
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
	return testRouterWith(t, &fakeModuleRepo{modules: mods}, rels)
}

func testRouterWith(t *testing.T, modRepo *fakeModuleRepo, rels []models.ModuleRelease) *gin.Engine {
	r, _ := testRouterWithRepo(t, modRepo, rels)
	return r
}

// testRouterWithRepo also answers the release repository, so a test can read the status a call left
func testRouterWithRepo(t *testing.T, modRepo *fakeModuleRepo, rels []models.ModuleRelease) (*gin.Engine, *fakeReleaseRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	p := properties.NewProperties()
	modRepo.moduleFolder = t.TempDir()
	modRepo.releaseFolder = t.TempDir()
	p.Set("module_folder", modRepo.moduleFolder)
	p.Set("release_folder", modRepo.releaseFolder)
	p.Set("dev_folder", "dev")

	userService := services.NewUserService(fakeDeveloperRepo{devs: modRepo.developers}, fakeAccountRepo{roles: modRepo.accountRoles}, nil, fakeRoleRepo{}, p)
	ownershipService := services.NewModuleOwnershipService(nil, nil, fakeDevOwnerRepo{})
	relRepo := &fakeReleaseRepo{releases: rels}
	releaseService := services.NewReleaseService(relRepo, fakeStatusRepo{}, ownershipService, userService, p, nil)
	moduleService, err := services.NewModuleService(modRepo, userService, p, ownershipService, fakeKeywordRepo{}, releaseService)
	if err != nil {
		t.Fatal(err)
	}
	moduleHandler := NewModuleHandler(moduleService)
	releaseHandler := NewReleaseHandler(releaseService)
	downloadHandler := NewDownloadHandler(services.NewDownloadService(moduleService, p))

	r := gin.New()
	api := r.Group("/api")
	// the read routes are on both engines, as in routes/router.go (addReadRoutes)
	addReads := func(g *gin.RouterGroup) {
		g.GET("/modules/:id", moduleHandler.FindByID)
		g.GET("/modules/info", moduleHandler.GetModuleInfo)
		// the latest-versions route is registered by name so this file also compiles on the commit before it existed
		if m := reflect.ValueOf(moduleHandler).MethodByName("GetLatestVersions"); m.IsValid() {
			g.GET("/modules/latest", m.Interface().(func(*gin.Context)))
		}
		g.GET("/modules/search", moduleHandler.SearchModulesByComponents)
		g.GET("/modules/search-tags", moduleHandler.SearchModulesByTags) // a handler with no route in routes/router.go
		g.GET("/releases/latest/:module", releaseHandler.GetModuleLatestRelease)
		g.GET("/releases/:id", releaseHandler.GetModuleReleases)
		g.GET("/releases/:id/release/:releaseId", releaseHandler.GetModuleRelease)
		g.GET("/releases/:id/search", releaseHandler.SearchByKeywords)
		g.GET("/download/release/:release", downloadHandler.DownloadPublicRelease)
	}
	addReads(api)
	api.GET("/download/auth/release/:release", asUser(downloadHandler.AuthUserDownloadSpecificRelease))
	api.POST("/supervise/accept/release/:releaseId", releaseHandler.AcceptRelease)
	api.POST("/supervise/visibility/:moduleId", moduleHandler.SetVisibility)
	api.POST("/modules/update", func(c *gin.Context) {
		c.Set("userId", uint(5)) // the module owner
		moduleHandler.Update(c)
	})
	api.POST("/supervise/reject/release/:releaseId", releaseHandler.RejectRelease)
	// the logged-in developer is named by a header; the public port never sets an organization
	api.POST("/as/modules/update", asUser(moduleHandler.Update))
	api.POST("/as/modules/delete", asUser(moduleHandler.Delete))
	api.POST("/as/modules/upload", asUser(moduleHandler.Upload))
	api.POST("/modules/delete", func(c *gin.Context) {
		c.Set("userId", uint(5)) // a developer; the public port never sets an organization
		moduleHandler.Delete(c)
	})
	// the internal port: the Wizard's org, role and user headers become the context keys (the real
	// middleware does the same: routes/internal_test.go); these routes exist on the internal engine only
	inner := r.Group("/internal/api")
	inner.Use(func(c *gin.Context) {
		c.Set("orgId", c.GetHeader("X-Org-ID"))
		c.Set("orgRole", c.GetHeader("X-Org-Role"))
		c.Set(middleware.InternalContextKey, true)
		c.Next()
	})
	if m := reflect.ValueOf(releaseHandler).MethodByName("AcceptOrgRelease"); m.IsValid() {
		inner.POST("/org/accept/release/:releaseId", m.Interface().(func(*gin.Context)))
	}
	if m := reflect.ValueOf(releaseHandler).MethodByName("RejectOrgRelease"); m.IsValid() {
		inner.POST("/org/reject/release/:releaseId", m.Interface().(func(*gin.Context)))
	}
	inner.POST("/modules/delete", moduleHandler.Delete)
	addReads(inner)
	return r, relRepo
}

func testModule(id uint, repoName string) models.Module {
	m := models.Module{Title: repoName, Repr: repoName, Description: "d", RepoName: repoName}
	m.ID = id
	m.OwnerID = 3
	m.Owner = models.ModuleOwner{EntityID: 5, Type: models.ModuleOwnerType{Label: "Dev"}}
	m.Owner.ID = 3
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
