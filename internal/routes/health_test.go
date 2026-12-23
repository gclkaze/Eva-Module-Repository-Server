package routes_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("the ping has no timeout")
	}
	return f.err
}

func TestHealthFollowsTheDatabase(t *testing.T) {
	for _, tc := range []struct {
		name string
		db   fakePinger
		code int
		body string
	}{
		{"reachable", fakePinger{}, http.StatusOK, `{"status":"ok"}`},
		{"unreachable", fakePinger{errors.New("dial tcp: refused")}, http.StatusServiceUnavailable, `{"status":"db_unreachable"}`},
	} {
		r := gin.New()
		routes.AddHealth(r, tc.db)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
		if w.Code != tc.code || w.Body.String() != tc.body {
			t.Errorf("%s: want %d %s, got %d %s", tc.name, tc.code, tc.body, w.Code, w.Body.String())
		}
	}
}
