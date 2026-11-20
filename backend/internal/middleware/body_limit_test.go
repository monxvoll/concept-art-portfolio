package middleware_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"backend/internal/middleware"
)

func TestMaxBodySize_WithinLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/upload", middleware.MaxBodySize(10), func(c *gin.Context) {
		data, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.String(http.StatusOK, string(data))
	})

	req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("0123456789"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK at exact limit, got %d (body: %s)", w.Code, w.Body.String())
	}
	if w.Body.String() != "0123456789" {
		t.Fatalf("expected full body, got %q", w.Body.String())
	}
}

func TestMaxBodySize_RejectsDeclaredContentLengthImmediately(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handlerCalled := false

	r := gin.New()
	r.POST("/upload", middleware.MaxBodySize(10), func(c *gin.Context) {
		handlerCalled = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("01234567890"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 Payload Too Large, got %d", w.Code)
	}
	if handlerCalled {
		t.Fatal("handler must not be called when declared Content-Length exceeds limit")
	}
}

func TestMaxBodySize_CapsChunkedBodyViaMaxBytesReader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var readErr error

	r := gin.New()
	r.POST("/upload", middleware.MaxBodySize(10), func(c *gin.Context) {
		_, readErr = io.ReadAll(c.Request.Body)
		var maxBytesErr *http.MaxBytesError
		if errors.As(readErr, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.Status(http.StatusOK)
	})

	// Wrapping in io.NopCloser hides the length so httptest sets ContentLength = -1.
	req := httptest.NewRequest(http.MethodPost, "/upload", io.NopCloser(strings.NewReader("01234567890")))
	if req.ContentLength != -1 {
		t.Fatalf("expected unknown Content-Length (-1), got %d", req.ContentLength)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 Payload Too Large, got %d", w.Code)
	}
	var maxBytesErr *http.MaxBytesError
	if !errors.As(readErr, &maxBytesErr) {
		t.Fatalf("expected *http.MaxBytesError, got %v", readErr)
	}
}
