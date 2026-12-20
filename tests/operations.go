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
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties/assert"
)

func UserLogsIn(u *models.UserAccount, pass string, t *testing.T, r *gin.Engine) *models.RequestResult[models.LoginResponse] {
	assert.Equal(t, pass != "", true)
	body := map[string]interface{}{
		"email":    u.Email,
		"password": pass,
	}

	jsonBody, _ := json.Marshal(body)

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.AuthGroup, routes.LoginEndpoint), bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	s := w.Body.String()
	fmt.Printf("%s", s)

	var resp models.RequestResult[models.LoginResponse]
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Equal(t, err == nil, true)
	return &resp
}

func UserBansUser(access *models.LoginResponse, userID uint, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {
	fields := make(map[string]string)
	fields["userId"] = utils.UintToString(userID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s/%d", routes.APIGroup, routes.SuperviseGroup, routes.SuperviseBanUserEndpoint, userID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func UserUnBansUser(access *models.LoginResponse, userID uint, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {
	fields := make(map[string]string)
	fields["userId"] = utils.UintToString(userID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s/%d", routes.APIGroup, routes.SuperviseGroup, routes.SuperviseUnbanUserEndpoint, userID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// UserRegister sends a registration request to the test router and returns the recorder
func UserRegister(body *models.LoginRequest, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {
	var buf *bytes.Buffer
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewBuffer(b)
	} else {
		buf = bytes.NewBuffer(nil)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.AuthGroup, routes.RegisterEndpoint), buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// UserRefresh sends a refresh token request and returns the recorder
func UserRefresh(refreshToken string, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {
	body := map[string]string{"refreshToken": refreshToken}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.AuthGroup, routes.RefreshEndpoint), bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// UserLoginRaw sends a login request with email/password and returns the recorder
func UserLoginRaw(email, password string, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {
	body := map[string]string{"email": email, "password": password}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.AuthGroup, routes.LoginEndpoint), bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleCreate(title string, repr string, tags string, description string, filePath string,
	access *models.RequestResult[models.LoginResponse], t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["title"] = title
	fields["repr"] = repr
	fields["tags"] = tags
	fields["description"] = description

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	file, err := os.Open(filePath)
	if err != nil {
		assert.Equal(t, false, true)
	}
	defer file.Close()

	part, err := writer.CreateFormFile("file", file.Name())
	if err != nil {
		assert.Equal(t, false, true)
	}

	if _, err := io.Copy(part, file); err != nil {
		assert.Equal(t, false, true)
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleUploadEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).Value.AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleCreateMultipleFiles(title string, repr string, tags string, description string, filePaths []string,
	access *models.RequestResult[models.LoginResponse], t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["title"] = title
	fields["repr"] = repr
	fields["tags"] = tags
	fields["description"] = description

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	for i := range filePaths {
		file, err := os.Open(filePaths[i])
		if err != nil {
			assert.Equal(t, false, true)
		}
		defer file.Close()

		part, err := writer.CreateFormFile("file", file.Name())
		if err != nil {
			assert.Equal(t, false, true)
		}

		if _, err := io.Copy(part, file); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleUploadEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).Value.AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleCreateNoFile(title string, repr string, tags string, description string,
	access *models.RequestResult[models.LoginResponse], t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["title"] = title
	fields["repr"] = repr
	fields["tags"] = tags
	fields["description"] = description

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleUploadEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).Value.AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleSuggest(modID uint, version string,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["modId"] = utils.UintToString(modID)
	fields["version"] = version

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleSuggestEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleUpdate(modID uint, title string, repr string, tags string, description string, filePath string,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	fields := map[string]string{
		"modId":       utils.UintToString(modID),
		"title":       title,
		"repr":        repr,
		"tags":        tags,
		"description": description,
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("module update form: %v", err)
		}
	}

	file, err := os.Open(filePath)
	if err != nil {
		t.Fatalf("module update file: %v", err)
	}
	defer file.Close()
	part, err := writer.CreateFormFile("file", file.Name())
	if err != nil {
		t.Fatalf("module update file part: %v", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		t.Fatalf("module update file copy: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("module update form close: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleUpdateEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleDelete(modID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["id"] = utils.UintToString(modID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s", routes.APIGroup, routes.ModulesGroup, routes.ModuleDeleteEndpoint), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleCancelSuggestion(modID uint, releaseID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["id"] = utils.UintToString(modID)
	fields["releaseId"] = utils.UintToString(releaseID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s/%d%s/%d", routes.APIGroup, routes.ReleasesGroup, modID, routes.ReleaseCancelEndpoint, releaseID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func ModuleSuggestedReleaseDelete(modID uint, releaseID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["id"] = utils.UintToString(modID)
	fields["releaseId"] = utils.UintToString(releaseID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s/%d%s/%d", routes.APIGroup, routes.ReleasesGroup, modID, routes.ReleaseDeleteEndpoint, releaseID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleReleaseAccept(releaseID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["releaseId"] = utils.UintToString(releaseID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s/%d", routes.APIGroup, routes.SuperviseGroup, routes.SuperviseAcceptReleaseEndpoint, releaseID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleReleaseReject(releaseID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["releaseId"] = utils.UintToString(releaseID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s/%d", routes.APIGroup, routes.SuperviseGroup, routes.SuperviseRejectReleaseEndpoint, releaseID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func ModuleReleaseCancel(releaseID uint,
	access *models.LoginResponse, t *testing.T, r *gin.Engine) *httptest.ResponseRecorder {

	fields := make(map[string]string)
	fields["releaseId"] = utils.UintToString(releaseID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add form fields
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			assert.Equal(t, false, true)
		}
	}

	if err := writer.Close(); err != nil {
		assert.Equal(t, false, true)
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s%s%s/%d", routes.APIGroup, routes.SuperviseGroup, routes.SuperviseCancelReleaseEndpoint, releaseID), body)
	req.Header.Set("Authorization", "Bearer "+(*access).AccessToken)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
