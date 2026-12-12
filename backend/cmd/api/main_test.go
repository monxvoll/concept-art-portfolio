package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestFrontendRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dir, err := frontendDirectory("../../../frontend")
	if err != nil {
		t.Fatalf("frontendDirectory: %v", err)
	}

	r := gin.New()
	registerHealthRoutes(r)
	registerFrontendRoutes(r, dir)
	r.GET("/api/artworks", func(c *gin.Context) {
		c.JSON(http.StatusOK, []string{})
	})
	return r
}

func TestHealthz_ReturnsOKWithoutTouchingStorage(t *testing.T) {
	r := newTestFrontendRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /healthz: got %d, want 200", w.Code)
	}
	if got := w.Body.String(); got != `{"status":"ok"}` {
		t.Fatalf("GET /healthz: got body %q, want %q", got, `{"status":"ok"}`)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("GET /healthz: got Cache-Control %q, want no-store", got)
	}

	headReq := httptest.NewRequest(http.MethodHead, "/healthz", nil)
	headW := httptest.NewRecorder()
	r.ServeHTTP(headW, headReq)
	if headW.Code != http.StatusOK || headW.Body.Len() != 0 {
		t.Fatalf("HEAD /healthz: got status %d bodyLen %d, want 200 empty body", headW.Code, headW.Body.Len())
	}
}

func TestFrontendRoutes_ServesPortfolioAtRoot(t *testing.T) {
	r := newTestFrontendRouter(t)

	for _, path := range []string{"/", "/?artwork=cafe-noir"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: got status %d, want 200", path, w.Code)
		}
		if !strings.Contains(w.Body.String(), `<script type="module" src="js/main.js"></script>`) {
			t.Fatalf("GET %s: expected index.html body", path)
		}
	}

	headReq := httptest.NewRequest(http.MethodHead, "/", nil)
	headW := httptest.NewRecorder()
	r.ServeHTTP(headW, headReq)
	if headW.Code != http.StatusOK || headW.Body.Len() != 0 {
		t.Fatalf("HEAD /: got status %d bodyLen %d, want 200 empty body", headW.Code, headW.Body.Len())
	}
}

func TestFrontendRoutes_ServesAssetsAndDynamicDefaultAPIURL(t *testing.T) {
	r := newTestFrontendRouter(t)

	// Static CSS and JS assets
	for _, path := range []string{"/assets/css/global.css", "/js/main.js", "/js/config.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("GET %s: got status %d bodyLen %d", path, w.Code, w.Body.Len())
		}

		headReq := httptest.NewRequest(http.MethodHead, path, nil)
		headW := httptest.NewRecorder()
		r.ServeHTTP(headW, headReq)
		if headW.Code != http.StatusOK || headW.Body.Len() != 0 {
			t.Fatalf("HEAD %s: got status %d bodyLen %d", path, headW.Code, headW.Body.Len())
		}
	}

	// Dynamic Go-hosted defaultApiUrl.js override
	req := httptest.NewRequest(http.MethodGet, "/js/defaultApiUrl.js", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /js/defaultApiUrl.js: got %d, want 200", w.Code)
	}
	if got := strings.TrimSpace(w.Body.String()); got != "export const defaultApiUrl = '/api';" {
		t.Fatalf("GET /js/defaultApiUrl.js: got %q", got)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/javascript") {
		t.Fatalf("GET /js/defaultApiUrl.js: unexpected Content-Type %q", ct)
	}
}

func TestFrontendRoutes_BlocksDirectoriesDotfilesAndUnknownAPIRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "index.html"), []byte("<!doctype html>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".secret"), []byte("nope"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "js"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "js", "app.js"), []byte("export {};"), 0644); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	registerFrontendRoutes(r, tmp)
	r.GET("/api/artworks", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/js"},
		{http.MethodGet, "/js/"},
		{http.MethodGet, "/.secret"},
		{http.MethodGet, "/api"},
		{http.MethodGet, "/api/unknown"},
		{http.MethodPost, "/js/app.js"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: got status %d, want 404", tc.method, tc.path, w.Code)
		}
	}
}

func TestFrontendRoutes_RedirectsLegacyFrontendPrefixSafely(t *testing.T) {
	r := newTestFrontendRouter(t)

	cases := []struct {
		target string
		want   string
	}{
		{"/frontend", "/"},
		{"/frontend/", "/"},
		{"/frontend/?artwork=cafe-noir", "/?artwork=cafe-noir"},
		{"/frontend/index.html?artwork=cafe-noir", "/?artwork=cafe-noir"},
		{"/frontend/js/main.js", "/js/main.js"},
		{"/frontend//evil.example.com", "/evil.example.com"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusTemporaryRedirect {
			t.Fatalf("GET %s: got status %d, want 307", tc.target, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != tc.want {
			t.Fatalf("GET %s: got Location %q, want %q", tc.target, loc, tc.want)
		}
	}
}
