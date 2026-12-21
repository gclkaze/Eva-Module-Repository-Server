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

package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

type SuperviseHandler struct {
	service *services.UserService
}

func NewSuperviseHandler(service *services.UserService) *SuperviseHandler {
	return &SuperviseHandler{service: service}
}

// CreateDeveloper adds a developer account with a temporary password; the developer must change it on first login
func (u *SuperviseHandler) CreateDeveloper(c *gin.Context) {
	var req models.CreateDeveloperRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid payload"))
		return
	}
	email := strings.TrimSpace(req.Email)
	handle := strings.TrimSpace(req.Handle)
	firstName := strings.TrimSpace(req.FirstName)
	lastName := strings.TrimSpace(req.LastName)

	switch {
	case !utils.IsValidEmail(email):
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid email provided"))
		return
	case !utils.IsValidHandle(handle):
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid handle provided"))
		return
	case !utils.IsValidName(firstName):
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid first name provided"))
		return
	case !utils.IsValidName(lastName):
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid last name provided"))
		return
	}
	if req.OrgID != "" && !utils.IsValidOrgID(req.OrgID) {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid orgId provided"))
		return
	}
	if err := utils.ValidatePassword(req.TemporaryPassword, email); err != nil {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage(err.Error()))
		return
	}

	if _, err := u.service.CreateUserWithTemporaryPassword(handle, firstName, lastName, email, req.TemporaryPassword, req.OrgID); err != nil {
		c.JSON(http.StatusConflict, utils.ErrWithSimpleMessage("Couldn't create the developer, "+err.Error()))
		return
	}
	c.JSON(http.StatusCreated, utils.SimpleOkMessage("Developer account was created, the password must be changed on first login"))
}

func (u *SuperviseHandler) GetUser(c *gin.Context) {
	email := c.Param("email")

	email = strings.TrimSpace(email)
	if email == "" {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Empty User Email Provided"))
		return
	}
	if !utils.IsValidEmail(email) {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("Invalid User Email Provided"))
		return
	}
	acc, err := u.service.FindByEmail(email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't find user account by email"))
		return
	}

	if acc == nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, fmt.Sprintf("couldn't find user account by email %s", email)))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(dto.NewSimpleUserAccountDTO(acc), "User was found successfully"))
}

func (u *SuperviseHandler) GetUsers(c *gin.Context) {
	devs, err := u.service.GetDeveloperRepository().Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't find users"))
		return
	}

	var devsDTO []dto.DeveloperDTO
	for i := range devs {
		devsDTO = append(devsDTO, *dto.NewDeveloperDTO(&devs[i]))
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(devsDTO, "User retrieved"))
}

func (u *SuperviseHandler) BanUser(c *gin.Context) {
	initiator := c.GetUint("userId")
	userID := c.Param("userId")
	userIDUint, err := utils.StringToUint(userID)

	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid User ID format"))
		return
	}

	if initiator == userIDUint {
		c.JSON(http.StatusInternalServerError, utils.ErrWithSimpleMessage("Admin User cannot ban himself"))
		return
	}
	err = u.service.BanUser(userIDUint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, fmt.Sprintf("Admin User with id %d couldn't ban user %d", initiator, userIDUint)))
		return
	}
	c.JSON(http.StatusOK, utils.SimpleOkMessage("User was banned successfully"))
}

func (u *SuperviseHandler) UnbanUser(c *gin.Context) {
	initiator := c.GetUint("userId")
	userID := c.Param("userId")
	userIDUint, err := utils.StringToUint(userID)

	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid User ID format"))
		return
	}

	err = u.service.UnbanUser(userIDUint)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, fmt.Sprintf("Admin User with id %d couldn't unban user %d", initiator, userIDUint)))
		return
	}
	c.JSON(http.StatusOK, utils.SimpleOkMessage("User was unbanned successfully"))
}
