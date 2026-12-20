package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

func updateModule(t *testing.T, modRepo *fakeModuleRepo, tags string) int {
	t.Helper()
	r := testRouterWith(t, modRepo, nil)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range map[string]string{"modId": "1", "title": "Alpha", "repr": "Alpha Module", "description": "d", "tags": tags} {
		w.WriteField(k, v)
	}
	part, _ := w.CreateFormFile("file", "a.eva")
	part.Write([]byte("x = 1"))
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/modules/update", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

// S5: module tags are lowercased and validated like release tags.
func TestModuleUpdateLowercasesTags(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "alpha")}}

	if code := updateModule(t, repo, "Super,Module,SUPER"); code != 200 {
		t.Fatalf("update with valid tags: status %d, want 200", code)
	}
	if len(repo.updated) != 1 {
		t.Fatalf("saved %d times, want 1", len(repo.updated))
	}
	var labels []string
	for _, k := range repo.updated[0].Keywords {
		labels = append(labels, k.Label)
	}
	if len(labels) != 2 || labels[0] != "super" || labels[1] != "module" {
		t.Errorf("stored tags = %v, want [super module] (lowercased, no duplicates)", labels)
	}
}

func TestModuleUpdateRejectsInvalidTags(t *testing.T) {
	repo := &fakeModuleRepo{modules: []models.Module{testModule(1, "alpha")}}

	if code := updateModule(t, repo, "good,not valid!"); code == 200 {
		t.Errorf("update with an invalid tag: status %d, want an error", code)
	}
	if len(repo.updated) != 0 {
		t.Errorf("a module with an invalid tag was saved with tags %v, want it rejected", repo.updated[0].Keywords)
	}
}
