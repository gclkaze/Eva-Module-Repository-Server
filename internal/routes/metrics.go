package routes

import (
	"context"
	"log"
	"net/http"

	telemetry "github.com/gclkaze/eva-telemetry"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
)

// routePattern names the matched route on the request, for the request metrics'
// label: the pattern, never the path (BL-326).
func routePattern(c *gin.Context) {
	c.Request.Pattern = c.FullPath()
	c.Next()
}

// serveMetrics adds Prometheus's /metrics to the internal engine, outside the
// api group: it asks for no secret. The public engine never has it.
func serveMetrics(internal *gin.Engine, m *telemetry.Metrics) {
	internal.GET("/metrics", gin.WrapH(m.Handler()))
}

// counted is engine with its requests counted and timed.
func counted(m *telemetry.Metrics, engine *gin.Engine) http.Handler {
	return m.Middleware(nil)(engine.Handler())
}

// dependencyGauge is 1 while ping answers within the health timeout, else 0
// (BL-326: the DependencyDown alert). Asked at each scrape.
func dependencyGauge(name string, ping func(context.Context) error) prometheus.Collector {
	return prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name:        "dependency_up",
		Help:        "1 while the dependency answers a ping.",
		ConstLabels: prometheus.Labels{"dependency": name},
	}, func() float64 {
		ctx, cancel := context.WithTimeout(context.Background(), healthPingTimeout)
		defer cancel()
		if err := ping(ctx); err != nil {
			log.Printf("metrics: dependency %s ping failed: %v", name, err)
			return 0
		}
		return 1
	})
}
