package routes_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"golang.org/x/crypto/bcrypt"
)

const developerEmail = "dev.person@example.com"
const temporaryPassword = "a-temporary-password"
const newPassword = "a-brand-new-password"

// literal paths and bodies: these tests must also compile on the commit before the routes existed
const createDeveloperPath = routes.APIGroup + "/supervise/create/developer"
const changePasswordPath = routes.APIGroup + "/auth/change-password"

func changeBody(current string, next string) map[string]string {
	return map[string]string{"currentPassword": current, "newPassword": next}
}

func (e *env) addAdmin(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte(userPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.accounts.Create(&models.UserAccount{Email: "admin.person@example.com", Password: string(hash), RoleID: 3, UserRole: models.UserRole{Name: models.Admin.String()}}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) postWithToken(path string, token string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, path, bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w
}

func (e *env) createDeveloper(token string, email string, handle string) *httptest.ResponseRecorder {
	return e.postWithToken(createDeveloperPath, token, map[string]string{
		"email": email, "handle": handle, "firstName": "Dev", "lastName": "Person", "temporaryPassword": temporaryPassword,
	})
}

func TestAdminCreatedDeveloperMustChangePassword(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addAdmin(t)
	_, admin := e.login(t, "admin.person@example.com", userPassword)

	if w := e.createDeveloper(admin.AccessToken, developerEmail, "devperson"); w.Code != http.StatusCreated {
		t.Fatalf("admin creates a developer: want 201, got %d", w.Code)
	}
	if e.accounts.byEmail[developerEmail] == nil {
		t.Fatalf("after the create call: want the developer account in the store, got none")
	}

	w, dev := e.login(t, developerEmail, temporaryPassword)
	if w.Code != http.StatusOK {
		t.Fatalf("login with the temporary password: want 200, got %d", w.Code)
	}

	// until the password is changed every other route answers 403
	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+"/protected", nil)
	req.Header.Set("Authorization", "Bearer "+dev.AccessToken)
	wp := httptest.NewRecorder()
	e.r.ServeHTTP(wp, req)
	if wp.Code != http.StatusForbidden {
		t.Fatalf("first protected call before the change: want 403, got %d", wp.Code)
	}
	var er models.ErrorResult
	_ = json.Unmarshal(wp.Body.Bytes(), &er)
	if er.Error != "password change required" {
		t.Errorf("403 error: want \"password change required\", got %q", er.Error)
	}

	wc := e.postWithToken(changePasswordPath, dev.AccessToken, changeBody(temporaryPassword, newPassword))
	if wc.Code != http.StatusOK {
		t.Fatalf("change-password: want 200, got %d", wc.Code)
	}
	if got := e.getProtected(dev.AccessToken); got != http.StatusOK {
		t.Errorf("protected call after the change: want 200, got %d", got)
	}
	if w, _ := e.login(t, developerEmail, newPassword); w.Code != http.StatusOK {
		t.Errorf("login with the new password: want 200, got %d", w.Code)
	}
	if w, _ := e.login(t, developerEmail, temporaryPassword); w.Code != http.StatusUnauthorized {
		t.Errorf("login with the temporary password after the change: want 401, got %d", w.Code)
	}
}

// an account seeded straight into the store as must-change (no create route involved)
func TestMustChangeAccountIsRefusedOnProtectedRoutes(t *testing.T) {
	e := newEnv(t, map[string]string{})
	hash, err := bcrypt.GenerateFromPassword([]byte(userPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	account := &models.UserAccount{Email: userEmail, Password: string(hash), RoleID: 1, UserRole: models.UserRole{Name: models.User.String()}}
	markMustChangePassword(account)
	if err := e.accounts.Create(account); err != nil {
		t.Fatal(err)
	}

	w, tokens := e.login(t, userEmail, userPassword)
	if w.Code != http.StatusOK {
		t.Fatalf("login: want 200, got %d", w.Code)
	}
	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+"/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	wp := httptest.NewRecorder()
	e.r.ServeHTTP(wp, req)
	if wp.Code != http.StatusForbidden {
		t.Fatalf("protected call by a must-change account: want 403, got %d", wp.Code)
	}
	var er models.ErrorResult
	_ = json.Unmarshal(wp.Body.Bytes(), &er)
	if er.Error != "password change required" {
		t.Errorf("403 error: want \"password change required\", got %q", er.Error)
	}
}

func TestChangePasswordNeedsTheCurrentPassword(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addAdmin(t)
	_, admin := e.login(t, "admin.person@example.com", userPassword)
	e.createDeveloper(admin.AccessToken, developerEmail, "devperson")
	_, dev := e.login(t, developerEmail, temporaryPassword)

	wc := e.postWithToken(changePasswordPath, dev.AccessToken, changeBody("not-the-password-1", newPassword))
	if wc.Code != http.StatusBadRequest {
		t.Errorf("change-password with a wrong current password: want 400, got %d", wc.Code)
	}
	if got := e.getProtected(dev.AccessToken); got != http.StatusForbidden {
		t.Errorf("protected call after a failed change: want 403, got %d", got)
	}
}

func TestOnlyAnAdminCreatesDevelopersAndHandlesAreUnique(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addUser(t)
	e.addAdmin(t)
	_, user := e.login(t, userEmail, userPassword)
	if w := e.createDeveloper(user.AccessToken, developerEmail, "devperson"); w.Code != http.StatusUnauthorized {
		t.Errorf("a plain user creates a developer: want 401, got %d", w.Code)
	}

	_, admin := e.login(t, "admin.person@example.com", userPassword)
	if w := e.createDeveloper(admin.AccessToken, developerEmail, "devperson"); w.Code != http.StatusCreated {
		t.Fatalf("admin creates a developer: want 201, got %d", w.Code)
	}
	if w := e.createDeveloper(admin.AccessToken, "other.person@example.com", "devperson"); w.Code != http.StatusConflict {
		t.Errorf("second developer with the same handle: want 409, got %d", w.Code)
	}
}
