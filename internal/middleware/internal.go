package middleware

import (
	"crypto/subtle"
	"net/http"
	"os"

	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

const (
	// InternalSecretEnv names the variable that holds the secret the Wizard sends on the internal port
	InternalSecretEnv = "MODREPO_INTERNAL_SECRET"
	// LicenceSecretEnv names the variable that holds the secret only the licence server has, for the purge routes
	LicenceSecretEnv        = "MODREPO_LICENCE_SECRET"
	MinInternalSecretLength = 32
	// OrgContextKey is where InternalAuth leaves the organization (a UUID string) taken from X-Org-ID
	OrgContextKey = "orgId"
	// InternalContextKey is set by InternalAuth only: the call is the Wizard's (it may download premium releases)
	InternalContextKey = "internal"
)

// InternalSecretFromEnv returns the internal secret, or "" when it is unset or too short
func InternalSecretFromEnv() string {
	return secretFromEnv(InternalSecretEnv)
}

// LicenceSecretFromEnv returns the licence server's secret, or "" when it is unset or too short
func LicenceSecretFromEnv() string {
	return secretFromEnv(LicenceSecretEnv)
}

func secretFromEnv(name string) string {
	secret := os.Getenv(name)
	if len(secret) < MinInternalSecretLength {
		return ""
	}
	return secret
}

// InternalAuth is for the internal port only: it needs X-Internal-Secret and takes the organization from X-Org-ID
// (none = the General channel). It does not look at a login, so a must-change-password account does not matter here.
func InternalAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Internal-Secret")), []byte(secret)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if h := c.GetHeader("X-Org-ID"); h != "" {
			if !utils.IsValidOrgID(h) {
				c.AbortWithStatusJSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("invalid X-Org-ID"))
				return
			}
			c.Set(OrgContextKey, h)
		}
		c.Set(InternalContextKey, true)
		c.Next()
	}
}
