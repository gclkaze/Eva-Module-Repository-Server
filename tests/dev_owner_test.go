package tests

import (
	"encoding/json"
	"net/http"
	"path"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/magiconair/properties/assert"
	"gorm.io/gorm"
)

// MODREPO-DEV-OWNER against MySQL: a developer whose developer id differs from the account id is credited on the
// module and its release, and fix-developer-owners repairs the rows an older server wrote, once.
func TestDeveloperOwnerWithAnotherDeveloperID(t *testing.T) {
	backend := TheTestServer.GetBackend()
	us := backend.GetUserService()
	db := backend.GetModuleRepository().GetDB()
	u, err := us.GetFirstWithRole(models.User.String())
	assert.Equal(t, err == nil, true)

	// move the simple user's developer to another id, and give its old id (= the account id) to someone else
	dev, err := us.FindByAccountID(u.ID)
	assert.Equal(t, err == nil && dev != nil, true)
	oldID, newID := dev.ID, dev.ID+1000
	// one connection: FOREIGN_KEY_CHECKS is a session setting
	move := func(from, to uint) {
		t.Helper()
		err := db.Connection(func(c *gorm.DB) error {
			for _, q := range []string{
				"UPDATE developers SET id = ? WHERE id = ?",
				"UPDATE developer_module_owners SET developer_id = ? WHERE developer_id = ?",
				"UPDATE module_releases SET creator_id = ? WHERE creator_id = ?",
			} {
				if err := c.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
					return err
				}
				if err := c.Exec(q, to, from).Error; err != nil {
					return err
				}
			}
			return c.Exec("SET FOREIGN_KEY_CHECKS = 1").Error
		})
		assert.Equal(t, err == nil, true)
	}
	move(oldID, newID)
	t.Cleanup(func() { move(newID, oldID) })

	const email = "devowner-other@example.com"
	otherID, err := us.CreateUser("devownerother", "Other", "Developer", email, GetDefaultUserPassword(), true)
	assert.Equal(t, err == nil, true)
	move(otherID, oldID)
	t.Cleanup(func() {
		db.Unscoped().Delete(&models.Developer{}, oldID)
		db.Unscoped().Delete(&models.UserAccount{}, "email = ?", email)
	})

	// the new module is linked to the account's developer, its folder is named after the account
	title, _, tags, description, filePath := GetNamedModuleInfo("devown", "assignvalue.eva", t)
	login := UserLogsIn(u, GetDefaultUserPassword(), t, TheTestServer.GetRouter())
	rec := ModuleCreate(title, "devown module", tags, description, filePath, login, t, TheTestServer.GetRouter())
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var created models.RequestResult[uint]
	assert.Equal(t, json.Unmarshal(rec.Body.Bytes(), &created) == nil, true)
	modID := created.Value
	assert.Equal(t, utils.FileExists(path.Join(TheTestServer.GetDeveloperModuleFolder(u.ID, modID), "assignvalue.eva")), true)

	mod, err := backend.GetModuleService().GetModule(modID)
	assert.Equal(t, err == nil && mod != nil, true)
	link := func() uint {
		t.Helper()
		dmo, err := backend.GetModuleOwnershipService().FindDeveloperModuleOwner(&mod.Owner)
		assert.Equal(t, err == nil && dmo != nil, true)
		return dmo.DeveloperID
	}
	assert.Equal(t, link(), newID)

	rec = ModuleSuggest(modID, "1.0.0", &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusOK)
	var suggested models.RequestResult[uint]
	assert.Equal(t, json.Unmarshal(rec.Body.Bytes(), &suggested) == nil, true)
	creator := func() uint {
		t.Helper()
		rel, err := backend.GetReleaseService().GetRelease(suggested.Value)
		assert.Equal(t, err == nil && rel != nil, true)
		return rel.CreatorID
	}
	assert.Equal(t, creator(), newID)
	found, err := backend.GetModuleService().FindByID(modID, "")
	assert.Equal(t, err == nil && found != nil, true)
	assert.Equal(t, found.AuthorHandle, dev.Handle)

	// the rows as an older server wrote them
	assert.Equal(t, db.Exec("UPDATE developer_module_owners SET developer_id = ? WHERE module_owner_id = ?", oldID, mod.OwnerID).Error == nil, true)
	assert.Equal(t, db.Exec("UPDATE module_releases SET creator_id = ? WHERE id = ?", oldID, suggested.Value).Error == nil, true)

	ownership := backend.GetModuleOwnershipService()
	wrong, err := ownership.FixDeveloperOwners(true)
	assert.Equal(t, err == nil, true)
	assert.Equal(t, wrong.Links >= 1 && wrong.Releases >= 1, true)
	assert.Equal(t, creator(), oldID) // the dry run changed nothing

	fixed, err := ownership.FixDeveloperOwners(false)
	assert.Equal(t, err == nil, true)
	assert.Equal(t, fixed, wrong)
	assert.Equal(t, link(), newID)
	assert.Equal(t, creator(), newID)

	again, err := ownership.FixDeveloperOwners(false)
	assert.Equal(t, err == nil, true)
	assert.Equal(t, again, repositories.DeveloperOwnerFix{NoDeveloper: fixed.NoDeveloper})
	assert.Equal(t, creator(), newID)
}
