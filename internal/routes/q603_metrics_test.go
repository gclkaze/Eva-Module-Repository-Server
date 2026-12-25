package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	telemetry "github.com/gclkaze/eva-telemetry"
	"github.com/gin-gonic/gin"
)

// BL-326: /metrics is on the internal engine alone, asks for no secret, and
// counts by route pattern, never the path.
func TestQ603_MetricsAreServedOnTheInternalPortOnly(t *testing.T) {
	m := telemetry.NewMetrics()
	internal := NewInternalEngine("q603-test", func(api *gin.RouterGroup) {
		api.GET("/probe/:id", func(c *gin.Context) {})
	})
	serveMetrics(internal, m)
	h := counted(m, internal)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	get(APIGroup + "/probe/some-id")

	scrape := get("/metrics")
	if scrape.Code != http.StatusOK {
		t.Fatalf("/metrics answers %d, want 200 without a secret", scrape.Code)
	}
	body := scrape.Body.String()
	if !strings.Contains(body, `route="`+APIGroup+`/probe/:id",status="401"`) || strings.Contains(body, "some-id") {
		t.Errorf("the request is not counted by its route pattern:\n%s", body)
	}
}
