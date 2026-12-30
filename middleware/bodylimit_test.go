package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/irorikon/cloudgram-go/model/response"
)

func TestBodyLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(BodyLimit(8, "/exempt"))
	engine.POST("/limited", func(c *gin.Context) {
		var payload map[string]any
		if err := c.ShouldBindJSON(&payload); err != nil {
			response.FailWithBindError(err, "invalid request body", c)
			return
		}
		c.String(http.StatusOK, "ok")
	})
	engine.POST("/exempt", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Fatalf("exempt body read failed: %v", err)
		}
		c.String(http.StatusOK, strings.TrimSpace(string(body)))
	})

	do := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)
		return rec
	}

	if rec := do("/limited", `{"a":1}`); rec.Code != http.StatusOK {
		t.Fatalf("under limit status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec := do("/limited", `{"a":"0123456789"}`); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over limit status = %d, want 413, body = %s", rec.Code, rec.Body.String())
	}
	if rec := do("/exempt", `{"a":"0123456789"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "0123456789") {
		t.Fatalf("exempt status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
