package routes

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// HealthEndpoint is on the public port, without sign-in; the compose and k8s health checks call it
const HealthEndpoint = "/health"

const healthPingTimeout = 2 * time.Second

type pinger interface {
	Ping(ctx context.Context) error
}

// AddHealth answers 200 only when the database is reachable, 503 otherwise; the error itself is not returned
func AddHealth(r gin.IRoutes, db pinger) {
	r.GET(HealthEndpoint, func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthPingTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_unreachable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}
