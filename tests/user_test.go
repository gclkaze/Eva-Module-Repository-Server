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
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/golang-jwt/jwt/v5"
	"github.com/magiconair/properties/assert"
)

// createTestUser adds a user through the user service: self-registration is closed
func createTestUser(t *testing.T, email string, pwd string, handle string) *models.UserAccount {
	_, err := TheTestServer.GetBackend().GetUserService().CreateUser(handle, t.Name(), t.Name(), email, pwd, true)
	assert.Equal(t, err == nil, true)
	u, err := TheTestServer.GetBackend().GetUserService().FindByEmail(email)
	assert.Equal(t, err == nil, true)
	assert.Equal(t, u != nil, true)
	return u
}

// registration is closed
func TestRegistrationIsClosed(t *testing.T) {
	body := models.LoginRequest{
		Email:     "newuser+" + t.Name() + "@example.com",
		Password:  "testpass",
		Handle:    "hnnn",
		FirstName: "Fn",
		LastName:  "Ln",
	}
	w := UserRegister(&body, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusForbidden)
	u, _ := TheTestServer.GetBackend().GetUserService().FindByEmail(body.Email)
	assert.Equal(t, u == nil, true)
}

// login tests
func TestUserLoginNoPayload(t *testing.T) {
	w := UserLoginRaw("", "", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusBadRequest)
	var rr models.ErrorResult
	if err := json.Unmarshal(w.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Details == "No password provided", true)
}

func TestUserLoginNoPassword(t *testing.T) {
	w := UserLoginRaw("gclkaze@gmail.com", "", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusBadRequest)
	var rr models.ErrorResult
	if err := json.Unmarshal(w.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Details == "No password provided", true)
}

func TestLoginIncorrectPassword(t *testing.T) {
	w := UserLoginRaw("gclkaze@gmail.com", "wrongpassword1", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

func TestUnknownUserAttemptsToLogin(t *testing.T) {
	w := UserLoginRaw("unknown+"+t.Name()+"@example.com", "nopassword123", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

// refresh
func TestUserRefreshNoPayload(t *testing.T) {
	w := UserRefresh("", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

func TestUserRefreshInvalidRefreshToken(t *testing.T) {
	w := UserRefresh("this-is-not-a-token", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

func TestUserRefreshEmptyRefreshToken(t *testing.T) {
	w := UserRefresh("", t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

func TestUserRefreshSuccessfull(t *testing.T) {
	// login to get refresh token
	lr := UserLogin(t)
	if lr == nil || lr.Value.RefreshToken == "" {
		t.Fatalf("couldn't login to obtain refresh token")
	}

	w := UserRefresh(lr.Value.RefreshToken, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusOK)
}

func TestUnknownUserAttemptsToRefreshToken(t *testing.T) {
	// craft a refresh token for non-existent user id
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": 999999, "type": "refresh"})
	signed, _ := token.SignedString([]byte(TheTestServer.GetBackend().GetJWTSecret()))

	w := UserRefresh(signed, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusUnauthorized)
}

func TestUserLoginEmailNotCorrectlyFormed(t *testing.T) {
	body := models.LoginRequest{
		Email:    "new*!user+" + t.Name() + "@ex?amp.le.com.au",
		Password: "testpass",
	}
	w := UserLoginRaw(body.Email, body.Password, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusBadRequest)
	var rr models.ErrorResult
	if err := json.Unmarshal(w.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Details == "Invalid email form", true)
}

func TestUserLoginEmptyEmail(t *testing.T) {
	body := models.LoginRequest{
		Email:    "   ",
		Password: "testpass",
	}
	w := UserLoginRaw(body.Email, body.Password, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusBadRequest)
	var rr models.ErrorResult
	if err := json.Unmarshal(w.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Details == "No email provided", true)
}

func TestUserLoginEmptyPassword(t *testing.T) {
	body := models.LoginRequest{
		Email:    "user@example.com",
		Password: " ",
	}
	w := UserLoginRaw(body.Email, body.Password, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusBadRequest)
	var rr models.ErrorResult
	if err := json.Unmarshal(w.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Details == "No password provided", true)
}

func TestBanUserWithConsecutiveLogin(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)

	email := t.Name() + "@example.com"
	pwd := "thisisapass123"
	name := t.Name()
	u := createTestUser(t, email, pwd, strings.ToLower(name)[:len(name)/2])

	//admin bans user
	wBan := AdminBansUser(&adminLogin.Value, u.ID, t)
	var banResult models.RequestResult[models.EmptyRequestResult]
	if err := json.Unmarshal(wBan.Body.Bytes(), &banResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, banResult.Message == "User was banned successfully", true)

	//user logs in again -> Invalid credentials
	wFail := UserLoginRaw(email, pwd, t, TheTestServer.GetRouter())
	assert.Equal(t, wFail.Code, http.StatusUnauthorized)
	var rr models.ErrorResult
	if err := json.Unmarshal(wFail.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Error == "Invalid credentials", true)
}

func TestUnbanUserWithLogin(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)

	email := t.Name() + "@example.com"
	pwd := "thisisapass123"
	u := createTestUser(t, email, pwd, strings.ToLower(t.Name()))

	//admin bans user
	wBan := AdminBansUser(&adminLogin.Value, u.ID, t)
	var banResult models.RequestResult[models.EmptyRequestResult]
	if err := json.Unmarshal(wBan.Body.Bytes(), &banResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, banResult.Message == "User was banned successfully", true)

	//user logs in -> Invalid credentials
	wFail := UserLoginRaw(email, pwd, t, TheTestServer.GetRouter())
	assert.Equal(t, wFail.Code, http.StatusUnauthorized)
	var rr models.ErrorResult
	if err := json.Unmarshal(wFail.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Error == "Invalid credentials", true)

	//admin unbans user
	wUnBan := AdminUnBansUser(&adminLogin.Value, u.ID, t)
	var unbanResult models.RequestResult[models.EmptyRequestResult]
	if err := json.Unmarshal(wUnBan.Body.Bytes(), &unbanResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, unbanResult.Message == "User was unbanned successfully", true)

	wSuccess := UserLoginRaw(email, pwd, t, TheTestServer.GetRouter())
	//user logs in again -> Status OK
	assert.Equal(t, wSuccess.Code, http.StatusOK)
	var rrOK models.RequestResult[models.LoginResponse]
	if err := json.Unmarshal(wSuccess.Body.Bytes(), &rrOK); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, (rrOK.Value.AccessToken != "" && rrOK.Value.RefreshToken != ""), true)
}

func TestUserRefreshBannedUser(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)

	email := t.Name() + "@example.com"
	pwd := "thisisapass123"
	u := createTestUser(t, email, pwd, strings.ToLower(t.Name()))

	w := UserLoginRaw(email, pwd, t, TheTestServer.GetRouter())
	assert.Equal(t, w.Code, http.StatusOK)
	var initialTokens models.RequestResult[models.LoginResponse]
	if err := json.Unmarshal(w.Body.Bytes(), &initialTokens); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}

	//admin bans user
	wBan := AdminBansUser(&adminLogin.Value, u.ID, t)
	var banResult models.RequestResult[models.EmptyRequestResult]
	if err := json.Unmarshal(wBan.Body.Bytes(), &banResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, banResult.Message == "User was banned successfully", true)

	//user refreshes -> Invalid credentials
	wFail := UserRefresh(initialTokens.Value.RefreshToken, t, TheTestServer.GetRouter())
	assert.Equal(t, wFail.Code, http.StatusUnauthorized)
	var rr models.ErrorResult
	if err := json.Unmarshal(wFail.Body.Bytes(), &rr); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, rr.Error == "Invalid credentials", true)

	//admin unbans user
	wUnBan := AdminUnBansUser(&adminLogin.Value, u.ID, t)
	var unbanResult models.RequestResult[models.EmptyRequestResult]
	if err := json.Unmarshal(wUnBan.Body.Bytes(), &unbanResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, unbanResult.Message == "User was unbanned successfully", true)

	//user refreshes again in an attempt to get tokens -> OK!
	wSuccess := UserRefresh(initialTokens.Value.RefreshToken, t, TheTestServer.GetRouter())

	assert.Equal(t, wSuccess.Code, http.StatusOK)
	var rrOK models.RequestResult[models.LoginResponse]
	if err := json.Unmarshal(wSuccess.Body.Bytes(), &rrOK); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, (rrOK.Value.AccessToken != "" && rrOK.Value.RefreshToken != ""), true)
}

// admin bans user that does not exist
func TestAdminBansUserThatDoesNotExist(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)
	u, _ := TheTestServer.GetBackend().GetUserService().GetFirstWithRole(models.Admin.String())
	//admin bans user
	unknownUserID := utils.GetRandomUintRange(100, 10000)
	wBan := AdminBansUser(&adminLogin.Value, unknownUserID, t)
	var banResult models.ErrorResult
	if err := json.Unmarshal(wBan.Body.Bytes(), &banResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, banResult.Details == fmt.Sprintf("unknown user with id %d", unknownUserID), true)
	assert.Equal(t, banResult.Error == fmt.Sprintf("Admin User with id %d couldn't ban user %d", u.ID, unknownUserID), true)
}

// admin unbans user that does not exist
func TestAdminUnBansUserThatDoesNotExist(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)
	u, _ := TheTestServer.GetBackend().GetUserService().GetFirstWithRole(models.Admin.String())
	//admin bans user
	unknownUserID := utils.GetRandomUintRange(100, 10000)
	wBan := AdminUnBansUser(&adminLogin.Value, unknownUserID, t)
	var unbanResult models.ErrorResult
	if err := json.Unmarshal(wBan.Body.Bytes(), &unbanResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, unbanResult.Details == fmt.Sprintf("unknown user with id %d", unknownUserID), true)
	assert.Equal(t, unbanResult.Error == fmt.Sprintf("Admin User with id %d couldn't unban user %d", u.ID, unknownUserID), true)
}

func TestAdminBansHimself(t *testing.T) {
	//login as admin
	adminLogin := AdminLogin(t)
	u, _ := TheTestServer.GetBackend().GetUserService().GetFirstWithRole(models.Admin.String())
	//admin attempts to ban himself
	wBan := AdminBansUser(&adminLogin.Value, u.ID, t)
	var banResult models.ErrorResult
	if err := json.Unmarshal(wBan.Body.Bytes(), &banResult); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	assert.Equal(t, banResult.Error == "Admin User cannot ban himself", true)
}
