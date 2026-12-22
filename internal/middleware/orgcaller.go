package middleware

import (
	"net/http"

	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

const (
	// OrgRoleContextKey and OrgUserContextKey are where OrgCaller leaves the Wizard's X-Org-Role and X-User-ID
	OrgRoleContextKey = "orgRole"
	OrgUserContextKey = "orgUserId"
)

// OrgCaller is for the internal port only, after InternalAuth: the server keeps no member list, so it trusts the role
// and the user the Wizard sends with a valid internal secret. A role other than owner, admin or member (or none) is refused.
func OrgCaller() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch role := c.GetHeader("X-Org-Role"); role {
		case "", "owner", "admin", "member":
			c.Set(OrgRoleContextKey, role)
		default:
			c.AbortWithStatusJSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("invalid X-Org-Role"))
			return
		}
		c.Set(OrgUserContextKey, c.GetHeader("X-User-ID"))
		c.Next()
	}
}
