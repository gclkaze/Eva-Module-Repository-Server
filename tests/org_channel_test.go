package tests

import (
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/magiconair/properties/assert"
)

// Q8-08-S2/S3/S5 against MySQL: the SQL parts the handler tests (fake repositories) cannot reach. NOT RUN while the
// batch lock is held: rerun in a lock gap.

const (
	chanOrgA = "5b1f1c9e-6a54-4b9a-9f0e-2d1c8a7e3b10"
	chanOrgB = "0c9d2a41-7e33-4f5b-8a10-6d2e9b4c1f77"
)

// ownedBy moves a module to an organization owner (module_owners row of type Organization with the org id)
func ownedBy(modID uint, org string, t *testing.T) {
	t.Helper()
	db := TheTestServer.GetBackend().GetModuleRepository().GetDB()
	var typ models.ModuleOwnerType
	assert.Equal(t, db.Where("label = ?", models.Organization.String()).First(&typ).Error == nil, true)
	var owner models.ModuleOwner
	if err := db.Where("type_id = ? AND org_ref = ?", typ.ID, org).First(&owner).Error; err != nil {
		owner = models.ModuleOwner{TypeID: typ.ID, OrgRef: org}
		assert.Equal(t, db.Create(&owner).Error == nil, true) // two organizations: the unique index covers the org id
	}
	assert.Equal(t, db.Model(&models.Module{}).Where("id = ?", modID).Update("owner_id", owner.ID).Error == nil, true)
}

func listedIDs(mods []dto.ModuleDTO) map[uint]bool {
	ids := map[uint]bool{}
	for _, m := range mods {
		ids[m.ID] = true
	}
	return ids
}

func TestChannelScopeInSQL(t *testing.T) {
	// (module handles take letters, digits and spaces, no hyphen)
	general := NamedModuleVersionsCreated("chanscope general", []string{"1.0.0"}, t)
	a := NamedModuleVersionsCreated("chanscope a", []string{"1.0.0"}, t)
	b := NamedModuleVersionsCreated("chanscope b", []string{"1.0.0"}, t)
	ownedBy(a, chanOrgA, t)
	ownedBy(b, chanOrgB, t)

	ms := TheTestServer.GetBackend().GetModuleService()
	for _, tc := range []struct {
		org  string
		want map[uint]bool
	}{
		{"", map[uint]bool{general: true}},
		{chanOrgA, map[uint]bool{a: true}},
		{chanOrgB, map[uint]bool{b: true}},
	} {
		// the S9 empty search: every accepted module of the channel, the count and the page agree
		all, total, err := ms.SearchByComponents(nil, nil, nil, nil, utils.SortNewest, 1, 100, "", tc.org)
		assert.Equal(t, err == nil, true)
		ids := listedIDs(all)
		assert.Equal(t, int64(len(all)), total)
		for _, id := range []uint{general, a, b} {
			assert.Equal(t, ids[id], tc.want[id])
		}
		// a word search
		named, _, err := ms.SearchByComponents([]string{"chanscope"}, nil, nil, nil, utils.SortNewest, 0, 0, "", tc.org)
		assert.Equal(t, err == nil, true)
		ids = listedIDs(named)
		for _, id := range []uint{general, a, b} {
			assert.Equal(t, ids[id], tc.want[id])
		}
		// the keyword search
		tagged, err := ms.SearchByKeywords([]string{"chanscope"}, tc.org)
		assert.Equal(t, err == nil, true)
		ids = listedIDs(tagged)
		for _, id := range []uint{general, a, b} {
			assert.Equal(t, ids[id], tc.want[id])
		}
		// by id, by name and the latest versions
		for _, id := range []uint{general, a, b} {
			m, err := ms.FindByID(id, tc.org)
			assert.Equal(t, err == nil, true)
			assert.Equal(t, m != nil, tc.want[id])
			if m == nil {
				continue
			}
			info, err := ms.GetModuleInfo(m.RepoName, tc.org)
			assert.Equal(t, err == nil && info != nil, true)
			latest, err := ms.GetLatestVersions([]string{m.RepoName}, tc.org)
			assert.Equal(t, err == nil && len(latest) == 1, true)
		}
	}
	// a name outside the channel is unknown
	mA, _ := ms.FindByID(a, chanOrgA)
	_, err := ms.GetModuleInfo(mA.RepoName, "")
	assert.Equal(t, err != nil, true)
	_, err = ms.GetModuleInfo(mA.RepoName, chanOrgB)
	assert.Equal(t, err != nil, true)
}

// S5: the author join only counts a developer owner; an organization's module shows its id and no handle
func TestOrgModuleOwnerTypeInSQL(t *testing.T) {
	general := NamedModuleVersionsCreated("chanowner general", []string{"1.0.0"}, t)
	a := NamedModuleVersionsCreated("chanowner a", []string{"1.0.0"}, t)
	ownedBy(a, chanOrgA, t)

	ms := TheTestServer.GetBackend().GetModuleService()
	g, err := ms.FindByID(general, "")
	assert.Equal(t, err == nil && g != nil, true)
	assert.Equal(t, g.AuthorHandle != "", true)
	assert.Equal(t, g.OwnerType, "")
	o, err := ms.FindByID(a, chanOrgA)
	assert.Equal(t, err == nil && o != nil, true)
	assert.Equal(t, o.AuthorHandle, "")
	assert.Equal(t, o.OwnerType, "org")
	assert.Equal(t, o.OrgID, chanOrgA)
}

// two organizations may own modules: the owner index is (type, entity, org), and the old (type, entity) index is dropped at start
func TestOwnerIndexCoversTheOrganization(t *testing.T) {
	db := TheTestServer.GetBackend().GetModuleRepository().GetDB()
	assert.Equal(t, db.Migrator().HasIndex(&models.ModuleOwner{}, "idx_type_entity"), false)
	assert.Equal(t, db.Migrator().HasIndex(&models.ModuleOwner{}, "idx_type_entity_org"), true)
	m1 := NamedModuleVersionsCreated("chanindex one", []string{"1.0.0"}, t)
	m2 := NamedModuleVersionsCreated("chanindex two", []string{"1.0.0"}, t)
	ownedBy(m1, chanOrgA, t)
	ownedBy(m2, chanOrgB, t) // would collide on (Organization, 0) with the old index
}
