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

// Package handlers contains the controllers of the Repository Server
package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gclkaze/evamodulerepositoryserver/internal/dto"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

type ModuleHandler struct {
	service *services.ModuleService
}

func NewModuleHandler(service *services.ModuleService) *ModuleHandler {
	return &ModuleHandler{service: service}
}

func (h *ModuleHandler) FindByID(c *gin.Context) {
	id := c.Param("id")
	idUint, err := utils.StringToUint(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid ID format"))
		return
	}

	module, err := h.service.FindByID(idUint, channelOf(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't find module"))
		return
	}
	if module == nil {
		c.JSON(http.StatusNotFound, utils.ErrWithSimpleMessage("Module not found"))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(module, "Module information retrieved successfully"))
}

func (h *ModuleHandler) GetModuleInfo(c *gin.Context) {
	name := c.Query("moduleName")

	res, err := utils.IsValidModuleOrModuleVersion(name)
	if !res {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Invalid module or module release name"))
		return
	}

	module, release, err := utils.ParseModuleReleaseVersion(name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't identify the release"))
		return
	}

	if module == "" {
		c.JSON(http.StatusInternalServerError, utils.ErrWithSimpleMessage("Couldn't identify the user's provided typed module name "+name))
		return
	}

	if release == "" {
		var module *dto.ModuleEnrichedDTO
		module, err = h.service.GetModuleInfo(name, channelOf(c))
		if err != nil {
			c.JSON(utils.StatusFor(err), utils.Err(err, "Couldn't find module"))
			return
		}
		c.JSON(http.StatusOK, utils.OkWithMessage(module, "Module information retrieved successfully"))
		return
	}

	releaseDTO, err := h.service.GetModuleReleaseInfo(module, release, channelOf(c))
	if err != nil {
		c.JSON(utils.StatusFor(err), utils.Err(err, "Couldn't find module and release "+name))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(releaseDTO, "Module release information retrieved successfully"))

}

const maxLatestNames = 100

// GetLatestVersions answers GET /api/modules/latest?names=a,b,c with {result, value: {"latest":[...]}, message}.
func (h *ModuleHandler) GetLatestVersions(c *gin.Context) {
	var names []string
	seen := map[string]bool{}
	for _, name := range strings.Split(c.Query("names"), ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("names query parameter is required"))
		return
	}
	if len(names) > maxLatestNames {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("too many names (max 100)"))
		return
	}

	latest, err := h.service.GetLatestVersions(names, channelOf(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't find the latest versions"))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(gin.H{"latest": latest}, "Latest versions retrieved successfully"))
}

func (h *ModuleHandler) Delete(c *gin.Context) {
	id := c.PostForm("id")
	idUint, err := utils.StringToUint(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid ID format"))
		return
	}
	res, err := h.service.Delete(callerOf(c), idUint)
	if err != nil {
		c.JSON(ownerStatus(err), utils.Err(err, "Couldn't delete module"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(res, "Module deleted successfully"))
}

func (h *ModuleHandler) Upload(c *gin.Context) {
	userID := c.GetUint("userId")
	title := c.PostForm("title")
	repr := c.PostForm("repr")
	tags := c.PostForm("tags")
	description := c.PostForm("description")

	// Validate required fields
	if title == "" {
		c.JSON(http.StatusBadRequest, utils.Err(nil, "Title is required"))
		return
	}

	// Handle file upload
	_, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Uploaded file is empty"))
		return
	}

	form, err := c.MultipartForm()
	if err != nil && strings.Contains(err.Error(), "http: request body too large") {
		c.JSON(http.StatusRequestEntityTooLarge, utils.Err(err, "file too large"))
		return
	}
	files, ok := form.File["file"]
	if !ok {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Uploaded file is empty"))
		return
	}

	// Call service to create module
	// forOrg=1: the module belongs to the organization the developer's account is linked to (never an id from the request)
	forOrg := c.PostForm("forOrg") == "1"
	id, err := h.service.CreateModuleTx(userID, title, description, repr, files, tags, forOrg, c)
	if errors.Is(err, services.ErrNoOrgLink) {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage(err.Error()))
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't upload module"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(id, "Module code was uploaded successfully"))
}

func (h *ModuleHandler) Update(c *gin.Context) {
	modID := c.PostForm("modId")
	title := c.PostForm("title")
	repr := c.PostForm("repr")
	tags := c.PostForm("tags")
	description := c.PostForm("description")

	modIDUint, err := utils.StringToUint(modID)
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid Module ID format"))
		return
	}

	if title == "" {
		c.JSON(http.StatusBadRequest, utils.Err(nil, "Title is required"))
		return
	}
	form, err := c.MultipartForm()
	if err != nil && strings.Contains(err.Error(), "http: request body too large") {
		c.JSON(http.StatusRequestEntityTooLarge, utils.Err(err, "file too large"))
		return
	}
	files, ok := form.File["file"]
	if !ok {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Uploaded file is empty"))
		return
	}

	id, err := h.service.UpdateUserModule(callerOf(c), modIDUint, title, description, repr, files, tags, c)
	if err != nil {
		c.JSON(ownerStatus(err), utils.Err(err, "Couldn't update module"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(id, "Module was updated successfully"))
}

func (h *ModuleHandler) SuggestRelease(c *gin.Context) {
	modID := c.PostForm("modId")
	version := c.PostForm("version")
	releaseDescription := c.PostForm("description")
	tags := c.PostForm("tags")
	inheritModuleTags := c.PostForm("inherit_tags")

	modIDUint, err := utils.StringToUint(modID)
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid Module ID format"))
		return
	}

	shouldInheritTags := false
	if inheritModuleTags == "1" {
		shouldInheritTags = true
	}

	id, err := h.service.SuggestUserModuleRelease(callerOf(c), modIDUint, version, releaseDescription, tags, shouldInheritTags, c.PostForm("developerSignature"))
	if code := developerSignatureCode(err); code != "" {
		c.JSON(http.StatusUnprocessableEntity, utils.Err(err, code))
		return
	}
	if errors.Is(err, services.ErrVersionAccepted) {
		c.JSON(http.StatusConflict, utils.Err(err, "Couldn't suggest module release"))
		return
	}
	if err != nil {
		c.JSON(ownerStatus(err), utils.Err(err, "Couldn't suggest module release"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(id, "Module suggested for release successfully"))
}

func (h *ModuleHandler) SearchModulesByTags(c *gin.Context) {
	tagsQuery := c.Query("tags")
	if tagsQuery == "" {
		c.JSON(http.StatusBadRequest, utils.Err(nil, "tags query parameter is required"))
		return
	}

	labels := strings.Split(tagsQuery, ",")
	modules, err := h.service.SearchByKeywords(labels, channelOf(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't find the modules"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(modules, "Module search was complete"))
}

func (h *ModuleHandler) SearchModulesByComponents(c *gin.Context) {
	tagTokens := c.QueryArray("tags")
	nameTokens := c.QueryArray("name")
	descrTokens := c.QueryArray("description")
	qTokens := c.QueryArray("q") // free text: every word must match in the title, a tag or the description

	if err := utils.ValidateNames(qTokens); err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "invalid q provided"))
		return
	}
	if err := utils.ValidateTags(tagTokens); err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "invalid tag list provided"))
		return
	}
	if err := utils.ValidateNames(nameTokens); err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "invalid name list provided"))
		return
	}
	if err := utils.ValidateDescriptions(descrTokens); err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "invalid description list provided"))
		return
	}

	visibility := c.Query("visibility") // "" = every module
	if visibility != "" && !validVisibility(visibility) {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("invalid visibility provided"))
		return
	}

	sort, err := utils.ParseSearchSort(c.Query("sort"))
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "invalid sort provided"))
		return
	}
	page, pageSize, err := utils.ParsePaging(c.Query("page"), c.Query("pageSize"))
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "invalid paging provided"))
		return
	}
	// no criteria at all: every accepted module, paged, newest first unless a sort is given
	noCriteria := len(nameTokens) == 0 && len(descrTokens) == 0 && len(tagTokens) == 0 && len(qTokens) == 0
	if noCriteria && c.Query("sort") == "" {
		sort = utils.SortNewest
	}
	// without q, page, pageSize and sort the answer stays the old bare list of all matches
	paged := noCriteria || len(qTokens) > 0 || c.Query("page") != "" || c.Query("pageSize") != "" || c.Query("sort") != ""
	if !paged {
		page, pageSize = 0, 0
	}

	modules, total, err := h.service.SearchByComponents(nameTokens, descrTokens, tagTokens, qTokens, sort, page, pageSize, visibility, channelOf(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't find the modules"))
		return
	}

	if !paged {
		c.JSON(http.StatusOK, utils.OkWithMessage(modules, "Module search was complete"))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(dto.ModuleSearchPage{Items: modules, Total: total, Page: page, PageSize: pageSize}, "Module search was complete"))
}

func validVisibility(v string) bool {
	return v == models.VisibilityCommunity || v == models.VisibilityPremium
}

// SetVisibility answers POST /api/supervise/visibility/:moduleId (form field visibility), Admin and Maintainer only
func (h *ModuleHandler) SetVisibility(c *gin.Context) {
	id, err := utils.StringToUint(c.Param("moduleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid Module ID format"))
		return
	}
	visibility := c.PostForm("visibility")
	if !validVisibility(visibility) {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("visibility must be community or premium"))
		return
	}
	if err := h.service.SetVisibility(id, visibility); err != nil {
		c.JSON(utils.StatusFor(err), utils.Err(err, "Couldn't set the module visibility"))
		return
	}
	c.JSON(http.StatusOK, utils.OkWithMessage(id, "Module visibility was set"))
}

func (h *ModuleHandler) GetUserModules(c *gin.Context) {
	userID := c.GetUint("userId")

	modules, err := h.service.GetUserModules(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "Couldn't find the modules"))
		return
	}

	c.JSON(http.StatusOK, utils.OkWithMessage(modules, "Module search was complete"))
}
