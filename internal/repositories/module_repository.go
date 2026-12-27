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

// Package repositories contains
package repositories

import (
	"errors"
	"fmt"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ownerScope is the one channel filter of the read routes, in the query itself (so counts and pages agree).
// org "" is General: no organization-owned module. An organization id is the Org channel: that organization's modules only.
func ownerScope(org string) (string, []any) {
	if org == "" {
		return "modules.owner_id NOT IN (SELECT module_owners.id FROM module_owners JOIN module_owner_types ON module_owner_types.id = module_owners.type_id WHERE module_owner_types.label = 'Organization')", nil
	}
	return "modules.owner_id IN (SELECT module_owners.id FROM module_owners WHERE module_owners.org_ref = ?)", []any{org}
}

type ModuleRepository interface {
	Create(dev *models.Module) error
	CreateTx(tx *gorm.DB, dev *models.Module) error
	Update(mod *models.Module) error
	FindByID(id uint, preload bool) (*models.Module, error)
	// the three below are read routes: org is the channel of the call (see ownerScope)
	FindByNameOrReprNameOrRepoName(moduleString string, org string) (*models.Module, error)
	SearchByKeywords(tags []string, org string) ([]models.Module, error)
	// visibility "" is every module, else only that visibility
	SearchByComponents(nameTags []string, descrTags []string, tags []string, q []string, sort string, page int, pageSize int, visibility string, org string) ([]models.Module, int64, error)

	Delete(id uint) (bool, error)
	GetDB() *gorm.DB
	GetMaxID() (uint, error)
	// the module name (repr) is unique per owner
	ReprExists(ownerID uint, repr string) (bool, error)
	ReprExistsExcept(ownerID uint, id uint, repr string) (bool, error)

	FindByOwner(owner *models.ModuleOwner) ([]models.Module, error)
	// the two below are the purge of an organization (BL-391): they see and remove the soft-deleted rows too
	FindAllByOwner(owner *models.ModuleOwner) ([]models.Module, error)
	Purge(id uint) error

	GetModules([]uint) ([]models.Module, error)

	// GetAuthorAndDownloads returns the owner developer's handle (only a developer owner has one), the owning
	// organization's id (only an organization owner has one) and the downloads of all the module's releases
	GetAuthorAndDownloads(moduleID uint) (string, string, uint64, error)
}

type moduleRepository struct {
	db         *gorm.DB
	statusRepo ReleaseStatusRepository
}

func NewModuleRepository(db *gorm.DB, releaseStatusRepo ReleaseStatusRepository) ModuleRepository {
	return &moduleRepository{db: db, statusRepo: releaseStatusRepo}
}

func (r moduleRepository) GetModules(moduleOrder []uint) ([]models.Module, error) {
	var modules []models.Module
	if err := r.db.
		Model(&models.Module{}).
		Preload("Keywords").
		Where("id IN ?", moduleOrder).
		Find(&modules).Error; err != nil {
		return nil, err
	}
	return modules, nil
}

func (r moduleRepository) GetAuthorAndDownloads(moduleID uint) (string, string, uint64, error) {
	// the developers join only counts for a Dev owner: an organization owner's entity id is no developer id
	var handle string
	err := r.db.Raw("SELECT COALESCE(MAX(developers.handle), '') FROM modules JOIN module_owners ON module_owners.id = modules.owner_id JOIN module_owner_types ON module_owner_types.id = module_owners.type_id AND module_owner_types.label = 'Dev' JOIN developers ON developers.user_id = module_owners.entity_id WHERE modules.id = ?", moduleID).Scan(&handle).Error
	if err != nil {
		return "", "", 0, err
	}

	// an organization owner shows its id (module_owners.org_ref, empty for the other types), no name
	var orgID string
	err = r.db.Raw("SELECT COALESCE(MAX(module_owners.org_ref), '') FROM modules JOIN module_owners ON module_owners.id = modules.owner_id WHERE modules.id = ?", moduleID).Scan(&orgID).Error
	if err != nil {
		return "", "", 0, err
	}

	var downloads uint64
	err = r.db.Raw("SELECT COALESCE(SUM(release_statistics.download_count), 0) FROM release_statistics JOIN module_releases ON module_releases.id = release_statistics.release_id WHERE module_releases.module_id = ? AND module_releases.deleted_at IS NULL AND release_statistics.deleted_at IS NULL", moduleID).Scan(&downloads).Error
	if err != nil {
		return "", "", 0, err
	}
	return handle, orgID, downloads, nil
}

func (r *moduleRepository) GetDB() *gorm.DB {
	return r.db
}
func (r *moduleRepository) Create(mod *models.Module) error {
	return r.db.Create(mod).Error
}

func (r *moduleRepository) CreateTx(tx *gorm.DB, mod *models.Module) error {
	return tx.Create(mod).Error
}

func (r moduleRepository) FindByID(id uint, preload bool) (*models.Module, error) {
	var m models.Module
	var err error
	if preload {
		err = r.db.Preload("Owner").Preload("Keywords").Preload("Owner.Type").Preload("Owner.Type").First(&m, id).Error
	} else {
		// the owner type is always loaded: the public reads need it to leave organization modules out
		err = r.db.Preload("Owner").Preload("Owner.Type").First(&m, id).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &m, nil
}

func (r moduleRepository) FindByOwner(owner *models.ModuleOwner) ([]models.Module, error) {
	var modules []models.Module
	err := r.db.Preload("Owner").Preload("Keywords").Preload("Owner.Type").Preload("Owner.Type").
		Where("owner_id = ?", owner.ID).
		Find(&modules).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return modules, nil
}

func (r moduleRepository) FindAllByOwner(owner *models.ModuleOwner) ([]models.Module, error) {
	var modules []models.Module
	err := r.db.Unscoped().Preload("Owner").Preload("Owner.Type").Where("owner_id = ?", owner.ID).Find(&modules).Error
	return modules, err
}

// Purge deletes a module for real, in one transaction, with everything that belongs to it: the download statistics and
// keyword links of its releases, the releases, its own keyword links and the module row. The keywords themselves stay.
func (r moduleRepository) Purge(id uint) error {
	const releases = "(SELECT id FROM module_releases WHERE module_id = ?)"
	return r.db.Transaction(func(tx *gorm.DB) error {
		for _, q := range []string{
			"DELETE FROM release_statistics WHERE release_id IN " + releases,
			"DELETE FROM release_keywords WHERE module_release_id IN " + releases,
			"DELETE FROM module_releases WHERE module_id = ?",
			"DELETE FROM module_keywords WHERE module_id = ?",
			"DELETE FROM modules WHERE id = ?",
		} {
			if err := tx.Exec(q, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r moduleRepository) FindByNameOrReprNameOrRepoName(moduleName string, org string) (*models.Module, error) {
	var m models.Module
	scope, scopeArgs := ownerScope(org)
	err := r.db.Preload("Owner").Preload("Keywords").Preload("Owner.Type").Preload("Owner.Type").Where("repo_name = ?", moduleName).
		Where(scope, scopeArgs...).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r moduleRepository) Delete(id uint) (bool, error) {
	var m models.Module
	res := r.db.Where(id).Delete(&m)

	if res.Error != nil {
		return false, res.Error
	}

	if res.RowsAffected == 0 {
		return false, nil
	}

	return true, nil
}

func (r moduleRepository) GetMaxID() (uint, error) {
	var maxID uint
	err := r.db.
		Model(&models.Module{}).
		Select("COALESCE(MAX(id), 0)").
		Scan(&maxID).Error

	if err != nil {
		return 0, err
	}
	return maxID, err
}

func (r moduleRepository) ReprExists(ownerID uint, repr string) (bool, error) {
	var m models.Module
	err := r.db.Where("owner_id = ? AND repr = ?", ownerID, repr).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

func (r moduleRepository) ReprExistsExcept(ownerID uint, id uint, repr string) (bool, error) {
	var m models.Module
	err := r.db.Where("owner_id = ? AND repr = ? AND id != ?", ownerID, repr, id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

func (r *moduleRepository) Update(mod *models.Module) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(mod).Error; err != nil {
			return err
		}
		if err := tx.Model(mod).Association("Keywords").Replace(mod.Keywords); err != nil {
			return err
		}
		return nil
	})
	return err
}

func (r moduleRepository) SearchByKeywords(tags []string, org string) ([]models.Module, error) {
	var results []models.Module
	scope, scopeArgs := ownerScope(org)

	whereTitleClause := utils.BuildWhereConditionStringForUniqueAttrsContaining("title", tags)
	whereReprClause := utils.BuildWhereConditionStringForUniqueAttrsContaining("repr", tags)
	whereDescriptionClause := utils.BuildWhereConditionStringForUniqueAttrsContaining("description", tags)

	r.db.
		Where("("+whereTitleClause+" OR "+whereReprClause+" OR "+whereDescriptionClause+") AND "+scope, scopeArgs...).
		Find(&results)

	whereKeywordsClause := utils.BuildWhereConditionStringForUniqueAttrsContaining("keywords.label", tags)
	selection := "modules.id, modules.repr, modules.title, modules.description "
	var taggedResults []models.Module

	if results != nil {
		if len(results) != 0 {
			var ids []uint
			for i := 0; i < len(results); i++ {
				ids = append(ids, results[i].ID)
			}
			q := fmt.Sprintf("SELECT %s FROM modules LEFT JOIN module_keywords ON modules.id = module_keywords.module_id LEFT JOIN keywords ON keywords.id = module_keywords.keyword_id WHERE ( %s ) AND modules.id NOT IN ? AND %s ", selection, whereKeywordsClause, scope)
			r.db.Raw(q, append([]any{ids}, scopeArgs...)...).Scan(&taggedResults)

		} else {
			q := fmt.Sprintf("SELECT %s FROM modules LEFT JOIN module_keywords ON modules.id = module_keywords.module_id LEFT JOIN keywords ON keywords.id = module_keywords.keyword_id WHERE ( %s ) AND %s", selection, whereKeywordsClause, scope)
			r.db.Raw(q, scopeArgs...).Scan(&taggedResults)
		}
	}

	results = append(results, taggedResults...)
	return results, nil
}

// SearchByComponents answers one page of the matching modules and the total number of matches.
// sort is a name from utils.ParseSearchSort; pageSize 0 means no paging (all matches).
func (r moduleRepository) SearchByComponents(nameTags []string, descrTags []string, tags []string, q []string, sort string, page int, pageSize int, visibility string, org string) ([]models.Module, int64, error) {
	var results []models.Module

	accepted, err := r.statusRepo.GetStatus(Accepted)
	if err != nil {
		return nil, 0, err
	}
	if accepted == nil {
		return nil, 0, fmt.Errorf("couldn't find accepted release status in the storage")
	}
	acceptedReleaseConditionQueryPart := fmt.Sprintf("(SELECT COUNT(*) FROM module_releases WHERE module_releases.module_id = modules.id AND module_releases.status_id = %d) > 0", accepted.ID)

	nameWords, descrWords, tagWords, qWords := utils.SplitWords(nameTags), utils.SplitWords(descrTags), utils.SplitWords(tags), utils.SplitWords(q)
	whereQuery, args := utils.BuildSearchWhere(nameWords, descrWords, tagWords, qWords)
	if whereQuery != "" {
		whereQuery = fmt.Sprintf("( %s ) AND %s", whereQuery, acceptedReleaseConditionQueryPart)
	} else {
		whereQuery = acceptedReleaseConditionQueryPart
	}
	scope, scopeArgs := ownerScope(org)
	whereQuery += " AND " + scope
	args = append(args, scopeArgs...)
	if visibility != "" {
		whereQuery += " AND modules.visibility = ?"
		args = append(args, visibility)
	}

	var total int64
	if err = r.db.Model(&models.Module{}).Where(whereQuery, args...).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	allWords := append(append(append(nameWords, descrWords...), tagWords...), qWords...)
	orderSQL, orderArgs := utils.BuildSearchOrder(sort, allWords, accepted.ID)
	query := r.db.Where(whereQuery, args...).Preload("Keywords").
		Order(clause.OrderBy{Expression: clause.Expr{SQL: orderSQL, Vars: orderArgs}})
	if pageSize > 0 {
		query = query.Limit(pageSize).Offset((page - 1) * pageSize)
	}
	err = query.Find(&results).Error
	return results, total, err
}
