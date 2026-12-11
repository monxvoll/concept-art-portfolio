package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"backend/internal/handlers"
	"backend/internal/middleware"
	"backend/internal/models"
)

var (
	validJPEGBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	validPNGBytes  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	validWebPBytes = []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00")
)

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// streamMultipartFile builds a multipart/form-data reader with an unknown
// Content-Length (-1 when passed to httptest.NewRequest) containing the given
// form fields plus a file whose body consists of header followed by padBytes
// zero bytes.
func streamMultipartFile(fields map[string]string, fileField, filename string, header []byte, padBytes int64) (io.Reader, string) {
	boundary := "test-stream-boundary-12345"

	var prefix bytes.Buffer
	for k, v := range fields {
		fmt.Fprintf(&prefix, "--%s\r\nContent-Disposition: form-data; name=%q\r\n\r\n%s\r\n", boundary, k, v)
	}
	fmt.Fprintf(&prefix, "--%s\r\nContent-Disposition: form-data; name=%q; filename=%q\r\nContent-Type: application/octet-stream\r\n\r\n", boundary, fileField, filename)
	prefix.Write(header)

	suffix := fmt.Sprintf("\r\n--%s--\r\n", boundary)
	reader := io.MultiReader(
		bytes.NewReader(prefix.Bytes()),
		io.LimitReader(zeroReader{}, padBytes),
		strings.NewReader(suffix),
	)
	return reader, "multipart/form-data; boundary=" + boundary
}

// mockArtworkService simulates the service layer
type mockArtworkService struct {
	createErr error
	deleteErr error
	updateErr error

	// Recorded arguments of the last UpdateArtwork call
	updateCalled bool
	updatedID    string
	updateInput  models.ArtworkUpdate

	// Recorded argument of the last CreateArtwork call
	createCalled bool
	created      models.Artwork
}

func (m *mockArtworkService) CreateArtwork(ctx context.Context, artwork models.Artwork, file *multipart.FileHeader) (models.Artwork, error) {
	m.createCalled = true
	m.created = artwork
	artwork.ImageURL = "https://example.com/uploaded.jpg"
	return artwork, m.createErr
}

func (m *mockArtworkService) GetArtworks(ctx context.Context) ([]models.Artwork, error) {
	return nil, nil
}

func (m *mockArtworkService) DeleteArtwork(ctx context.Context, id string) error {
	return m.deleteErr
}

func (m *mockArtworkService) UpdateArtwork(ctx context.Context, id string, update models.ArtworkUpdate) (models.Artwork, error) {
	m.updateCalled = true
	m.updatedID = id
	m.updateInput = update
	if m.updateErr != nil {
		return models.Artwork{}, m.updateErr
	}
	return models.Artwork{
		ID:          id,
		Title:       update.Title,
		Description: update.Description,
		Category:    update.Category,
		ArtworkDate: update.ArtworkDate,
	}, nil
}

// newPutContext builds a gin test context for PUT /api/artworks/:id with a raw JSON body
func newPutContext(id, body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = []gin.Param{{Key: "id", Value: id}}
	c.Request = httptest.NewRequest("PUT", "/api/artworks/"+id, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, w
}

func TestArtworkHandler_UpdateArtwork_Success(t *testing.T) {
	c, w := newPutContext("123", `{"title":"New Title","description":"New desc","category":"Environment","artwork_date":"2026-01-02"}`)

	mockSvc := &mockArtworkService{}
	h := handlers.NewArtworkHandler(mockSvc)

	h.UpdateArtwork(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body: %s)", w.Code, w.Body.String())
	}

	want := models.ArtworkUpdate{Title: "New Title", Description: "New desc", Category: "Environment", ArtworkDate: "2026-01-02"}
	if mockSvc.updatedID != "123" || mockSvc.updateInput != want {
		t.Fatalf("service got id=%q input=%+v, want id=%q input=%+v", mockSvc.updatedID, mockSvc.updateInput, "123", want)
	}

	var got models.Artwork
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not an artwork JSON: %v", err)
	}
	if got.ID != "123" || got.Title != "New Title" {
		t.Fatalf("expected updated artwork in response, got %+v", got)
	}
}

func TestArtworkHandler_UpdateArtwork_NotFound(t *testing.T) {
	c, w := newPutContext("missing", `{"title":"New Title","description":"Desc","category":"Environment","artwork_date":"2026-01-02"}`)

	grpcErr := status.Error(codes.NotFound, "projects/my-project/databases/(default)/documents/artworks/missing not found")
	mockSvc := &mockArtworkService{updateErr: grpcErr}
	h := handlers.NewArtworkHandler(mockSvc)

	h.UpdateArtwork(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", w.Code)
	}
}

func TestArtworkHandler_UpdateArtwork_MissingRequiredFields(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"missing title", `{"title":"   ","description":"Desc","category":"Environment","artwork_date":"2026-01-02"}`},
		{"missing description", `{"title":"New Title","description":"   ","category":"Environment","artwork_date":"2026-01-02"}`},
		{"missing category", `{"title":"New Title","description":"Desc","artwork_date":"2026-01-02"}`},
		{"missing artwork_date", `{"title":"New Title","description":"Desc","category":"Environment"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, w := newPutContext("123", tc.body)

			mockSvc := &mockArtworkService{}
			h := handlers.NewArtworkHandler(mockSvc)

			h.UpdateArtwork(c)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request, got %d", w.Code)
			}
			if mockSvc.updateCalled {
				t.Fatal("service must not be called when required fields are missing")
			}
		})
	}
}

func TestArtworkHandler_UpdateArtwork_InvalidJSON(t *testing.T) {
	c, w := newPutContext("123", `{"title": `)

	mockSvc := &mockArtworkService{}
	h := handlers.NewArtworkHandler(mockSvc)

	h.UpdateArtwork(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
	if mockSvc.updateCalled {
		t.Fatal("service must not be called when body is malformed")
	}
}

// performCreateArtwork sends a multipart POST /api/artworks request and returns
// the recorded response. When filename is empty, no "image" file part is added.
func performCreateArtwork(t *testing.T, svc *mockArtworkService, fields map[string]string, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for k, v := range fields {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatalf("failed to write field %q: %v", k, err)
		}
	}
	if filename != "" {
		part, err := writer.CreateFormFile("image", filename)
		if err != nil {
			t.Fatalf("failed to create form file: %v", err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatalf("failed to write file content: %v", err)
		}
	}
	writer.Close()

	c.Request = httptest.NewRequest("POST", "/api/artworks", body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())

	handlers.NewArtworkHandler(svc).CreateArtwork(c)
	return w
}

func TestArtworkHandler_CreateArtwork_GeneratesUniqueSlug(t *testing.T) {
	mockSvc := &mockArtworkService{}
	w := performCreateArtwork(t, mockSvc, validCreateFields("  Café Noir: Concept #2!  "), "test.jpg", validJPEGBytes)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (body: %s)", w.Code, w.Body.String())
	}
	if len(mockSvc.created.ID) < 8 {
		t.Fatalf("expected a generated ID, got %q", mockSvc.created.ID)
	}
	want := "cafe-noir-concept-2"
	if mockSvc.created.Slug != want {
		t.Fatalf("expected slug %q, got %q", want, mockSvc.created.Slug)
	}
}

func TestArtworkHandler_CreateArtwork_MissingTitle(t *testing.T) {
	mockSvc := &mockArtworkService{}
	w := performCreateArtwork(t, mockSvc, map[string]string{"category": "concept"}, "test.jpg", validJPEGBytes)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
	if mockSvc.createCalled {
		t.Fatal("service must not be called when title is missing")
	}
}

func TestArtworkHandler_CreateArtwork_MissingFile(t *testing.T) {
	mockSvc := &mockArtworkService{}
	w := performCreateArtwork(t, mockSvc, validCreateFields("Test Title"), "", nil)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
	if mockSvc.createCalled {
		t.Fatal("service must not be called when image file is missing")
	}
}

func TestArtworkHandler_CreateArtwork_Success(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		content  []byte
	}{
		{"jpeg", "art.jpg", validJPEGBytes},
		{"png", "art.png", validPNGBytes},
		{"webp", "art.webp", validWebPBytes},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockSvc := &mockArtworkService{}
			w := performCreateArtwork(t, mockSvc, validCreateFields("Test Title"), tc.filename, tc.content)

			if w.Code != http.StatusCreated {
				t.Fatalf("expected 201 Created, got %d (body: %s)", w.Code, w.Body.String())
			}
			var created models.Artwork
			if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ImageURL == "" {
				t.Fatalf("missing uploaded image: %s", w.Body.String())
			}
			if !mockSvc.createCalled {
				t.Fatal("expected service to be called for valid image")
			}
		})
	}
}

func TestArtworkHandler_CreateArtwork_RejectsNonImage(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		content  []byte
	}{
		{"plain text disguised as jpg", "fake.jpg", []byte("dummy image content")},
		{"pdf disguised as png", "cv.png", []byte("%PDF-1.4 dummy pdf")},
		{"empty file", "empty.png", []byte{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockSvc := &mockArtworkService{}
			w := performCreateArtwork(t, mockSvc, validCreateFields("Test Title"), tc.filename, tc.content)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request, got %d (body: %s)", w.Code, w.Body.String())
			}
			if mockSvc.createCalled {
				t.Fatal("service must not be called for non-image upload")
			}
		})
	}
}

func TestArtworkHandler_CreateArtwork_PayloadTooLarge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.MaxMultipartMemory = 8 << 20

	mockSvc := &mockArtworkService{}
	h := handlers.NewArtworkHandler(mockSvc)
	r.POST("/api/artworks", middleware.MaxBodySize(handlers.MaxArtworkUploadBytes), h.CreateArtwork)

	body, contentType := streamMultipartFile(
		map[string]string{"title": "Huge Painting"},
		"image", "huge.png",
		validPNGBytes,
		handlers.MaxArtworkUploadBytes+1,
	)

	req := httptest.NewRequest("POST", "/api/artworks", body)
	req.Header.Set("Content-Type", contentType)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 Payload Too Large, got %d (body: %s)", w.Code, w.Body.String())
	}
	if mockSvc.createCalled {
		t.Fatal("service must not be called when upload exceeds size limit")
	}
}

func TestArtworkHandler_UpdateArtwork_PayloadTooLarge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	oversized := io.MultiReader(
		strings.NewReader(`{"title":"`),
		io.LimitReader(strings.NewReader(strings.Repeat("a", int(handlers.MaxJSONBodyBytes+16))), handlers.MaxJSONBodyBytes+16),
		strings.NewReader(`"}`),
	)
	c.Request = httptest.NewRequest("PUT", "/api/artworks/123", oversized)
	c.Request.Header.Set("Content-Type", "application/json")

	mockSvc := &mockArtworkService{}
	handlers.NewArtworkHandler(mockSvc).UpdateArtwork(c)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 Payload Too Large, got %d (body: %s)", w.Code, w.Body.String())
	}
	if mockSvc.updateCalled {
		t.Fatal("service must not be called when JSON body exceeds limit")
	}
}

func TestArtworkHandler_GetArtworks_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	c.Request = httptest.NewRequest("GET", "/api/artworks", nil)

	mockSvc := &mockArtworkService{}
	h := handlers.NewArtworkHandler(mockSvc)

	h.GetArtworks(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}
}

func TestArtworkHandler_DeleteArtwork_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	c.Request = httptest.NewRequest("DELETE", "/api/artworks/123", nil)

	mockSvc := &mockArtworkService{}
	h := handlers.NewArtworkHandler(mockSvc)

	h.DeleteArtwork(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}
}

func TestArtworkHandler_DeleteArtwork_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = []gin.Param{{Key: "id", Value: "123"}}

	c.Request = httptest.NewRequest("DELETE", "/api/artworks/123", nil)

	// Simulate real Firestore gRPC NotFound error
	grpcErr := status.Error(codes.NotFound, "projects/my-project/databases/(default)/documents/artworks/123 not found")
	mockSvc := &mockArtworkService{deleteErr: grpcErr}
	h := handlers.NewArtworkHandler(mockSvc)

	h.DeleteArtwork(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", w.Code)
	}
}

func TestCreateArtwork_RejectsWhitespaceTitle(t *testing.T) {
	svc := &mockArtworkService{}
	w := performCreateArtwork(t, svc, map[string]string{"title": "   ", "category": "Concept", "description": "Work", "artwork_date": "2026-05-10"}, "art.jpg", validJPEGBytes)
	if w.Code != http.StatusBadRequest || svc.createCalled {
		t.Fatalf("got %d for blank title", w.Code)
	}
}

func validCreateFields(title string) map[string]string {
	return map[string]string{"title": title, "description": "Work", "category": "Concept", "artwork_date": "2026-01-02"}
}
func TestCreateArtwork_RejectsInvalidMetadata(t *testing.T) {
	for key, value := range map[string]string{"title": "!!!", "description": " ", "category": "", "artwork_date": "2025-02-29"} {
		t.Run(key, func(t *testing.T) {
			fields := validCreateFields("Test")
			fields[key] = value
			svc := &mockArtworkService{}
			w := performCreateArtwork(t, svc, fields, "art.jpg", validJPEGBytes)
			if w.Code != http.StatusBadRequest || svc.createCalled {
				t.Fatalf("got %d for invalid %s", w.Code, key)
			}
		})
	}
}

func TestCreateArtwork_DuplicateSlug(t *testing.T) {
	w := performCreateArtwork(t, &mockArtworkService{createErr: models.ErrSlugExists}, validCreateFields("Duplicate"), "art.jpg", validJPEGBytes)
	if w.Code != http.StatusConflict {
		t.Fatalf("got %d, want 409", w.Code)
	}
}

func TestUpdateArtwork_LegacySymbolTitle(t *testing.T) {
	c, w := newPutContext("existing", `{"title":"!!!","description":"Desc","category":"Character","artwork_date":"2026-01-02","project":"New group"}`)
	svc := &mockArtworkService{}
	handlers.NewArtworkHandler(svc).UpdateArtwork(c)
	if w.Code != http.StatusOK || !svc.updateCalled {
		t.Fatalf("got %d for edit to legacy artwork", w.Code)
	}
}
