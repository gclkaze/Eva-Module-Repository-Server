package routes

import (
	"net"
	"strings"
	"testing"
	"time"

	telemetry "github.com/gclkaze/eva-telemetry"
	"github.com/gin-gonic/gin"
)

// FS-8.3.4: a port that cannot be listened on ends Run with an error naming it.
func TestRunReportsAListenFailure(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()

	for _, c := range []struct{ name, public, internal string }{
		{"public port", taken.Addr().String(), "127.0.0.1:0"},
		{"internal port", "127.0.0.1:0", taken.Addr().String()},
	} {
		t.Run(c.name, func(t *testing.T) {
			router := NewEvaModuleRepositoryRouter()
			router.metrics = telemetry.NewMetrics()
			router.r, router.internalR = gin.New(), gin.New()
			router.port, router.internalPort = c.public, c.internal

			got := make(chan error, 1)
			go func() { got <- router.Run() }()
			select {
			case err := <-got:
				if err == nil || !strings.Contains(err.Error(), c.name) {
					t.Errorf("Run() = %v, want an error naming the %s", err, c.name)
				}
			case <-time.After(5 * time.Second):
				t.Error("Run() did not return")
			}
		})
	}
}
