package services

import (
	"context"
	"os"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
)

// The counts of a purge: what prepare would remove, and what delete removed. The keys are the same for every owner type.
const (
	PurgeModules         = "modules"
	PurgeReleases        = "releases"
	PurgePendingReleases = "pendingReleases" // the releases in review, a part of "releases"
	PurgeOwners          = "owners"
)

// PurgeOrg removes an organization's data (BL-391): its modules, their releases (the pending ones too), the package files
// and source folders on the storage volumes, and the owner row. With remove false it only counts and writes nothing.
// It is idempotent: an organization the server holds nothing for gives zero counts. Rows are deleted the way the
// server deletes everywhere (soft). The files go before the rows, so a failure leaves the module for the retry.
func (s *ModuleService) PurgeOrg(orgRef string, remove bool) (map[string]int64, error) {
	counts := map[string]int64{PurgeModules: 0, PurgeReleases: 0, PurgePendingReleases: 0, PurgeOwners: 0}
	owner, err := s.ownershipService.GetOrgModuleOwner(orgRef)
	if err != nil || owner == nil {
		return counts, err
	}
	pending, err := s.releaseService.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return nil, err
	}
	mods, err := s.repo.FindByOwner(owner)
	if err != nil {
		return nil, err
	}
	counts[PurgeOwners] = 1
	for i := range mods {
		releases, err := s.releaseService.repo.GetAllModuleReleases(mods[i].ID)
		if err != nil {
			return nil, err
		}
		counts[PurgeModules]++
		counts[PurgeReleases] += int64(len(releases))
		for _, rel := range releases {
			if rel.StatusID == pending.ID {
				counts[PurgePendingReleases]++
			}
		}
		if remove {
			if err := s.purgeModule(&mods[i], releases); err != nil {
				return nil, err
			}
		}
	}
	if remove {
		if err := s.ownershipService.DeleteModuleOwner(owner); err != nil {
			return nil, err
		}
	}
	return counts, nil
}

// purgeModule deletes one organization module: its folders, then its release rows and the module row
func (s *ModuleService) purgeModule(mod *models.Module, releases []models.ModuleRelease) error {
	if err := os.RemoveAll(s.orgSourcePath(mod)); err != nil {
		return err
	}
	if err := s.releaseStore.RemoveAll(context.Background(), releaseModuleName(mod)); err != nil {
		return err
	}
	for _, rel := range releases {
		if _, err := s.releaseService.repo.DeleteModuleRelease(0, mod.ID, rel.ID); err != nil {
			return err
		}
	}
	_, err := s.repo.Delete(mod.ID)
	return err
}
