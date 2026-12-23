package services

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
)

// MigrateReleaseLayout moves every release folder of the old layout, <release_folder>/<repo>/<version>,
// to the owner layout, <release_folder>/owner-<owner id>/<repo>/<version>, and records each move.
//
// It is safe to run at every startup. A release with a recorded move, or whose old folder is gone, is skipped.
// Both folders are under release_folder, so a move is one rename on one volume (atomic); nothing is copied or deleted.
// Consistency: the rename comes first and the record second. If the record cannot be saved the folder is renamed back
// and the migration fails. If the process dies between the two, the next start sees the old folder gone and skips it.
// Any failure returns an error naming the release, and the server does not start.
func MigrateReleaseLayout(repo repositories.ReleaseLayoutRepository, releaseFolder string) error {
	refs, err := repo.ListReleases()
	if err != nil {
		return fmt.Errorf("release layout migration: could not list the releases: %w", err)
	}
	if err := checkSharedOldFolders(repo, releaseFolder, refs); err != nil {
		return err
	}
	for _, ref := range refs {
		if err := migrateRelease(repo, releaseFolder, ref); err != nil {
			return fmt.Errorf("release layout migration: release %s@%s of module %d: %w", ref.Repr, ref.Version, ref.ModuleID, err)
		}
	}
	return nil
}

// checkSharedOldFolders refuses, before anything is moved, when two unrecorded releases share one existing old folder
// (e.g. "PDF Tools" and "pdf-tools" at the same version): the folder cannot be told apart on disk, so it cannot be moved right.
func checkSharedOldFolders(repo repositories.ReleaseLayoutRepository, releaseFolder string, refs []repositories.ReleaseLayoutRef) error {
	owners := map[string]repositories.ReleaseLayoutRef{}
	for _, ref := range refs {
		recorded, err := repo.MoveRecorded(ref.ModuleID, ref.Version)
		if err != nil {
			return fmt.Errorf("release layout migration: release %s@%s of module %d: %w", ref.Repr, ref.Version, ref.ModuleID, err)
		}
		if recorded {
			continue
		}
		from := filepath.Join(releaseFolder, utils.GetRepoName(ref.Repr), ref.Version)
		if _, err := os.Stat(from); err != nil {
			continue // gone (or unreadable: migrateRelease reports that)
		}
		if first, shared := owners[from]; shared {
			return fmt.Errorf("release layout migration: releases %s@%s of module %d and %s@%s of module %d share the old folder %s, nothing was moved",
				first.Repr, first.Version, first.ModuleID, ref.Repr, ref.Version, ref.ModuleID, from)
		}
		owners[from] = ref
	}
	return nil
}

func migrateRelease(repo repositories.ReleaseLayoutRepository, releaseFolder string, ref repositories.ReleaseLayoutRef) error {
	recorded, err := repo.MoveRecorded(ref.ModuleID, ref.Version)
	if err != nil || recorded {
		return err
	}
	mod := &models.Module{OwnerID: ref.OwnerID, Repr: ref.Repr}
	from := filepath.Join(releaseFolder, utils.GetRepoName(ref.Repr), ref.Version)
	to := filepath.Join(releaseFolder, filepath.FromSlash(releaseModuleName(mod)), ref.Version)
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("both %s and %s exist, nothing was moved", from, to)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	move := &models.ReleaseLayoutMove{ModuleID: ref.ModuleID, Version: ref.Version, FromPath: from, ToPath: to, MovedAt: time.Now()}
	if err := repo.RecordMove(move); err != nil {
		if backErr := os.Rename(to, from); backErr != nil {
			return fmt.Errorf("the move was not recorded (%v) and could not be undone (%v): the release is now at %s", err, backErr, to)
		}
		return fmt.Errorf("the move was not recorded and was undone: %w", err)
	}
	return nil
}
