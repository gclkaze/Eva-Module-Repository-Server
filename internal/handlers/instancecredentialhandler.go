package handlers

import (
	"encoding/hex"
	"net/http"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

// InstanceCredentialHandler is licence-server's registration of the dedicated instances' secret hashes, on the
// internal port only (INSTANCE-MODREPO-SECRET).
type InstanceCredentialHandler struct {
	repo repositories.InstanceCredentialRepository
}

func NewInstanceCredentialHandler(repo repositories.InstanceCredentialRepository) *InstanceCredentialHandler {
	return &InstanceCredentialHandler{repo: repo}
}

// Put registers or replaces the instance's hash for one organization.
func (h *InstanceCredentialHandler) Put(c *gin.Context) {
	var req struct {
		OrgID        string `json:"orgId"`
		SecretSHA256 string `json:"secretSha256"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "invalid instance credential"))
		return
	}
	id := c.Param("instanceId")
	hash, err := hex.DecodeString(req.SecretSHA256)
	if len(id) > 64 || !utils.IsValidOrgID(req.OrgID) || err != nil || len(hash) != 32 {
		c.JSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("orgId and secretSha256 (64 hex characters) are required"))
		return
	}
	if err := h.repo.Put(models.InstanceCredential{InstanceID: id, OrgID: req.OrgID, SecretHash: hex.EncodeToString(hash)}); err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't register the instance credential"))
		return
	}
	c.Status(http.StatusNoContent)
}

// Delete removes the instance's hash; an absent one is done too.
func (h *InstanceCredentialHandler) Delete(c *gin.Context) {
	if err := h.repo.Delete(c.Param("instanceId")); err != nil {
		c.JSON(http.StatusInternalServerError, utils.Err(err, "couldn't remove the instance credential"))
		return
	}
	c.Status(http.StatusNoContent)
}
