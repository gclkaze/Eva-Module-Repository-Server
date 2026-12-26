package middleware

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
)

// InstanceGatewayURLEnv names the variable with the URL of licence-server's instance gateway
const InstanceGatewayURLEnv = "MODREPO_INSTANCE_GATEWAY_URL"

// InstanceApprover guards the release decisions, after InternalAuth and OrgCaller. The shared Wizard's role and user
// are its own word. A dedicated instance's are not: its call needs the approver's login token (X-User-Token), which
// licence-server's instance gateway checks, with the instance's secret; the role is the one the gateway answers with,
// from org-service. Without the gateway's URL an instance decides nothing.
func InstanceApprover() gin.HandlerFunc {
	gateway := strings.TrimRight(os.Getenv(InstanceGatewayURLEnv), "/")
	client := &http.Client{
		Timeout: 10 * time.Second,
		// a redirect must not carry the secret or the token elsewhere
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(c *gin.Context) {
		org := c.GetString(InstanceOrgContextKey)
		if org == "" {
			c.Next()
			return
		}
		user, token := c.GetHeader("X-User-ID"), c.GetHeader("X-User-Token")
		if user == "" || token == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, utils.ErrWithSimpleMessage("the approver's login token is required"))
			return
		}
		unavailable := func(why any) {
			log.Printf("instance approval: cannot verify the approver: %v", why)
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, utils.ErrWithSimpleMessage("the approver cannot be verified"))
		}
		if gateway == "" {
			unavailable(InstanceGatewayURLEnv + " is not set")
			return
		}
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet,
			gateway+"/internal/orgs/"+url.PathEscape(org)+"/approvers/"+url.PathEscape(user), nil)
		if err != nil {
			unavailable(err)
			return
		}
		req.Header.Set("X-Internal-Secret", c.GetHeader("X-Internal-Secret"))
		req.Header.Set("X-User-Token", token)
		resp, err := client.Do(req)
		if err != nil {
			unavailable(err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
			c.AbortWithStatusJSON(http.StatusForbidden, utils.ErrWithSimpleMessage("not the organization's owner or admin"))
			return
		}
		var member struct {
			Role string `json:"role"`
		}
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&member) != nil ||
			(member.Role != "owner" && member.Role != "admin") {
			unavailable(resp.Status)
			return
		}
		c.Set(OrgContextKey, org)
		c.Set(OrgRoleContextKey, member.Role)
		c.Set(OrgUserContextKey, user)
		c.Next()
	}
}
