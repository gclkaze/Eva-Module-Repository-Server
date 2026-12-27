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

package repositories

import (
	"errors"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"gorm.io/gorm"
)

type DeveloperModuleOwnerRepository interface {
	Create(d *models.Developer, mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error)
	CreateTx(tx *gorm.DB, d *models.Developer, mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error)
	FindByDevAndModOwner(mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error)
	Delete(id uint) (bool, error)
	// FixDeveloperOwners points the developer links and releases of developer-owned modules at the developer of the
	// owner's account. With dryRun it only counts.
	FixDeveloperOwners(dryRun bool) (DeveloperOwnerFix, error)
}

// DeveloperOwnerFix counts what FixDeveloperOwners changes (or would change). NoDeveloper owners have no developer
// record for their account and are left as they are.
type DeveloperOwnerFix struct {
	Links, Releases, NoDeveloper int64
}

// A developer owner's entity_id is the account id (Caller.CanManage). Older rows took the developer whose id equals
// it, who may be someone else: the link and the releases are matched by developers.user_id instead. Both WHERE clauses
// stop matching once fixed, so running it again changes nothing.
const (
	devOwners = "JOIN module_owner_types t ON t.id = o.type_id AND t.label = 'Dev' JOIN developers d ON d.user_id = o.entity_id"

	wrongLinks  = "developer_module_owners l JOIN module_owners o ON o.id = l.module_owner_id " + devOwners
	wrongLinkIf = " WHERE l.developer_id <> d.id"

	wrongReleases  = "module_releases r JOIN modules m ON m.id = r.module_id JOIN module_owners o ON o.id = m.owner_id " + devOwners
	wrongReleaseIf = " WHERE r.creator_id = o.entity_id AND d.id <> o.entity_id"

	ownersWithoutDeveloper = "SELECT COUNT(*) FROM module_owners o JOIN module_owner_types t ON t.id = o.type_id AND t.label = 'Dev' " +
		"LEFT JOIN developers d ON d.user_id = o.entity_id WHERE d.id IS NULL AND o.deleted_at IS NULL"
)

func (m developerModuleOwnerRepository) FixDeveloperOwners(dryRun bool) (DeveloperOwnerFix, error) {
	var fix DeveloperOwnerFix
	err := m.db.Transaction(func(tx *gorm.DB) error {
		for query, count := range map[string]*int64{
			"SELECT COUNT(*) FROM " + wrongLinks + wrongLinkIf:       &fix.Links,
			"SELECT COUNT(*) FROM " + wrongReleases + wrongReleaseIf: &fix.Releases,
			ownersWithoutDeveloper:                                   &fix.NoDeveloper,
		} {
			if err := tx.Raw(query).Scan(count).Error; err != nil {
				return err
			}
		}
		if dryRun {
			return nil
		}
		if err := tx.Exec("UPDATE " + wrongLinks + " SET l.developer_id = d.id" + wrongLinkIf).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE " + wrongReleases + " SET r.creator_id = d.id" + wrongReleaseIf).Error
	})
	return fix, err
}

type developerModuleOwnerRepository struct {
	db *gorm.DB
}

func NewDeveloperModuleOwnerRepository(db *gorm.DB) DeveloperModuleOwnerRepository {
	return &developerModuleOwnerRepository{db: db}
}

func (m *developerModuleOwnerRepository) Create(d *models.Developer, mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error) {
	dmo := models.NewDeveloperModuleOwner(*d, *mo)
	m.db.Create(dmo)
	return dmo, nil
}

func (m *developerModuleOwnerRepository) CreateTx(tx *gorm.DB, d *models.Developer, mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error) {
	dmo := models.NewDeveloperModuleOwner(*d, *mo)
	tx.Create(dmo)
	return dmo, nil
}

func (m developerModuleOwnerRepository) FindByDevAndModOwner(mo *models.ModuleOwner) (*models.DeveloperModuleOwner, error) {
	var dmo models.DeveloperModuleOwner
	res := m.db.Preload("Developer").Preload("ModuleOwner").Where("module_owner_id = ?", mo.ID).First(&dmo)
	if errors.Is(res.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &dmo, nil
}

func (m developerModuleOwnerRepository) Delete(id uint) (bool, error) {
	var r models.DeveloperModuleOwner
	res := m.db.Where(id).Delete(&r)

	if res.Error != nil {
		return false, res.Error
	}

	if res.RowsAffected == 0 {
		return false, nil
	}

	return true, nil
}
