package handlers

// Q8-13: a developer registers the public key releases are signed with; a platform admin replaces it.

import (
	"errors"
	"net/http"

	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

type developerKeyRequest struct {
	PublicKey string `json:"publicKey" binding:"required"`
}

// RegisterDeveloperKey stores the logged-in developer's first key.
func (h *AuthHandler) RegisterDeveloperKey(c *gin.Context) {
	setDeveloperKey(c, h.userService, c.GetUint("userId"), false)
}

// SetDeveloperKey (supervise, admin) replaces the key of the developer of account :userId.
func (u *SuperviseHandler) SetDeveloperKey(c *gin.Context) {
	userID, err := utils.StringToUint(c.Param("userId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid User ID format"))
		return
	}
	setDeveloperKey(c, u.service, userID, true)
}

func setDeveloperKey(c *gin.Context, users *services.UserService, userID uint, replace bool) {
	var req developerKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, utils.Err(err, "Invalid payload"))
		return
	}
	err := users.SetDeveloperKey(userID, req.PublicKey, replace)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, utils.SimpleOkMessage("Developer key was saved"))
	case errors.Is(err, services.ErrDeveloperKeyInvalid):
		c.JSON(http.StatusBadRequest, utils.Err(err, "developer_key_invalid"))
	case errors.Is(err, services.ErrDeveloperKeyExists):
		c.JSON(http.StatusConflict, utils.Err(err, "developer_key_exists"))
	default:
		c.JSON(utils.StatusFor(err), utils.Err(err, "Couldn't save the developer key"))
	}
}
