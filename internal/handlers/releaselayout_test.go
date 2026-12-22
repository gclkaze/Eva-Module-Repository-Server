package handlers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
)

// Q8-08-S1: the startup migration moves old-layout releases (<repo>/<version>) to owner-<owner id>/<repo>/<version>.

// fakeLayoutRepo is the move table and the release list in memory
type fakeLayoutRepo struct {
	repositories.ReleaseLayoutRepository
	refs      []repositories.ReleaseLayoutRef
	moves     []models.ReleaseLayoutMove
	recordErr error
}

func (f *fakeLayoutRepo) ListReleases() ([]repositories.ReleaseLayoutRef, error) { return f.refs, nil }
func (f *fakeLayoutRepo) MoveRecorded(moduleID uint, version string) (bool, error) {
	for _, m := range f.moves {
		if m.ModuleID == moduleID && m.Version == version {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeLayoutRepo) RecordMove(m *models.ReleaseLayoutMove) error {
	if f.recordErr != nil {
		return f.recordErr
	}
	f.moves = append(f.moves, *m)
	return nil
}

func alphaRef() repositories.ReleaseLayoutRef {
	return repositories.ReleaseLayoutRef{ModuleID: 1, Version: "v1.0.0", OwnerID: 3, Repr: "alpha"}
}

func seed(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, folder string, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return string(data)
}

func exists(folder string, name string) bool {
	_, err := os.Stat(filepath.Join(folder, filepath.FromSlash(name)))
	return err == nil
}

// a seeded old-layout release is downloadable after startup, from the new path
func TestOldLayoutReleaseIsDownloadableAfterTheMigration(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "alpha")}}
	rel := testRelease(1, 1, "v1.0.0", true)
	rel.Statistics = nil // no download counter: the fake repository has no database
	r := testRouterWith(t, repo, []models.ModuleRelease{rel})
	seed(t, repo.releaseFolder, map[string]string{"alpha/v1.0.0/dist.tar.gz": "the dist"})

	get := func() (int, string) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/download/release/alpha@1.0.0", nil))
		body, _ := io.ReadAll(rec.Body)
		return rec.Code, string(body)
	}
	if code, _ := get(); code == http.StatusOK {
		t.Fatal("the old-layout release is served before the migration: the serving fallback should be gone")
	}

	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}}
	if err := services.MigrateReleaseLayout(layout, repo.releaseFolder); err != nil {
		t.Fatal(err)
	}
	if code, body := get(); code != http.StatusOK || body != "the dist" {
		t.Errorf("download after the migration: status %d body %q, want 200 \"the dist\"", code, body)
	}
	if got := readFile(t, repo.releaseFolder, "owner-3/alpha/v1.0.0/dist.tar.gz"); got != "the dist" {
		t.Errorf("file at the new path = %q", got)
	}
	if exists(repo.releaseFolder, "alpha/v1.0.0") {
		t.Error("the old folder is still there: the release was copied, not moved")
	}
	if len(layout.moves) != 1 || layout.moves[0].ToPath != filepath.Join(repo.releaseFolder, "owner-3", "alpha", "v1.0.0") {
		t.Errorf("recorded moves = %+v, want one move to the owner path", layout.moves)
	}
}

// a second startup moves nothing
func TestSecondStartupMovesNothing(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{"alpha/v1.0.0/dist.tar.gz": "the dist"})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}}
	for i := 0; i < 2; i++ {
		if err := services.MigrateReleaseLayout(layout, folder); err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
	}
	if len(layout.moves) != 1 {
		t.Errorf("%d moves recorded after two starts, want 1", len(layout.moves))
	}
	if readFile(t, folder, "owner-3/alpha/v1.0.0/dist.tar.gz") != "the dist" {
		t.Error("the release is not at the new path after two starts")
	}
}

// a move that crashed after the rename but before the record is finished quietly at the next start
func TestMovedButUnrecordedReleaseIsSkipped(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{"owner-3/alpha/v1.0.0/dist.tar.gz": "the dist"})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}}
	if err := services.MigrateReleaseLayout(layout, folder); err != nil {
		t.Fatal(err)
	}
	if readFile(t, folder, "owner-3/alpha/v1.0.0/dist.tar.gz") != "the dist" {
		t.Error("the release changed")
	}
}

// both folders exist with different content: startup refuses, names the release, deletes nothing
func TestMigrationRefusesWhenTheTargetExists(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{
		"alpha/v1.0.0/dist.tar.gz":         "old",
		"owner-3/alpha/v1.0.0/dist.tar.gz": "different",
	})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}}
	err := services.MigrateReleaseLayout(layout, folder)
	if err == nil || !strings.Contains(err.Error(), "alpha@v1.0.0") {
		t.Fatalf("error = %v, want one naming the release alpha@v1.0.0", err)
	}
	if readFile(t, folder, "alpha/v1.0.0/dist.tar.gz") != "old" || readFile(t, folder, "owner-3/alpha/v1.0.0/dist.tar.gz") != "different" {
		t.Error("a file was changed or deleted by the refused migration")
	}
	if len(layout.moves) != 0 {
		t.Error("a move was recorded for a refused release")
	}
}

// two modules whose names give the same old folder cannot be told apart on disk: startup refuses, names both, moves nothing
func TestMigrationRefusesWhenTwoReleasesShareAnOldFolder(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{"pdf-tools/v1.0.0/dist.tar.gz": "one of them"})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{
		{ModuleID: 1, Version: "v1.0.0", OwnerID: 3, Repr: "PDF Tools"},
		{ModuleID: 2, Version: "v1.0.0", OwnerID: 4, Repr: "pdf-tools"},
	}}
	err := services.MigrateReleaseLayout(layout, folder)
	if err == nil || !strings.Contains(err.Error(), "PDF Tools@v1.0.0") || !strings.Contains(err.Error(), "pdf-tools@v1.0.0") {
		t.Fatalf("error = %v, want one naming both PDF Tools@v1.0.0 and pdf-tools@v1.0.0", err)
	}
	if readFile(t, folder, "pdf-tools/v1.0.0/dist.tar.gz") != "one of them" || exists(folder, "owner-3") || exists(folder, "owner-4") {
		t.Error("something was moved by the refused migration")
	}
	if len(layout.moves) != 0 {
		t.Error("a move was recorded for a refused release")
	}
}

// the rename cannot happen (the owner folder's place is taken by a file): startup refuses, the source stays
func TestMigrationRefusesWhenTheRenameFails(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{"alpha/v1.0.0/dist.tar.gz": "old", "owner-3": "a file in the way"})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}}
	err := services.MigrateReleaseLayout(layout, folder)
	if err == nil || !strings.Contains(err.Error(), "alpha@v1.0.0") {
		t.Fatalf("error = %v, want one naming the release alpha@v1.0.0", err)
	}
	if readFile(t, folder, "alpha/v1.0.0/dist.tar.gz") != "old" {
		t.Error("the source release was changed or deleted")
	}
}

// the move is not recorded: the folder goes back and startup refuses
func TestMigrationUndoesAMoveThatCannotBeRecorded(t *testing.T) {
	folder := t.TempDir()
	seed(t, folder, map[string]string{"alpha/v1.0.0/dist.tar.gz": "old"})
	layout := &fakeLayoutRepo{refs: []repositories.ReleaseLayoutRef{alphaRef()}, recordErr: errors.New("db down")}
	err := services.MigrateReleaseLayout(layout, folder)
	if err == nil || !strings.Contains(err.Error(), "alpha@v1.0.0") {
		t.Fatalf("error = %v, want one naming the release alpha@v1.0.0", err)
	}
	if readFile(t, folder, "alpha/v1.0.0/dist.tar.gz") != "old" || exists(folder, "owner-3/alpha/v1.0.0") {
		t.Error("the release was not put back where it was")
	}
}
