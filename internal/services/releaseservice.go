// Copyright (c) 2025 Michail Dorgiakis - gclkaze@gmail.com - https://github.com/gclkaze
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package services

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	evastorage "github.com/gclkaze/eva-storage"
	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/logger"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/runtime"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/magiconair/properties"
)

type ReleaseService struct {
	repo                repositories.ReleaseRepository
	statusRepo          repositories.ReleaseStatusRepository
	statRepo            repositories.ReleaseStatisticsRepository
	userService         *UserService
	ownershipService    *ModuleOwnershipService
	logger              logger.ILogger
	moduleService       *ModuleService
	defaultDistFilename string
	signingKey          ed25519.PrivateKey // nil: releases are accepted unsigned
}

func NewReleaseService(repo repositories.ReleaseRepository, statusRepo repositories.ReleaseStatusRepository, ownershipService *ModuleOwnershipService, u *UserService, p *properties.Properties, statRepo repositories.ReleaseStatisticsRepository) *ReleaseService {
	l := runtime.CreateLogger(p)
	s := "dist.tar.gz"
	if p != nil {
		s = p.GetString("dist_name", s)
	}
	return &ReleaseService{repo: repo, statusRepo: statusRepo, ownershipService: ownershipService, userService: u, logger: l, defaultDistFilename: s, statRepo: statRepo}
}

// ErrVersionAccepted is wrapped by the error of suggesting or accepting a version that the module already has accepted.
var ErrVersionAccepted = errors.New("version already accepted")

func (s *ReleaseService) GetUserService() *UserService {
	return s.userService
}

func (s *ReleaseService) FindModule(name string, org string) (*models.Module, error) {
	return s.moduleService.repo.FindByNameOrReprNameOrRepoName(name, org)
}

func (s ReleaseService) GetReleaseAcceptedCountForModule(moduleID uint) (int64, error) {
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		s.logger.Errorf("release service", "couldn't get accepted status with err %s", err.Error())
		return 0, err
	}

	return s.repo.GetReleaseCountForModule(moduleID, st.ID)
}

func (s ReleaseService) GetDefaultDistFilename() string {
	return s.defaultDistFilename
}
func (s *ReleaseService) GetMaxID() (uint, error) {
	return s.repo.GetMaxID()
}

func (s *ReleaseService) GetCount() (int64, error) {
	return s.repo.GetCount()
}

func (s *ReleaseService) SetModuleService(mod *ModuleService) {
	s.moduleService = mod
}
func (s ReleaseService) FindByID(id uint) (*models.ModuleRelease, error) {
	return s.repo.FindByID(id)
}

func (s ReleaseService) GetRelease(id uint) (*models.ModuleRelease, error) {
	return s.repo.GetRelease(id)
}

func (s ReleaseService) GetReleaseFolder(rel *models.ModuleRelease) (string, error) {
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		return "", err
	}
	if mod == nil {
		return "", fmt.Errorf("no module found with id %d: %w", rel.ModuleID, utils.ErrNotFound)
	}
	return s.moduleService.GetReleaseBasePathWithVersion(mod, rel.Version), nil
}

func (s ReleaseService) GetModuleReleaseByVersion(id uint, version string) (*models.ModuleRelease, error) {
	return s.repo.GetModuleReleaseByVersion(id, version)
}

func (s ReleaseService) GetAcceptedModuleReleaseByVersion(id uint, version string) (*models.ModuleRelease, error) {
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		s.logger.Errorf("release service", "couldn't get accepted status with err %s", err.Error())
		return nil, err
	}
	return s.repo.GetModuleReleaseByVersionAndStatus(id, version, st.ID)
}

func (s ReleaseService) GetLastModuleRelease(id uint) (*models.ModuleRelease, error) {
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		s.logger.Errorf("release service", "couldn't get accepted status with err %s", err.Error())
		return nil, err
	}
	return s.repo.GetLastModuleRelease(id, st.ID)
}

func (s ReleaseService) GetLastModuleStatusIndependentRelease(id uint) (*models.ModuleRelease, error) {
	return s.repo.GetLastModuleStatusIndependentRelease(id)
}

func (s *ReleaseService) removeModuleReleaseFolder(modID uint, releaseID uint) (bool, error) {
	release, err := s.repo.GetModuleRelease(modID, releaseID)
	if err != nil {
		return false, err
	}

	if release == nil {
		return false, fmt.Errorf("couldn't find release with mod %d and id %d", modID, releaseID)
	}
	err = s.cleanReleaseFolder(release)
	if err != nil {
		return false, err
	}
	return true, nil

}

func (s *ReleaseService) DeleteModuleRelease(userID uint, modID uint, releaseID uint) (bool, error) {
	release, err := s.repo.GetModuleRelease(modID, releaseID)
	if err != nil {
		return false, err
	}
	if release == nil {
		s.logger.Printf("release service", "user %d requested unknown release %d to be deleted for module %d", userID, releaseID, modID)
		return false, fmt.Errorf("unknown release %d", releaseID)
	}

	if s.userService.UserHasPermission(userID, models.DeleteModules) {
		res, rerr := s.removeModuleReleaseFolder(modID, releaseID)
		if res && rerr == nil {
			//lets remove the release folder
			return s.repo.DeleteModuleRelease(userID, modID, releaseID)
		}
		s.logger.Errorf("release service", "couldn't delete Module Release folder for mod: %d and release: %d", modID, releaseID)
		return res, rerr
	}

	acc, err := s.userService.GetDevelopersUserAccount(&release.Creator)
	if err != nil {
		return false, err
	}
	if acc.ID != userID {
		return false, fmt.Errorf("only initiator can delete the release")
	}

	res, err := s.removeModuleReleaseFolder(modID, releaseID)
	if res && err == nil {
		//lets remove the release folder
		return s.repo.DeleteModuleRelease(userID, modID, releaseID)
	}
	s.logger.Errorf("release service", "couldn't delete user's %d Module Release folder for mod: %d and release: %d", userID, modID, releaseID)
	return res, err
}

func (s ReleaseService) GetStatus(t repositories.ReleaseStatusTypeDef) (*models.ModuleReleaseStatus, error) {
	return s.statusRepo.GetStatus(t)
}

func (s *ReleaseService) CancelSuggestedModuleRelease(userID uint, modID uint, releaseID uint) (bool, error) {

	st, err := s.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return false, err
	}

	release, err := s.repo.GetModuleReleaseWithStatus(modID, releaseID, st.ID)
	if err != nil {
		return false, err
	}
	if release == nil {
		return false, fmt.Errorf("couldn't find suggested release for mod %d with id %d ", releaseID, modID)
	}

	//lets check if the user is the one suggested it
	if !s.userService.UserHasPermission(userID, models.CancelReleases) {
		acc, er := s.userService.GetDevelopersUserAccount(&release.Creator)
		if er != nil {
			return false, er
		}
		if acc.ID != userID {
			return false, fmt.Errorf("only initiator can cancel the release")
		}
	}
	err = s.cleanReleaseFolder(release)
	if err != nil {
		return false, err
	}
	return s.repo.DeleteModuleRelease(userID, modID, releaseID)
}

func (s ReleaseService) moduleHasPendingRelease(modID uint) (bool, error) {
	st, err := s.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return false, err
	}

	releases, err := s.repo.GetModuleReleasesWithStatus(modID, st.ID)
	if err != nil {
		return false, err
	}
	return len(releases) != 0, nil
}

func (s ReleaseService) GetModuleAcceptedReleases(modID uint) ([]models.ModuleRelease, error) {
	var releases []models.ModuleRelease
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		return releases, err
	}

	releases, err = s.repo.GetModuleReleasesWithStatus(modID, st.ID)
	if err != nil {
		return releases, err
	}
	return releases, nil
}

func (s ReleaseService) userHasPendingRelease(userID uint) (bool, error) {
	return false, nil
}

func (s *ReleaseService) SuggestUserModuleRelease(userID uint, mod *models.Module, version string, sz int64, releaseDescription string, tags []models.Keyword, developerSignature string) (uint, error) {
	modID := mod.ID

	res, err := s.moduleHasPendingRelease(modID)
	if err != nil {
		return 0, err
	}

	if res {
		return 0, fmt.Errorf("there are is a pending release of that module, need to cancel, reject, accept it first to create a new release")
	}
	// the release's files live in the folder of its version, which an accepted release of that version already holds
	accepted, err := s.GetAcceptedModuleReleaseByVersion(modID, version)
	if err != nil {
		return 0, err
	}
	if accepted != nil {
		return 0, fmt.Errorf("version %s of module %d is already accepted: %w", version, modID, ErrVersionAccepted)
	}

	st, err := s.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return 0, err
	}

	dev, err := s.creatorOf(userID, mod)
	if err != nil {
		return 0, err
	}

	//a developer with a signing key signs the release; checked before anything is written
	signature, err := s.checkSuggestSignature(dev.ID, mod, version, developerSignature)
	if err != nil {
		return 0, err
	}

	var newRelease *models.ModuleRelease
	if releaseDescription == "" && len(tags) == 0 {
		newRelease = models.NewModuleReleaseFromModule(mod, version, *st, sz, dev)
	} else {
		newRelease = models.NewModuleReleaseFromModuleWithParameters(mod, version, *st, sz, dev, releaseDescription, tags)
	}

	newRelease.DeveloperSignature = signature

	// dist.tar.gz is built now, so its size and sha256 are those of what was suggested
	err = s.createReleaseFolder(newRelease)
	if err != nil {
		return 0, err
	}

	err = s.repo.Create(newRelease)
	if err != nil {
		return 0, err
	}

	stat, err := s.statRepo.Create(newRelease)
	if err != nil {
		return 0, err
	}

	newRelease.Statistics = stat
	err = s.repo.Update(newRelease)
	if err != nil {
		return 0, err
	}

	return newRelease.ID, nil
}

// creatorOf is the developer a new release is credited to: a developer's module has its owner developer; an
// organization's module is released by the developer who suggests it.
func (s *ReleaseService) creatorOf(userID uint, mod *models.Module) (models.Developer, error) {
	if mod.Owner.IsOrganization() {
		dev, err := s.userService.FindByAccountID(userID)
		if err != nil {
			return models.Developer{}, err
		}
		if dev == nil {
			return models.Developer{}, fmt.Errorf("user %d is not a developer: %w", userID, ErrNotOwner)
		}
		return *dev, nil
	}
	dmo, err := s.ownershipService.developerOwnerOf(mod)
	if err != nil {
		return models.Developer{}, err
	}
	return dmo.Developer, nil
}

func (s *ReleaseService) GetModuleRelease(id uint, releaseID uint, org string) (*dto.ReleaseDTO, error) {
	if err := s.requireModule(id, org); err != nil {
		return nil, err
	}
	result, error := s.repo.GetModuleRelease(id, releaseID)
	if error != nil {
		return nil, error
	}
	if result == nil {
		return nil, nil
	}
	res := dto.NewReleaseDTO(*result)
	return res, error
}

// requireModule answers ErrNotFound for an unknown module id, or one outside the channel of the call (org, see scopedModule)
func (s *ReleaseService) requireModule(id uint, org string) error {
	m, err := s.moduleService.repo.FindByID(id, false)
	m, err = scopedModule(m, err, org)
	if err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("no module with id %d: %w", id, utils.ErrNotFound)
	}
	return nil
}

func (s *ReleaseService) GetModuleReleases(id uint, org string) ([]dto.ReleaseDTO, error) {
	if err := s.requireModule(id, org); err != nil {
		return nil, err
	}
	results, error := s.repo.GetModuleReleases(id)
	if error != nil {
		return nil, error
	}
	if results == nil {
		return nil, nil
	}
	var dtos []dto.ReleaseDTO
	for i := 0; i < len(results); i++ {
		dtos = append(dtos, *dto.NewReleaseDTO(results[i]))
	}
	return dtos, error
}

func (s *ReleaseService) GetAllModuleReleases(id uint) ([]dto.ReleaseDTO, error) {
	results, error := s.repo.GetAllModuleReleases(id)
	if error != nil {
		return nil, error
	}
	if results == nil {
		return nil, nil
	}
	var dtos []dto.ReleaseDTO
	for i := 0; i < len(results); i++ {
		dtos = append(dtos, *dto.NewReleaseDTO(results[i]))
	}
	return dtos, error
}

func (s *ReleaseService) GetModuleReleaseIds(id uint) ([]uint, error) {
	results, error := s.repo.GetModuleReleasesIDs(id)
	if error != nil {
		return nil, error
	}
	if results == nil {
		return nil, nil
	}
	return results, nil
}

func (s *ReleaseService) SearchByKeywords(id uint, tags []string, org string) ([]dto.ReleaseDTO, error) {
	if err := s.requireModule(id, org); err != nil {
		return nil, err
	}
	results, error := s.repo.SearchModuleReleasesByTags(id, tags)
	if error != nil {
		return nil, error
	}
	if results == nil {
		return nil, nil
	}
	var dtos []dto.ReleaseDTO
	for i := range results {
		dtos = append(dtos, *dto.NewReleaseDTO(results[i]))
	}
	return dtos, error
}

// ErrOrgRelease is the answer of the platform (supervise) accept and reject for a release of an organization-owned
// module: those are approved by the organization's own admins on the internal port.
var ErrOrgRelease = errors.New("this release belongs to an organization module: only that organization's admins approve it")

// ErrNotOrgAdmin is the answer of the organization accept and reject for a caller who is no owner or admin of the module's organization
var ErrNotOrgAdmin = errors.New("the caller is not an owner or admin of the organization that owns this module")

// moduleOfRelease is the module a release belongs to, with its owner loaded
func (s *ReleaseService) moduleOfRelease(releaseID uint) (*models.Module, error) {
	rel, err := s.repo.FindByID(releaseID)
	if err != nil {
		return nil, err
	}
	if rel == nil {
		return nil, fmt.Errorf("couldn't find release with id %d: %w", releaseID, utils.ErrNotFound)
	}
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		return nil, err
	}
	if mod == nil {
		return nil, fmt.Errorf("couldn't find the module of release %d: %w", releaseID, utils.ErrNotFound)
	}
	return mod, nil
}

// requireGeneral and requireOrgAdmin are the two approval checks: General releases go through supervise,
// an organization's releases through the internal port by that organization's owner or admin.
func (s *ReleaseService) requireGeneral(releaseID uint) error {
	mod, err := s.moduleOfRelease(releaseID)
	if err != nil {
		return err
	}
	if mod.Owner.IsOrganization() {
		return ErrOrgRelease
	}
	return nil
}

func (s *ReleaseService) requireOrgAdmin(caller Caller, releaseID uint) error {
	mod, err := s.moduleOfRelease(releaseID)
	if err != nil {
		return err
	}
	if !caller.IsAdminOf(mod) {
		return ErrNotOrgAdmin
	}
	return nil
}

// PendingOrgReleases lists the pending releases of the caller's organization's modules, oldest first: owner or admin only.
func (s *ReleaseService) PendingOrgReleases(caller Caller) ([]dto.PendingOrgReleaseDTO, error) {
	if !caller.IsOrgAdmin() {
		return nil, ErrNotOrgAdmin
	}
	st, err := s.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return nil, err
	}
	rels, err := s.repo.GetOrgReleasesWithStatus(caller.OrgID, st.ID)
	if err != nil {
		return nil, err
	}
	out := []dto.PendingOrgReleaseDTO{}
	for _, rel := range rels {
		mod, err := s.moduleService.GetModule(rel.ModuleID)
		if err != nil {
			return nil, err
		}
		if mod == nil {
			continue
		}
		out = append(out, dto.PendingOrgReleaseDTO{
			ReleaseID: rel.ID, Module: mod.RepoName, Title: mod.Title, Version: rel.Version,
			Developer: rel.Creator.Handle, SubmittedAt: rel.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func (s *ReleaseService) AcceptModuleRelease(userID uint, releaseID uint) (uint, error) {
	if err := s.requireGeneral(releaseID); err != nil {
		return 0, err
	}
	return s.acceptRelease(releaseID)
}

func (s *ReleaseService) AcceptOrgModuleRelease(caller Caller, releaseID uint) (uint, error) {
	if err := s.requireOrgAdmin(caller, releaseID); err != nil {
		return 0, err
	}
	return s.acceptRelease(releaseID)
}

func (s *ReleaseService) acceptRelease(releaseID uint) (uint, error) {
	rel, err := s.repo.FindByID(releaseID)
	if err != nil {
		return 0, err
	}

	if rel == nil {
		return 0, fmt.Errorf("couldn't find release with id %d", releaseID)
	}
	if rel.Status.Label == repositories.Accepted.String() {
		return 0, fmt.Errorf("the release is already accepted")
	}

	//the release can be on pending only
	if rel.Status.Label != repositories.Pending.String() {
		return 0, fmt.Errorf("the release needs to be on pending state in order to be accepted")
	}

	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		return 0, err
	}

	//an accepted release of the same version of the module is never replaced
	accepted, err := s.GetAcceptedModuleReleaseByVersion(rel.ModuleID, rel.Version)
	if err != nil {
		return 0, err
	}
	if accepted != nil {
		return 0, fmt.Errorf("version %s of module %d is already accepted by release %d: %w", rel.Version, rel.ModuleID, accepted.ID, ErrVersionAccepted)
	}

	//the file may have changed since it was suggested: hash it again, then sign
	signature, err := s.sign(rel)
	if err != nil {
		return 0, err
	}

	//a developer with a signing key: the developer's signature must fit the stored release too
	if err := s.checkAcceptSignature(rel); err != nil {
		return 0, err
	}

	rel.Signature = signature
	rel.Status = *st
	now := time.Now()
	rel.ReleasedAt = &now
	rel.StatusID = st.ID
	err = s.repo.Update(rel)
	if err != nil {
		return 0, err
	}
	return releaseID, nil
}

func (s *ReleaseService) createReleaseFolder(rel *models.ModuleRelease) error {
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		s.logger.Errorf("release service", "couldnt find module with module ID %d", rel.ModuleID)
		return err
	}
	modPath, err := s.moduleService.sourcePath(mod)
	if err != nil {
		s.logger.Errorf("release service", "couldnt find module owner with module owner ID %d", mod.OwnerID)
		return err
	}

	ctx := context.Background()
	store := s.moduleService.releaseStore
	dest := s.moduleService.releaseName(mod, rel)

	src, err := evastorage.NewLocal(modPath)
	if err != nil {
		return err
	}
	err = evastorage.CopyTree(ctx, store, dest, src, ".", nil)
	if err != nil {
		s.logger.Errorf("release service", "couldnt copy the module directory to the release directory %s", dest)
		return err
	}

	dist := dest + "/" + s.defaultDistFilename
	w, err := store.Create(ctx, dist)
	if err != nil {
		return err
	}
	defer w.Abort()
	hash := sha256.New()
	err = utils.WriteTarGz(modPath, io.MultiWriter(w, hash))
	if err != nil {
		s.logger.Errorf("release service", "couldnt create tar ball of the module directory and copy to the release directory %s", dest)
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}

	s.logger.Printf("release service", "created dist file %s\n", dist)

	info, err := store.Stat(ctx, dist)
	if err != nil {
		return err
	}
	// size and sha256 of the same dist.tar.gz, recorded together; the caller saves the release
	rel.Size = info.Size
	rel.Sha256 = hex.EncodeToString(hash.Sum(nil))
	return nil
}

func (s *ReleaseService) CreateTemporaryTarBall( /*dest string,*/ modPath string) (string, error) {

	tmpDir, err := os.MkdirTemp("", "emm-download-*")
	if err != nil {
		s.logger.Errorf("release service", "couldn't create temporary directory")
		return "", err
	}

	tmpFile := filepath.Join(tmpDir, s.defaultDistFilename)
	err = utils.CreateTarGz(modPath, tmpFile)
	if err != nil {
		s.logger.Errorf("release service", "couldnt create tar ball of the module directory and copy to the release directory %s", tmpDir)
		return "", err
	}

	s.logger.Printf("release service", "created temporary dist folder %s\n", tmpDir)
	return tmpDir, nil
}

func (s *ReleaseService) cleanReleaseFolder(rel *models.ModuleRelease) error {
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		s.logger.Errorf("release service", "couldnt find module with module ID %d", rel.ModuleID)
		return err
	}

	return s.moduleService.releaseStore.RemoveAll(context.Background(), s.moduleService.releaseName(mod, rel))
}

func (s *ReleaseService) RejectModuleRelease(userID uint, releaseID uint) (uint, error) {
	if err := s.requireGeneral(releaseID); err != nil {
		return 0, err
	}
	return s.rejectRelease(releaseID)
}

func (s *ReleaseService) RejectOrgModuleRelease(caller Caller, releaseID uint) (uint, error) {
	if err := s.requireOrgAdmin(caller, releaseID); err != nil {
		return 0, err
	}
	return s.rejectRelease(releaseID)
}

func (s *ReleaseService) rejectRelease(releaseID uint) (uint, error) {
	rel, err := s.repo.FindByID(releaseID)
	if err != nil {
		return 0, err
	}

	if rel == nil {
		return 0, fmt.Errorf("couldn't find release with id %d", releaseID)
	}

	if rel.Status.Label == repositories.Rejected.String() {
		return 0, fmt.Errorf("the release is already rejected")
	}

	//the release can be on pending only, anything else should be an error
	if rel.Status.Label != repositories.Pending.String() {
		return 0, fmt.Errorf("the release needs to be on pending state in order to be rejected")
	}

	st, err := s.statusRepo.GetStatus(repositories.Rejected)
	if err != nil {
		return 0, err
	}

	rel.Status = *st
	rel.StatusID = st.ID
	err = s.repo.Update(rel)
	if err != nil {
		return 0, err
	}
	//a pending release has its files since it was suggested
	err = s.cleanReleaseFolder(rel)
	if err != nil {
		return 0, err
	}
	return releaseID, nil
}

func (s *ReleaseService) FindModuleRelease(moduleName string, version string, org string) (*dto.ReleaseDTO, error) {
	m, err := s.moduleService.repo.FindByNameOrReprNameOrRepoName(moduleName, org)
	if err != nil {
		return nil, err
	}

	if m == nil {
		return nil, fmt.Errorf("couldn't find module %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}

	theRelease, err := s.repo.GetModuleReleaseByVersion(m.ID, version)
	if err != nil {
		return nil, err
	}

	if theRelease == nil {
		return nil, fmt.Errorf("couldn't find the module release %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}
	return dto.NewReleaseDTO(*theRelease), nil
}

func (s *ReleaseService) GetTheModuleRelease(moduleName string, version string, org string) (*models.ModuleRelease, error) {
	m, err := s.moduleService.repo.FindByNameOrReprNameOrRepoName(moduleName, org)
	if err != nil {
		return nil, err
	}

	if m == nil {
		return nil, fmt.Errorf("couldn't find module %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}

	if version == "latest" {
		var theRelease *models.ModuleRelease
		theRelease, err = s.GetLastModuleRelease(m.ID)
		if err != nil {
			return nil, err
		}
		if theRelease == nil {
			return nil, fmt.Errorf("no release found with version %s@%s: %w", moduleName, version, utils.ErrNotFound)
		}
		return theRelease, nil
	}

	theRelease, err := s.repo.GetModuleReleaseByVersion(m.ID, version)
	if err != nil {
		return nil, err
	}

	if theRelease == nil {
		return nil, fmt.Errorf("couldn't find the module release %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}
	return theRelease, nil
}

func (s *ReleaseService) GetTheStatusIndependentModuleRelease(moduleName string, version string, org string) (*models.ModuleRelease, error) {
	m, err := s.moduleService.repo.FindByNameOrReprNameOrRepoName(moduleName, org)
	if err != nil {
		return nil, err
	}

	if m == nil {
		return nil, fmt.Errorf("couldn't find module %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}

	if version == "latest" {
		var theRelease *models.ModuleRelease
		theRelease, err = s.GetLastModuleStatusIndependentRelease(m.ID)
		if err != nil {
			return nil, err
		}
		if theRelease == nil {
			return nil, fmt.Errorf("no release found with version %s@%s: %w", moduleName, version, utils.ErrNotFound)
		}
		return theRelease, nil
	}

	theRelease, err := s.repo.GetModuleReleaseByVersion(m.ID, version)
	if err != nil {
		return nil, err
	}

	if theRelease == nil {
		return nil, fmt.Errorf("couldn't find the module release %s@%s: %w", moduleName, version, utils.ErrNotFound)
	}
	return theRelease, nil
}

func (s *ReleaseService) CancelModuleRelease(userID uint, releaseID uint) (uint, error) {
	rel, err := s.repo.FindByID(releaseID)
	if err != nil {
		return 0, err
	}
	if rel == nil {
		return 0, fmt.Errorf("couldn't find release with id %d", releaseID)
	}
	if rel.Status.Label == repositories.Canceled.String() {
		return 0, fmt.Errorf("the release is already canceled")
	}

	//the release can be on accepted only, anything else should be an error
	if rel.Status.Label != repositories.Accepted.String() {
		return 0, fmt.Errorf("the release needs to be on accepted state in order to be cancelled")
	}

	st, err := s.statusRepo.GetStatus(repositories.Canceled)
	if err != nil {
		return 0, err
	}

	rel.Status = *st
	rel.StatusID = st.ID
	rel.Signature = ""
	err = s.repo.Update(rel)
	if err != nil {
		return 0, err
	}
	//need to clean the release from the file system
	err = s.cleanReleaseFolder(rel)
	if err != nil {
		s.logger.Errorf("release service", "couldnt clean the release folder with release ID %d", rel.ID)
		return 0, err
	}
	return releaseID, nil
}

func (s *ReleaseService) ChangeToPendingModuleRelease(userID uint, releaseID uint) (uint, error) {
	rel, err := s.repo.FindByID(releaseID)
	if err != nil {
		return 0, err
	}
	if rel == nil {
		return 0, fmt.Errorf("couldn't find release with id %d", releaseID)
	}
	if rel.Status.Label == repositories.Pending.String() {
		return 0, fmt.Errorf("the release is already pending")
	}

	//the release can be on accepted or cancelled , anything else should be an error
	if rel.Status.Label != repositories.Accepted.String() && rel.Status.Label != repositories.Canceled.String() {
		return 0, fmt.Errorf("the release needs to be on accepted/cancelled state in order to be changed back to pending")
	}

	st, err := s.statusRepo.GetStatus(repositories.Pending)
	if err != nil {
		return 0, err
	}

	//a pending release has its files: build them again from the module as it is now
	err = s.createReleaseFolder(rel)
	if err != nil {
		return 0, err
	}

	rel.Status = *st
	rel.StatusID = st.ID
	rel.Signature = "" // the file was built again: the next accept signs it
	err = s.repo.Update(rel)
	if err != nil {
		return 0, err
	}

	return releaseID, nil
}
func (s *ReleaseService) GetModuleReleasesClustered(p *models.ReleaseFilterParams) ([]dto.ModuleEnrichedDTO, error) {
	releases, err := s.repo.GetModuleReleasesByFilter(p)
	if err != nil {
		return nil, err
	}
	if len(releases) == 0 {
		return []dto.ModuleEnrichedDTO{}, nil
	}

	// 1) Group releases by module, keep stable module order (first appearance)
	moduleOrder := make([]uint, 0, 16)
	seen := make(map[uint]struct{}, 16)
	relsByModule := make(map[uint][]models.ModuleRelease, 16)

	for _, r := range releases {
		relsByModule[r.ModuleID] = append(relsByModule[r.ModuleID], r)

		if _, ok := seen[r.ModuleID]; !ok {
			seen[r.ModuleID] = struct{}{}
			moduleOrder = append(moduleOrder, r.ModuleID)
		}
	}

	modules, err := s.moduleService.GetModulesByOrder(moduleOrder)
	if err != nil {
		return nil, err
	}

	modByID := make(map[uint]*models.Module, len(modules))
	for i := range modules {
		m := &modules[i]
		modByID[m.ID] = m
	}

	// 3) Build DTOs in stable module order
	out := make([]dto.ModuleEnrichedDTO, 0, len(moduleOrder))
	for _, mid := range moduleOrder {
		m, ok := modByID[mid]
		if !ok {
			// If FK integrity holds, this should not happen. Skip defensively.
			continue
		}

		dto := dto.NewModuleEnrichedDTO(m, relsByModule[mid])
		// Your constructor currently does not set ID; set it here.
		dto.ID = m.ID

		out = append(out, *dto)
	}

	return out, nil
}

func (s *ReleaseService) Initialize() {
	s.statusRepo.Initialize()
}
