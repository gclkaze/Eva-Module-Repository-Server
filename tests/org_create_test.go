package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/magiconair/properties/assert"
)

// Q8-08-CREATE against MySQL: a developer linked to an organization publishes for it, manages it, and its releases go
// through the organization's approval. NOT RUN while the batch lock is held.

// linkDeveloper links the simple user's developer to an organization ("" unlinks) and unlinks it again at the end
func linkDeveloper(org string, t *testing.T) *models.UserAccount {
	t.Helper()
	u, err := TheTestServer.GetBackend().GetUserService().GetFirstWithRole(models.User.String())
	assert.Equal(t, err == nil, true)
	db := TheTestServer.GetBackend().GetModuleRepository().GetDB()
	set := func(v string) {
		assert.Equal(t, db.Model(&models.Developer{}).Where("id = ?", u.ID).Update("org_id", v).Error == nil, true)
	}
	set(org)
	t.Cleanup(func() { set("") })
	return u
}

// uploadFor posts a module upload as the simple user with the given extra form fields
func uploadFor(name string, extra map[string]string, t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	u, _ := TheTestServer.GetBackend().GetUserService().GetFirstWithRole(models.User.String())
	login := UserLogsIn(u, GetDefaultUserPassword(), t, TheTestServer.GetRouter())
	_, _, tags, description, filePath := GetNamedModuleInfo(name, "assignvalue.eva", t)
	fields := map[string]string{"title": name, "repr": name, "tags": tags, "description": description}
	for k, v := range extra {
		fields[k] = v
	}
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	for k, v := range fields {
		assert.Equal(t, w.WriteField(k, v) == nil, true)
	}
	f, err := os.Open(filePath)
	assert.Equal(t, err == nil, true)
	defer f.Close()
	part, _ := w.CreateFormFile("file", f.Name())
	_, err = io.Copy(part, f)
	assert.Equal(t, err == nil, true)
	w.Close()
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleUploadEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+login.Value.AccessToken)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	TheTestServer.GetRouter().ServeHTTP(rec, req)
	return rec
}

func TestUploadForOrgNeedsALinkedDeveloper(t *testing.T) {
	linkDeveloper("", t)
	rec := uploadFor("orgcreate nolink", map[string]string{"forOrg": "1"}, t)
	assert.Equal(t, rec.Code, http.StatusBadRequest)
}

func TestLinkedDeveloperPublishesForTheOrganization(t *testing.T) {
	u := linkDeveloper(chanOrgA, t)
	// an organization id in the request is never trusted: the developer's own link decides
	rec := uploadFor("orgcreate linked", map[string]string{"forOrg": "1", "orgId": chanOrgB, "org_id": chanOrgB}, t)
	assert.Equal(t, rec.Code, http.StatusOK)
	var created models.RequestResult[uint]
	assert.Equal(t, json.Unmarshal(rec.Body.Bytes(), &created) == nil, true)
	modID := created.Value

	ms := TheTestServer.GetBackend().GetModuleService()
	mod, err := ms.GetModule(modID)
	assert.Equal(t, err == nil && mod != nil, true)
	assert.Equal(t, mod.Owner.IsOrganization(), true)
	assert.Equal(t, mod.Owner.OrgRef, chanOrgA)

	// the source folder: <module folder>/orgs/<org id>/<module id>
	moduleFolder := path.Dir(path.Dir(TheTestServer.GetDeveloperFolder(u.ID)))
	assert.Equal(t, utils.FileExists(path.Join(moduleFolder, "orgs", chanOrgA, utils.UintToString(modID), "assignvalue.eva")), true)

	// the public reads hide it; its own org's channel shows it
	pub, err := ms.FindByID(modID, "")
	assert.Equal(t, err == nil && pub == nil, true)
	own, err := ms.FindByID(modID, chanOrgA)
	assert.Equal(t, err == nil && own != nil, true)
	other, err := ms.FindByID(modID, chanOrgB)
	assert.Equal(t, err == nil && other == nil, true)

	// a second module of the same organization reuses the organization's owner row
	rec = uploadFor("orgcreate linked two", map[string]string{"forOrg": "1"}, t)
	assert.Equal(t, rec.Code, http.StatusOK)

	// suggest: the release's creator is the developer; the platform's supervise route refuses it; the org admin approves
	login := UserLogsIn(u, GetDefaultUserPassword(), t, TheTestServer.GetRouter())
	rec = ModuleSuggest(modID, "1.0.0", &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusOK)
	var suggested models.RequestResult[uint]
	assert.Equal(t, json.Unmarshal(rec.Body.Bytes(), &suggested) == nil, true)
	rel, err := TheTestServer.GetBackend().GetReleaseService().GetRelease(suggested.Value)
	assert.Equal(t, err == nil && rel != nil, true)
	assert.Equal(t, rel.CreatorID, u.ID)

	admin := AdminLogin(t)
	rec = ModuleReleaseAccept(suggested.Value, &admin.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusForbidden)

	rs := TheTestServer.GetBackend().GetReleaseService()
	pending, err := rs.PendingOrgReleases(services.Caller{OrgID: chanOrgA, OrgRole: "admin"})
	assert.Equal(t, err == nil, true)
	found := false
	for _, p := range pending {
		found = found || p.ReleaseID == suggested.Value
	}
	assert.Equal(t, found, true)
	pendingB, err := rs.PendingOrgReleases(services.Caller{OrgID: chanOrgB, OrgRole: "admin"})
	assert.Equal(t, err == nil && len(pendingB) == 0, true)
	_, err = rs.PendingOrgReleases(services.Caller{OrgID: chanOrgA, OrgRole: "member"})
	assert.Equal(t, err != nil, true)

	_, err = rs.AcceptOrgModuleRelease(services.Caller{OrgID: chanOrgA, OrgRole: "admin"}, suggested.Value)
	assert.Equal(t, err == nil, true)
	pending, _ = rs.PendingOrgReleases(services.Caller{OrgID: chanOrgA, OrgRole: "admin"})
	for _, p := range pending {
		assert.Equal(t, p.ReleaseID != suggested.Value, true)
	}

	// update and delete by the linked developer
	rec = ModuleUpdate(modID, "Renamed", "orgcreate renamed", "a,b", "d", path.Join(TestResourcesFolder, "assignvalue.eva"), &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusOK)
	rec = ModuleDelete(modID, &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusOK)
	gone, _ := ms.GetModule(modID)
	assert.Equal(t, gone == nil, true)
}

// a developer who is not linked to the organization cannot manage its module
func TestUnlinkedDeveloperCannotManageTheOrgModule(t *testing.T) {
	u := linkDeveloper(chanOrgA, t)
	rec := uploadFor("orgcreate foreign", map[string]string{"forOrg": "1"}, t)
	assert.Equal(t, rec.Code, http.StatusOK)
	var created models.RequestResult[uint]
	assert.Equal(t, json.Unmarshal(rec.Body.Bytes(), &created) == nil, true)

	db := TheTestServer.GetBackend().GetModuleRepository().GetDB()
	assert.Equal(t, db.Model(&models.Developer{}).Where("id = ?", u.ID).Update("org_id", chanOrgB).Error == nil, true)
	login := UserLogsIn(u, GetDefaultUserPassword(), t, TheTestServer.GetRouter())
	rec = ModuleDelete(created.Value, &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusForbidden)
	rec = ModuleSuggest(created.Value, "1.0.0", &login.Value, t, TheTestServer.GetRouter())
	assert.Equal(t, rec.Code, http.StatusForbidden)
}
