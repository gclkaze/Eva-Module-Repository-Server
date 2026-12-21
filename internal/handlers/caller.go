package handlers

import (
	"errors"
	"net/http"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
)

// ownerStatus: a caller who is no owner or member of the owner is 403; an organization module meeting code that needs a
// developer's source folder is 501 (not built yet); anything else 500.
func ownerStatus(err error) int {
	switch {
	case errors.Is(err, services.ErrNotOwner):
		return http.StatusForbidden
	case errors.Is(err, services.ErrOrgModuleNoSource):
		return http.StatusNotImplemented
	}
	return http.StatusInternalServerError
}

// channelOf is the channel of a read call: "" is General, an organization id is the Org channel. Only the internal
// engine's middleware sets the organization, so the public port is always General.
func channelOf(c *gin.Context) string {
	return c.GetString(middleware.OrgContextKey)
}

// callerOf is who asks: the login's developer id, and on the internal port the organization and role the Wizard sent.
// The public port sets no organization (only the internal engine's middleware does), so it never matches one.
func callerOf(c *gin.Context) services.Caller {
	return services.Caller{
		UserID:  c.GetUint("userId"),
		OrgID:   channelOf(c),
		OrgRole: c.GetString(middleware.OrgRoleContextKey),
	}
}
