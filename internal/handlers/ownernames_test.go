package handlers

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// Q8-08-S1: module names are unique per owner; releases live under an owner segment of the release folder.
// updateModule (tags_test.go) renames module 1 (owner 3, user 5) to "Alpha Module".

func moduleOfOwner(id uint, ownerID uint, repr string) models.Module {
	m := testModule(id, "alpha")
	m.Repr = repr
	m.OwnerID = ownerID
	m.Owner.ID = ownerID
	return m
}

func TestTwoOwnersMayEachHaveAModuleNamedX(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{
		testModule(1, "alpha"),
		moduleOfOwner(2, 4, "Alpha Module"), // another owner already has that name
	}}
	if code := updateModule(t, repo, "x"); code != http.StatusOK {
		t.Fatalf("rename to a name that only another owner has: status %d, want 200", code)
	}
	if len(repo.updated) != 1 {
		t.Errorf("saved %d times, want 1", len(repo.updated))
	}
}

func TestOneOwnerCannotHaveTwoModulesNamedX(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{
		testModule(1, "alpha"),
		moduleOfOwner(2, 3, "Alpha Module"), // the same owner already has that name
	}}
	if code := updateModule(t, repo, "x"); code == http.StatusOK {
		t.Errorf("rename to a name the owner already has: status %d, want an error", code)
	}
	if len(repo.updated) != 0 {
		t.Error("a module with a name its owner already has was saved")
	}
}

// the new release is written under <owner segment>/<repo>/<version>
func TestNewReleaseLandsUnderTheOwnerSegment(t *testing.T) {
	e := newIntegrityEnv(t, nil)
	if code := e.suggest(t, "1.0.0"); code != http.StatusOK {
		t.Fatalf("suggest: status %d, want 200", code)
	}
	dists := e.distFiles()
	if len(dists) != 1 {
		t.Fatalf("%d dist.tar.gz files, want 1", len(dists))
	}
	want := filepath.Join(e.releaseFolder, "owner-3", "alpha", "1.0.0", "dist.tar.gz")
	if dists[0] != want {
		t.Errorf("dist.tar.gz at %s, want %s", dists[0], want)
	}
}

