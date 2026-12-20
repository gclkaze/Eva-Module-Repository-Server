package tests

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/tests/testmodels"
)

// createAcceptedModule uploads a module with exactly these texts and gets its release 1.0.0 accepted.
func createAcceptedModule(t *testing.T, title, repr, tags, description string) uint {
	t.Helper()
	admin := AdminLogin(t)
	theFile := "assignvalue.eva"
	modID, owner := testModuleCreation(&testmodels.ModuleRequest{Title: title, Repr: repr, Tags: tags, Description: description,
		TheFile: theFile, FilePath: path.Join(TestResourcesFolder, theFile)}, t)
	_, suggested := ModuleSuggestedBySimpleUserGetAllInfoWithSpecificVersion(modID, owner, "1.0.0", t)
	if rec := ModuleReleaseAccept(suggested.Value, &admin.Value, t, TheTestServer.GetRouter()); rec.Code != http.StatusOK {
		t.Fatalf("accepting the release of %q answered %d", title, rec.Code)
	}
	return modID
}

// A free-text q needs every word somewhere in the module; title hits rank above tag hits, above description hits.
func TestSearchFreeTextRanksTitleThenTagsThenDescription(t *testing.T) {
	inDescription := createAcceptedModule(t, "Other Library", "zqq desc lib", "misc", "works for zqfrontend and zqtesting projects")
	inTags := createAcceptedModule(t, "Plain Helper", "zqq tag helper", "zqfrontend,zqtesting", "helper")
	inTitle := createAcceptedModule(t, "Zqfrontend Zqtesting Kit", "zqq title kit", "other", "a kit")
	oneWord := createAcceptedModule(t, "Zqfrontend Only", "zqq one only", "misc2", "x")

	body := getSearch(t, "q="+url.QueryEscape("zqfrontend zqtesting")).Body.Bytes()
	var res models.RequestResult[searchPage]
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("a search with q must answer {items,total,page,pageSize}, got: %s", string(body))
	}
	if countID(res.Value.Items, oneWord) != 0 {
		t.Errorf("a module with only one of the two words must not be returned")
	}
	if res.Value.Total != 3 || len(res.Value.Items) != 3 {
		t.Fatalf("total=%d items=%d, want the 3 modules that have both words", res.Value.Total, len(res.Value.Items))
	}
	want := []uint{inTitle, inTags, inDescription}
	for i, id := range want {
		if res.Value.Items[i].ID != id {
			t.Errorf("rank %d is module %d, want %d (order must be title match, tag match, description match)", i+1, res.Value.Items[i].ID, id)
		}
	}
}
