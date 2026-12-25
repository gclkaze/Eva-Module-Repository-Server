package handlers

import (
	"errors"
	"net/http"

	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

// PurgeHandler serves the purge routes of BL-391 (docs/data-lifecycle.md section 2) on the internal port only.
type PurgeHandler struct {
	service *services.ModuleService
	// Instances: a purged organization's instance credentials go with it (nil in some tests)
	Instances repositories.InstanceCredentialRepository
}

func NewPurgeHandler(service *services.ModuleService) *PurgeHandler {
	return &PurgeHandler{service: service}
}

type purgeRequest struct {
	PurgeID string `json:"purgeId"`
	Owner   struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"owner"`
}

// Prepare answers what a purge would remove and writes nothing. The server has no run to wait for, so it is always ready.
func (h *PurgeHandler) Prepare(c *gin.Context) {
	if counts, ok := h.purge(c, false); ok {
		c.JSON(http.StatusOK, gin.H{"ready": true, "counts": counts, "blockers": []gin.H{}})
	}
}

// Delete removes the owner's data; calling it again is harmless (zero counts). It never answers 409: nothing blocks it.
func (h *PurgeHandler) Delete(c *gin.Context) {
	if counts, ok := h.purge(c, true); ok {
		c.JSON(http.StatusOK, gin.H{"done": true, "counts": counts})
	}
}

// purge answers the request itself when it is invalid (400) or fails (500). An org is purged; a team or a user owns
// nothing here (a module belongs to a developer or an organization), so they are done with zero counts.
func (h *PurgeHandler) purge(c *gin.Context, remove bool) (map[string]int64, bool) {
	var req purgeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "invalid purge request"))
		return nil, false
	}
	if req.PurgeID == "" || req.Owner.ID == "" {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("purgeId and owner.id are required"))
		return nil, false
	}
	switch req.Owner.Type {
	case "org":
		if !utils.IsValidOrgID(req.Owner.ID) {
			c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("invalid owner.id"))
			return nil, false
		}
		if remove && h.Instances != nil {
			if err := h.Instances.DeleteByOrg(req.Owner.ID); err != nil {
				c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't purge the organization"))
				return nil, false
			}
		}
		counts, err := h.service.PurgeOrg(req.Owner.ID, remove)
		if err != nil {
			c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't purge the organization"))
			return nil, false
		}
		return counts, true
	case "team", "user":
		return map[string]int64{services.PurgeModules: 0, services.PurgeReleases: 0, services.PurgePendingReleases: 0, services.PurgeOwners: 0}, true
	}
	c.JSON(http.StatusBadRequest, utils.Err(errors.New("unknown owner type"), "owner.type must be org, team or user"))
	return nil, false
}
