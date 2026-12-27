package middleware

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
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
	// InstanceOrgContextKey is set by InternalAuth only when the secret is a dedicated instance's own: its organization
	InstanceOrgContextKey = "instanceOrg"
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

// InstanceOrg is the organization a dedicated instance's secret is registered for, by the secret's SHA-256 in hex;
// "" when it is not registered (repositories.InstanceCredentialRepository.OrgBySecretHash).
type InstanceOrg func(secretHash string) (string, error)

// InternalAuth is for the internal port only: it needs X-Internal-Secret and takes the organization from X-Org-ID
// (none = the General channel). It does not look at a login, so a must-change-password account does not matter here.
// With instance set, a dedicated instance's own secret is taken too, for its organization and the General channel
// only (INSTANCE-MODREPO-SECRET).
func InternalAuth(secret string, instance ...InstanceOrg) gin.HandlerFunc {
	return func(c *gin.Context) {
		// an unset secret must never open the internal routes, whatever header is sent
		if secret == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		got := c.GetHeader("X-Internal-Secret")
		instanceOrg := ""
		if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			if len(instance) == 1 && len(got) >= MinInternalSecretLength {
				sum := sha256.Sum256([]byte(got))
				org, err := instance[0](hex.EncodeToString(sum[:]))
				if err != nil {
					c.AbortWithStatus(http.StatusServiceUnavailable)
					return
				}
				instanceOrg = org
			}
			if instanceOrg == "" {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
		}
		if instanceOrg != "" {
			c.Set(InstanceOrgContextKey, instanceOrg)
		}
		if h := c.GetHeader("X-Org-ID"); h != "" {
			if !utils.IsValidOrgID(h) {
				c.AbortWithStatusJSON(http.StatusBadRequest, utils.ErrWithSimpleMessage("invalid X-Org-ID"))
				return
			}
			if instanceOrg != "" && h != instanceOrg {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Set(OrgContextKey, h)
		}
		c.Set(InternalContextKey, true)
		c.Next()
	}
}
