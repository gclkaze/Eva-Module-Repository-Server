package routes

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gin-gonic/gin"
)

// an upload over the limit is answered once, and nothing behind the size check runs
func TestTooLargeUploadStopsAtTheSizeCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reached := false
	r := gin.New()
	r.POST("/upload", middleware.NewAuthMiddleware(nil).MaxBodySize(1024), rejectTooLarge,
		func(c *gin.Context) {
			reached = true
			c.JSON(http.StatusBadRequest, gin.H{"message": "handler"})
		})

	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", "big.eva")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(make([]byte, 4096))
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status: want 413, got %d", w.Code)
	}
	if !json.Valid(w.Body.Bytes()) {
		t.Errorf("want exactly one JSON body, got %s", w.Body.String())
	}
	if reached {
		t.Errorf("the handler ran after the 413")
	}
}
