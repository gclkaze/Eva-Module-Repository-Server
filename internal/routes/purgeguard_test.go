package routes

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gin-gonic/gin"
)

// MODREPO-PURGE: one value in both variables must not open the purge routes to the internal secret's holders
func TestPurgeRoutesNeedASecretOfTheirOwn(t *testing.T) {
	const internal = "unit-test-internal-secret-0123456789"
	const licence = "unit-test-licence-secret-0123456789abc"
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	for _, tc := range []struct {
		name   string
		value  string
		want   int // of a purge call without a secret: 404 no route, 401 a guarded route
		warned bool
	}{
		{"unset", "", http.StatusNotFound, false},
		{"equal to the internal secret", internal, http.StatusNotFound, true},
		{"its own value", licence, http.StatusUnauthorized, false},
	} {
		t.Setenv(middleware.LicenceSecretEnv, tc.value)
		logged.Reset()
		r := NewInternalEngine(internal, func(*gin.RouterGroup) {})
		addLicencePurgeRoutes(r, internal, nil)
		for _, route := range []string{"prepare", "delete"} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/purge/"+route, nil))
			if w.Code != tc.want {
				t.Errorf("%s: purge/%s = %d, want %d", tc.name, route, w.Code, tc.want)
			}
		}
		out := logged.String()
		if tc.warned {
			if strings.Count(out, "\n") != 1 || !strings.Contains(out, middleware.LicenceSecretEnv) || !strings.Contains(out, middleware.InternalSecretEnv) {
				t.Errorf("%s: want one warning naming both variables, got %q", tc.name, out)
			}
		} else if out != "" {
			t.Errorf("%s: want no warning, got %q", tc.name, out)
		}
		if strings.Contains(out, internal) {
			t.Errorf("%s: the warning holds the value", tc.name)
		}
	}
}
