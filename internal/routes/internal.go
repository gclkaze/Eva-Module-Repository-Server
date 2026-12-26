package routes

import (
	"log"
	"net"
	"strconv"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gin-gonic/gin"
)

// InternalPort is the public port + 1000 (the platform pattern); the compose and k8s files must not publish it
func InternalPort(publicPort string) (string, error) {
	host, port, err := net.SplitHostPort(publicPort)
	if err != nil {
		return "", err
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(n+1000)), nil
}

// NewInternalEngine is the engine of the internal port: every route needs the internal secret (or, on the Wizard's
// routes, an instance's own), and the organization comes from the org header. The public engine never uses InternalAuth.
func NewInternalEngine(secret string, addRoutes func(api *gin.RouterGroup), instance ...middleware.InstanceOrg) *gin.Engine {
	r := gin.Default()
	r.Use(routePattern)
	api := r.Group(APIGroup)
	api.Use(middleware.InternalAuth(secret, instance...), middleware.OrgCaller())
	addRoutes(api)
	return r
}

// AddInstanceCredentialRoutes adds licence-server's registration of instance secrets, behind its secret only.
func AddInstanceCredentialRoutes(r *gin.Engine, licenceSecret string, h *handlers.InstanceCredentialHandler) {
	g := r.Group("/internal/instance-credentials", middleware.InternalAuth(licenceSecret))
	g.PUT("/:instanceId", h.Put)
	g.DELETE("/:instanceId", h.Delete)
}

// addLicencePurgeRoutes adds the licence server's routes (purge, instance credentials) when its secret is set and is
// not the internal one: with one value for both, whoever has the internal secret could purge, so there are none then.
func addLicencePurgeRoutes(r *gin.Engine, internalSecret string, purge *handlers.PurgeHandler, instances ...*handlers.InstanceCredentialHandler) {
	licence := middleware.LicenceSecretFromEnv()
	if licence == "" {
		return
	}
	if licence == internalSecret {
		log.Printf("warning: %s equals %s: the purge routes are not registered", middleware.LicenceSecretEnv, middleware.InternalSecretEnv)
		return
	}
	AddPurgeRoutes(r, licence, purge)
	for _, h := range instances {
		AddInstanceCredentialRoutes(r, licence, h)
	}
}

// AddPurgeRoutes adds the purge routes (POST /internal/purge/prepare and /delete) to the internal engine, behind the licence server's secret only.
func AddPurgeRoutes(r *gin.Engine, licenceSecret string, purge *handlers.PurgeHandler) {
	g := r.Group("/internal/purge", middleware.InternalAuth(licenceSecret))
	g.POST("/prepare", purge.Prepare)
	g.POST("/delete", purge.Delete)
}
