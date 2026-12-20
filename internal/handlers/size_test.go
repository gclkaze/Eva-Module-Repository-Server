package handlers

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// S10: accepting a release records the size of its dist.tar.gz and the public release shows it as size.
func TestAcceptedReleaseShowsDistSize(t *testing.T) {
	rel := testRelease(1, 1, "1.0.0", false)
	rel.Status = models.ModuleReleaseStatus{Label: "pending"}
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "alpha")}}
	r := testRouterWith(t, repo, []models.ModuleRelease{rel})

	// the module's files, where the dev copy of module 1 lives
	devCopy := filepath.Join(repo.moduleFolder, "dev", "0", "1")
	if err := os.MkdirAll(devCopy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(devCopy, "a.eva"), []byte("x = 1\ny = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/supervise/accept/release/1", nil))
	if rec.Code != 200 {
		t.Fatalf("accept: status %d body %s, want 200", rec.Code, rec.Body.String())
	}

	var distSize int64
	filepath.WalkDir(repo.releaseFolder, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "dist.tar.gz" {
			info, _ := d.Info()
			distSize = info.Size()
		}
		return nil
	})
	if distSize == 0 {
		t.Fatal("no dist.tar.gz was built by accept")
	}

	_, body := get(t, r, "/api/releases/1/release/1")
	if got := body["value"].(map[string]any)["size"]; got != float64(distSize) {
		t.Errorf("public release size = %v, want %d (the dist.tar.gz bytes)", got, distSize)
	}
}
