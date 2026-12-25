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

// Package services contains
package services

import (
	"context"
	"fmt"
	"mime/multipart"
	"path/filepath"
	"strings"

	evastorage "github.com/gclkaze/eva-storage"
	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/logger"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/runtime"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
	"gorm.io/gorm"
)

type ModuleService struct {
	repo    repositories.ModuleRepository
	keyword repositories.KeywordRepository

	moduleFolder  string
	releaseFolder string
	devFolder     string
	// releaseStore holds the release files, named <owner segment>/<repo name>/<version>/<file>
	releaseStore *evastorage.Local

	logger logger.ILogger

	developerService *UserService
	ownershipService *ModuleOwnershipService
	releaseService   *ReleaseService
}

func (s *ModuleService) GetReleaseService() *ReleaseService {
	return s.releaseService
}

func (s *ModuleService) GetModuleOwnershipService() *ModuleOwnershipService {
	return s.ownershipService
}

func NewModuleService(repo repositories.ModuleRepository, dev *UserService, p *properties.Properties, ownershipService *ModuleOwnershipService, keywordRepo repositories.KeywordRepository, releaseService *ReleaseService) (*ModuleService, error) {
	moduleFolder := p.GetString("module_folder", "")
	releaseFolder := p.GetString("release_folder", "")
	devFolder := p.GetString("dev_folder", "")

	l := runtime.CreateLogger(p)
	if !utils.FolderExists(moduleFolder) {
		utils.CreateFolder(moduleFolder)
	}

	devPath := filepath.Join(moduleFolder, devFolder)
	if !utils.FolderExists(devPath) {
		utils.CreateFolder(devPath)
	}

	if !utils.FolderExists(releaseFolder) {
		utils.CreateFolder(releaseFolder)
	}

	releaseStore, err := evastorage.NewLocal(releaseFolder)
	if err != nil {
		return nil, err
	}

	mod := &ModuleService{repo: repo}
	mod.moduleFolder = moduleFolder
	mod.releaseFolder = releaseFolder
	mod.releaseStore = releaseStore
	mod.devFolder = devFolder
	mod.developerService = dev
	mod.keyword = keywordRepo

	mod.logger = l
	mod.ownershipService = ownershipService
	mod.releaseService = releaseService

	mod.releaseService.SetModuleService(mod)
	return mod, nil
}

func (s ModuleService) GetModulePath(dev *models.DeveloperModuleOwner, mod *models.Module) string {
	devPath := s.GetDevPath(&dev.Developer)
	modID := mod.ID
	path := fmt.Sprintf("%s/%d", devPath, modID)
	return path
}

func (s ModuleService) GetDevPath(dev *models.Developer) string {
	devID := dev.ID
	path := fmt.Sprintf("%s/%s/%d", s.moduleFolder, s.devFolder, devID)
	return path
}

// releaseModuleName is the store name of a module's release folder: <owner segment>/<repo name>.
// Module names are unique per owner, so the owner segment keeps two owners' modules of one name apart.
func releaseModuleName(mod *models.Module) string {
	return fmt.Sprintf("owner-%d/%s", mod.OwnerID, utils.GetRepoName(mod.Repr))
}

func (s ModuleService) GetReleaseBasePath(mod *models.Module) string {
	return fmt.Sprintf("%s/%s", s.releaseFolder, releaseModuleName(mod))
}

func (s ModuleService) GetReleaseBasePathWithVersion(mod *models.Module, version string) string {
	return fmt.Sprintf("%s/%s", s.GetReleaseBasePath(mod), version)
}

// releaseName is the store name of a release's folder: <owner segment>/<repo name>/<version>.
func (s ModuleService) releaseName(mod *models.Module, release *models.ModuleRelease) string {
	return releaseModuleName(mod) + "/" + release.Version
}

// ReleaseFile is the local path of a file of a release, or an error when the release has no such file.
func (s ModuleService) ReleaseFile(mod *models.Module, release *models.ModuleRelease, filename string) (string, error) {
	name := s.releaseName(mod, release) + "/" + filename
	if _, err := s.releaseStore.Stat(context.Background(), name); err != nil {
		return "", err
	}
	return evastorage.LocalPath(s.releaseStore, name)
}

func (s ModuleService) GetTheModulePath(mod *models.Module) {

}

func (s *ModuleService) CreateModuleTx(
	userID uint,
	title string,
	descr string,
	repr string,
	files []*multipart.FileHeader,
	tags string,
	forOrg bool,
	c *gin.Context,
) (uint, error) {

	orgID := ""
	if forOrg {
		if dev, err := s.developerService.FindByAccountID(userID); err != nil {
			return 0, err
		} else if dev == nil || dev.OrgID == "" {
			return 0, ErrNoOrgLink
		} else {
			orgID = dev.OrgID
		}
	}

	if files == nil {
		return 0, fmt.Errorf("no module file was provided")
	}

	if len(files) == 0 {
		return 0, fmt.Errorf("no module file was provided")
	}

	title = strings.TrimSpace(title)
	if title == "" {
		return 0, fmt.Errorf("the module title cannot be empty")
	}

	repr = strings.TrimSpace(repr)

	if !utils.IsValidModuleName(repr) {
		err := fmt.Errorf("the module handle %s should not contain strange characters and its length should be between %d and %d characters long", repr, utils.ModuleReprMin, utils.ModuleReprMax)
		return 0, err
	}

	if err := utils.IsValidDescription(descr); err != nil {
		return 0, err
	}
	var (
		mod     *models.Module
		dev     *models.Developer
		owner   *models.ModuleOwner
		dmo     *models.DeveloperModuleOwner
		modPath string
	)

	db := s.repo.GetDB()
	err := utils.WithGormTransaction(db, func(tx *gorm.DB) error {

		var err error

		if forOrg {
			owner, err = s.orgOwnerTx(tx, orgID)
		} else {
			// a developer's module is owned under the account id (Caller.CanManage)
			dev, err = s.developerService.FindByIDTx(tx, userID)
			if err != nil {
				return err
			}
			owner, dmo, err = s.developerOwnerTx(tx, dev)
		}
		if err != nil {
			return err
		}

		// the module name is unique per owner
		reprExists, err := s.repo.ReprExists(owner.ID, repr)
		if err != nil {
			return err
		}
		if reprExists {
			return fmt.Errorf("the module handle %s is already taken..use a different one", repr)
		}

		labels, err := utils.ParseTags(tags)
		if err != nil {
			return err
		}
		keywords, err := s.CreateAndGetKeywordsTx(tx, labels)
		if err != nil {
			return err
		}

		mod = models.NewModule(title, repr, descr, owner.ID, *owner, keywords, utils.GetRepoName(repr))

		if err := s.repo.CreateTx(tx, mod); err != nil {
			return err
		}

		// prepare path, but DO NOT create folders yet
		if forOrg {
			modPath = s.orgSourcePath(mod)
		} else {
			modPath = s.GetModulePath(dmo, mod)
		}

		if utils.FolderExists(modPath) {
			return fmt.Errorf("module path exists %s", modPath)
		}

		return nil
	})

	if err != nil {
		return 0, err
	}

	if err := utils.CreateFolderPath(modPath); err != nil {
		return 0, err
	}

	for i := range files {
		file := files[i]
		filePath := fmt.Sprintf("%s/%s", modPath, file.Filename)
		if err := c.SaveUploadedFile(file, filePath); err != nil {
			s.logger.Errorf("module_service", "%s", err)
			return 0, err
		}

	}

	return mod.ID, nil
}

// developerOwnerTx is the developer's module owner and its link to the developer, created when missing
func (s *ModuleService) developerOwnerTx(tx *gorm.DB, dev *models.Developer) (*models.ModuleOwner, *models.DeveloperModuleOwner, error) {
	owner, err := s.ownershipService.GetModuleOwner(models.Dev, dev.ID)
	if err != nil {
		return nil, nil, err
	}
	var dmo *models.DeveloperModuleOwner
	if owner == nil {
		owner, err = s.ownershipService.CreateModuleOwnerTx(tx, models.Dev, dev.ID)
		if err != nil {
			return nil, nil, err
		}
	} else {
		dmo, err = s.ownershipService.FindDeveloperModuleOwner(owner)
		if err != nil {
			return nil, nil, err
		}
	}
	// deleting a module removes the developer's dmo link but keeps the owner (deleteModule),
	// so an existing owner can have no dmo: create it again
	if dmo == nil {
		dmo, err = s.ownershipService.CreateDeveloperModuleOwnerTx(tx, dev, owner)
		if err != nil {
			return nil, nil, err
		}
	}
	return owner, dmo, nil
}

// orgOwnerTx is the organization's module owner, created at its first module
func (s *ModuleService) orgOwnerTx(tx *gorm.DB, orgID string) (*models.ModuleOwner, error) {
	owner, err := s.ownershipService.GetOrgModuleOwner(orgID)
	if err != nil || owner != nil {
		return owner, err
	}
	return s.ownershipService.CreateOrgModuleOwnerTx(tx, orgID)
}

func (s *ModuleService) UpdateUserModule(caller Caller, modID uint, title string, descr string, repr string, files []*multipart.FileHeader, tags string, c *gin.Context) (uint, error) {
	userID := caller.UserID
	mod, err := s.GetModule(modID)
	if err != nil {
		return 0, err
	}

	repr = strings.TrimSpace(repr)
	if !utils.IsValidModuleName(repr) {
		return 0, fmt.Errorf("the module handle %s should not contain strange characters and its length should be between %d and %d characters long", repr, utils.ModuleReprMin, utils.ModuleReprMax)
	}
	if mod == nil {
		return 0, fmt.Errorf("no module found with id %d: %w", modID, utils.ErrNotFound)
	}
	reprExists, errReprExists := s.repo.ReprExistsExcept(mod.OwnerID, modID, repr)
	if errReprExists != nil {
		return 0, errReprExists
	}
	if reprExists {
		err = fmt.Errorf("the module handle %s is already taken..use a different one", repr)
		return 0, err
	}

	if err = utils.IsValidDescription(descr); err != nil {
		return 0, err
	}

	if !s.releaseService.userService.UserHasPermission(userID, models.UpdateModules) {
		if caller, err = s.linkedTo(caller, mod); err != nil {
			return 0, err
		}
		if !caller.CanManage(mod) {
			return 0, caller.refusal(mod)
		}
	}

	labels, err := utils.ParseTags(tags)
	if err != nil {
		return 0, err
	}
	keywords, err := s.CreateAndGetKeywords(labels)
	if err != nil {
		return 0, err
	}

	modPath, err := s.sourcePath(mod)
	if err != nil {
		return 0, err
	}

	mod.Update(title, repr, descr, keywords /*, utils.GetRepoName(repr)*/)
	err = s.repo.Update(mod)

	if err != nil {
		return 0, err
	}

	if !utils.FolderExists(modPath) {
		utils.CreateFolderPath(modPath)
	} else {
		utils.CleanFolder(modPath)
	}

	for i := range files {
		file := files[i]
		filePath := fmt.Sprintf("%s/%s", modPath, file.Filename)
		//filePath := fmt.Sprintf("%s/%s", modPath, file.Filename)
		if err := c.SaveUploadedFile(file, filePath); err != nil {
			s.logger.Errorf("module_service", "%s", err)
			return 0, err
		}

	}

	return mod.ID, nil
}

func (s ModuleService) GetFolderSize(mod *models.Module) (int64, error) {

	modPath, err := s.sourcePath(mod)
	if err != nil {
		return 0, err
	}

	if !utils.FolderExists(modPath) {
		err = fmt.Errorf("module path does not exist %s", modPath)
		return 0, err
	}

	sz, err := utils.ComputeFolderSizeBytes(modPath)
	if err != nil {
		return 0, err
	}
	return sz, nil
}

func (s *ModuleService) SuggestUserModuleRelease(caller Caller, modID uint, version string, description string, tags string, shouldInheritTags bool, developerSignature string) (uint, error) {
	userID := caller.UserID
	mod, err := s.GetModule(modID)
	if err != nil {
		return 0, err
	}
	if mod == nil {
		return 0, fmt.Errorf("couldn't find module with id %d that was suggested by user %d", modID, userID)
	}

	if caller, err = s.linkedTo(caller, mod); err != nil {
		return 0, err
	}
	if !caller.CanManage(mod) {
		return 0, caller.refusal(mod)
	}

	diskSize, err := s.GetFolderSize(mod)
	if err != nil {
		return 0, err
	}
	if diskSize == 0 {
		return 0, fmt.Errorf("the module size is 0. Cannot proceed with the release")
	}

	if !utils.IsValidVersion(version) {
		return 0, fmt.Errorf("invalid version suggested version string %s", version)
	}

	err = utils.IsValidDescription(description)
	if err != nil {
		return 0, fmt.Errorf("invalid release description %s", description)
	}

	keywords, err := s.getReleaseKeywords(tags, shouldInheritTags, mod)
	if err != nil {
		s.logger.Errorf("module service", "couldn't process tags for %d and module %d, version %s, got error : %s", userID, modID, version, err.Error())
		return 0, fmt.Errorf("couldn't process release tags")
	}
	return s.releaseService.SuggestUserModuleRelease(userID, mod, version, diskSize, description, keywords, developerSignature)
}

func (s ModuleService) getReleaseKeywords(tags string, shouldInheritTags bool, mod *models.Module) ([]models.Keyword, error) {
	//the user issued tags, we create them
	labels, err := utils.ParseTags(tags)
	if err != nil {
		return nil, err
	}
	keywords, err := s.CreateAndGetKeywords(labels)
	if err != nil {
		return nil, err
	}

	if shouldInheritTags {
		//we need to check the modules tags, see which do not exist in keywords list and add them
		keywords = s.keyword.MergeKeywords(keywords, mod.Keywords)
	}

	return keywords, nil

}

// setAuthorAndDownloads fills the public shape fields that are not stored on the module
func (s *ModuleService) setAuthorAndDownloads(mod *models.Module) error {
	var err error
	mod.AuthorHandle, mod.OrgID, mod.Downloads, err = s.repo.GetAuthorAndDownloads(mod.ID)
	return err
}

func (s *ModuleService) FindByID(id uint, org string) (*dto.ModuleDTO, error) {
	result, error := s.repo.FindByID(id, false)
	result, error = scopedModule(result, error, org)
	if error != nil {
		return nil, error
	}
	if result == nil {
		return nil, nil
	}
	if err := s.setAuthorAndDownloads(result); err != nil {
		return nil, err
	}
	res := dto.NewModuleDTO(*result)
	return res, error
}

func (s *ModuleService) GetModuleReleaseInfo(moduleName string, releaseName string, org string) (*dto.ModuleEnrichedDTO, error) {
	moduleName = strings.TrimSpace(moduleName)
	if moduleName == "" {
		return nil, fmt.Errorf("empty module name provided")
	}

	releaseName = strings.TrimSpace(releaseName)
	if releaseName == "" {
		return nil, fmt.Errorf("empty module version provided")
	}

	//lets see if we know this version token, is it equal to "latest"?
	moduleName = strings.ToLower(moduleName)
	releaseName = strings.ToLower(releaseName)

	theModule, err := s.repo.FindByNameOrReprNameOrRepoName(moduleName, org)
	if err != nil {
		return nil, err
	}
	if theModule == nil {
		return nil, fmt.Errorf("no module found with name %s: %w", moduleName, utils.ErrNotFound)
	}
	if err = s.setAuthorAndDownloads(theModule); err != nil {
		return nil, err
	}

	if releaseName == "latest" {
		var theRelease *models.ModuleRelease
		theRelease, err = s.releaseService.GetLastModuleRelease(theModule.ID)
		if err != nil {
			return nil, err
		}
		if theRelease == nil {
			return nil, fmt.Errorf("no release found with version %s@%s: %w", moduleName, releaseName, utils.ErrNotFound)
		}
		return dto.NewModuleEnrichedDTO(theModule, []models.ModuleRelease{*theRelease}), nil
	}

	//if not, we need to retrieve the release from the db,the release needs to be accepted ofc!
	theRelease, err := s.releaseService.GetAcceptedModuleReleaseByVersion(theModule.ID, releaseName)
	if err != nil {
		return nil, err
	}
	if theRelease == nil {
		return nil, fmt.Errorf("no release found with version %s@%s: %w", moduleName, releaseName, utils.ErrNotFound)
	}

	return dto.NewModuleEnrichedDTO(theModule, []models.ModuleRelease{*theRelease}), nil
}

func (s *ModuleService) GetModuleInfo(moduleName string, org string) (*dto.ModuleEnrichedDTO, error) {
	moduleName = strings.TrimSpace(moduleName)
	if moduleName == "" {
		return nil, fmt.Errorf("empty module name provided")
	}

	theModule, err := s.repo.FindByNameOrReprNameOrRepoName(moduleName, org)
	if err != nil {
		return nil, err
	}
	if theModule == nil {
		return nil, fmt.Errorf("no module found with name %s: %w", moduleName, utils.ErrNotFound)
	}
	if err = s.setAuthorAndDownloads(theModule); err != nil {
		return nil, err
	}

	//the module should have at least one ACCEPTED release so thus it is available in the REPOSITORY List
	id := theModule.ID
	moduleReleases, error := s.releaseService.GetModuleAcceptedReleases(id)
	if error != nil {
		return nil, error
	}
	if len(moduleReleases) == 0 {
		return nil, fmt.Errorf("the module with id %d has no accepted releases: %w", id, utils.ErrNotFound)
	}
	res := dto.NewModuleEnrichedDTO(theModule, moduleReleases)
	return res, error
}

// GetLatestVersions answers the highest accepted semver of each named module; unknown names are left out.
func (s *ModuleService) GetLatestVersions(names []string, org string) ([]dto.LatestVersionDTO, error) {
	latest := []dto.LatestVersionDTO{}
	for _, name := range names {
		theModule, err := s.repo.FindByNameOrReprNameOrRepoName(name, org)
		if err != nil {
			return nil, err
		}
		if theModule == nil {
			continue
		}
		releases, err := s.releaseService.GetModuleAcceptedReleases(theModule.ID)
		if err != nil {
			return nil, err
		}
		var highest *models.ModuleRelease
		for i := range releases {
			if highest == nil || utils.CompareVersions(releases[i].Version, highest.Version) > 0 {
				highest = &releases[i]
			}
		}
		if highest == nil {
			continue
		}
		latest = append(latest, dto.LatestVersionDTO{Name: theModule.RepoName, Version: highest.Version, ReleaseID: highest.ID, ReleasedAt: highest.ReleasedAt})
	}
	return latest, nil
}

func (s *ModuleService) GetMaxID() (uint, error) {
	return s.repo.GetMaxID()
}

func (s *ModuleService) GetModule(id uint) (*models.Module, error) {
	result, error := s.repo.FindByID(id, true)
	if error != nil {
		return nil, error
	}
	if result == nil {
		return nil, nil
	}
	return result, nil
}

func (s *ModuleService) deleteModuleReleases(userID uint, modID uint) (bool, error) {
	releaseIDS, err := s.releaseService.GetModuleReleaseIds(modID)
	if err != nil {
		return false, err
	}

	for i := range releaseIDS {
		res, err := s.releaseService.DeleteModuleRelease(userID, modID, releaseIDS[i])
		if err != nil {
			s.logger.Errorf("module service", "couldn't delete Module Release folder for mod: %d and release: %d", modID, releaseIDS[i])
			return false, err
		}
		if !res {
			s.logger.Errorf("module service", "couldn't delete Module Release folder for mod: %d and release: %d", modID, releaseIDS[i])
		}
	}
	return true, nil
}

func (s *ModuleService) deleteModule(userID uint, modID uint) (bool, error) {
	mod, err := s.GetModule(modID)
	if err != nil {
		s.logger.Errorf("module service", "couldn't find the module %d of user %d", modID, userID)
		return false, err
	}

	if mod == nil {
		return false, fmt.Errorf("no module found with id %d: %w", modID, utils.ErrNotFound)
	}
	// before anything is deleted: the module's source folder must be known
	modPath, pathErr := s.sourcePath(mod)
	if pathErr != nil {
		return false, pathErr
	}

	res, err := s.deleteModuleReleases(userID, modID)
	if res && err == nil {
		//let's delete also the module's folder
		modDeletionRes, modDeletionErr := s.repo.Delete(modID)
		if modDeletionErr != nil {
			return false, modDeletionErr
		}
		if !modDeletionRes {
			s.logger.Errorf("module service", "the module has already been deleted %d with user %d", userID, modID)
		}
		//let's remove the folder
		if utils.FolderExists(modPath) {
			utils.CleanFolder(modPath)
			utils.RemoveFolder(modPath)
		}

		//does this module has any releases ?
		//we need to remove also these
		err = s.releaseStore.RemoveAll(context.Background(), releaseModuleName(mod))
		if err != nil {
			s.logger.Errorf("module service", "couldn't remove the release files of module %d: %s", modID, err.Error())
		}
		// the dmo (developer_module_owners) is one row per developer, shared by all their modules: keep it
		return true, nil
	}
	return res, err
}

func (s *ModuleService) DeleteTx(caller Caller, modID uint) (bool, error) {
	return s.Delete(caller, modID)
}

func (s *ModuleService) Delete(caller Caller, modID uint) (bool, error) {
	if s.releaseService.userService.UserHasPermission(caller.UserID, models.DeleteModules) {
		return s.deleteModule(caller.UserID, modID)
	}
	mod, err := s.GetModule(modID)
	if err != nil {
		return false, err
	}
	if mod == nil {
		return false, fmt.Errorf("no module found with id %d: %w", modID, utils.ErrNotFound)
	}

	if caller, err = s.linkedTo(caller, mod); err != nil {
		return false, err
	}
	if !caller.CanManage(mod) {
		return false, caller.refusal(mod)
	}
	return s.deleteModule(caller.UserID, modID)
}

func (s *ModuleService) SearchByKeywords(tags []string, org string) ([]dto.ModuleDTO, error) {
	results, error := s.repo.SearchByKeywords(tags, org)
	if error != nil {
		return nil, error
	}
	var dtos []dto.ModuleDTO
	for i := 0; i < len(results); i++ {
		if err := s.setAuthorAndDownloads(&results[i]); err != nil {
			return nil, err
		}
		dtos = append(dtos, *dto.NewModuleDTO(results[i]))
	}
	return dtos, error
}

func (s *ModuleService) CreateAndGetKeywords(tags []string) ([]models.Keyword, error) {
	var keywords []models.Keyword
	for i := 0; i < len(tags); i++ {
		tag := tags[i]
		k, err := s.keyword.FindByLabel(tag)
		if err != nil {
			return nil, err
		}
		if k == nil {
			//need to create it
			k = models.NewKeyword(tag)
			s.keyword.Create(k)
		}
		keywords = append(keywords, *k)
	}
	return keywords, nil
}

func (s *ModuleService) CreateAndGetKeywordsTx(tx *gorm.DB, tags []string) ([]models.Keyword, error) {
	var keywords []models.Keyword
	for i := 0; i < len(tags); i++ {
		tag := tags[i]
		k, err := s.keyword.FindByLabelTx(tx, tag)
		if err != nil {
			return nil, err
		}
		if k == nil {
			//need to create it
			k = models.NewKeyword(tag)
			s.keyword.CreateTx(tx, k)
		}
		keywords = append(keywords, *k)
	}
	return keywords, nil
}

// SetVisibility marks a module community or premium; the route limits it to Admin and Maintainer
func (s *ModuleService) SetVisibility(modID uint, visibility string) error {
	mod, err := s.GetModule(modID)
	if err != nil {
		return err
	}
	if mod == nil {
		return fmt.Errorf("no module found with id %d: %w", modID, utils.ErrNotFound)
	}
	mod.Visibility = visibility
	return s.repo.Update(mod)
}

func (s ModuleService) SearchByComponents(nameTokens []string, descrTokens []string, tags []string, q []string, sort string, page int, pageSize int, visibility string, org string) ([]dto.ModuleDTO, int64, error) {
	results, total, err := s.repo.SearchByComponents(nameTokens, descrTokens, tags, q, sort, page, pageSize, visibility, org)
	if err != nil {
		return nil, 0, err
	}

	dtos := []dto.ModuleDTO{}
	for i := range results {
		releaseCNT, countErr := s.releaseService.GetReleaseAcceptedCountForModule(results[i].ID)
		if countErr != nil {
			s.logger.Errorf("module service", "error while counting accepted releases for the modules %s", countErr.Error())
			continue
		}
		if err = s.setAuthorAndDownloads(&results[i]); err != nil {
			return nil, 0, err
		}
		dtos = append(dtos, *dto.NewModuleDTOWithReleaseInformation(results[i], releaseCNT))
	}
	return dtos, total, err
}

func (s ModuleService) GetUserModules(userID uint) ([]dto.ModuleEnrichedDTO, error) {

	userAccount, err := s.developerService.FindUserByID(userID)
	if err != nil {
		return nil, fmt.Errorf("couldn't find user with ID %d", userID)
	}

	owner, err := s.ownershipService.GetModuleOwner(models.Dev, userAccount.ID)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, nil
	}
	results, err := s.repo.FindByOwner(owner)
	if err != nil {
		return nil, err
	}
	var dtos []dto.ModuleEnrichedDTO
	for i := range results {
		theReleases, err := s.releaseService.GetAllModuleReleases(results[i].ID)
		if err != nil {
			return nil, err
		}
		/*		if theReleases == nil {
				continue
			}*/
		if err = s.setAuthorAndDownloads(&results[i]); err != nil {
			return nil, err
		}
		dto := dto.NewModuleEnrichedDTOWithReleaseDTO(&results[i], theReleases)
		dtos = append(dtos, *dto)
	}
	return dtos, err
}

func (s ModuleService) GetModulesByOrder(order []uint) ([]models.Module, error) {
	return s.repo.GetModules(order)
}

/*
func (s ModuleService) getColumnTokenConditionString(columnName string, tokens []string) (string, []any) {
	if len(tokens) == 0 {
		return "", nil
	}
	var conditions []string
	var args []any

	for _, t := range tokens {
		conditions = append(conditions, columnName+" LIKE ?")
		args = append(args, "%"+t+"%")
	}
	return strings.Join(conditions, " OR "), args
}*/
