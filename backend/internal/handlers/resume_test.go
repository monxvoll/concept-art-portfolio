package handlers_test

import (
	"bytes"
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"backend/internal/handlers"
	"backend/internal/middleware"

	"github.com/gin-gonic/gin"
)

// mockResumeService is a stub for the ResumeServiceInterface
type mockResumeService struct {
	getErr    error
	uploadErr error
	fileURL   string
	called    bool
}

func (m *mockResumeService) UploadResume(ctx context.Context, file *multipart.FileHeader) (string, error) {
	m.called = true
	if m.uploadErr != nil {
		return "", m.uploadErr
	}
	return m.fileURL, nil
}

func (m *mockResumeService) GetResumeURL(ctx context.Context) (string, error) {
	return m.fileURL, m.getErr
}

// performResumeUpload sends a multipart request with the given file in the
// "resume" field and returns the recorded response.
func performResumeUpload(t *testing.T, svc *mockResumeService, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("resume", filename)
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	part.Write(content)
	writer.Close()

	c.Request = httptest.NewRequest("POST", "/api/resume", body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())

	handlers.NewResumeHandler(svc).UploadResume(c)
	return w
}

const completePDF = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\nxref\n0 4\n0000000000 65535 f\r\n0000000009 00000 n\r\n0000000058 00000 n\r\n0000000115 00000 n\r\ntrailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n186\n%%EOF\n"

func TestResumeHandler_UploadResume_Truncated(t *testing.T) {
	svc := &mockResumeService{}
	w := performResumeUpload(t, svc, "cv.pdf", []byte(completePDF[:len(completePDF)-6]))
	if w.Code != http.StatusBadRequest || svc.called {
		t.Fatalf("truncated PDF reached upload: HTTP %d, called %v", w.Code, svc.called)
	}
}

func TestResumeHandler_UploadResume_Success(t *testing.T) {
	mockSvc := &mockResumeService{
		fileURL: "https://cloudinary.com/dummy/cv.pdf",
	}

	w := performResumeUpload(t, mockSvc, "cv.pdf", []byte(completePDF))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}
}

func TestResumeHandler_UploadResume_WrongExtension(t *testing.T) {
	mockSvc := &mockResumeService{}

	w := performResumeUpload(t, mockSvc, "photo.png", []byte(completePDF))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
	if mockSvc.called {
		t.Fatal("service must not be called for a non-PDF file")
	}
}

func TestResumeHandler_UploadResume_NotPDFContent(t *testing.T) {
	mockSvc := &mockResumeService{}

	w := performResumeUpload(t, mockSvc, "cv.pdf", []byte("\x89PNG\r\n\x1a\nnot a pdf"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
	if mockSvc.called {
		t.Fatal("service must not be called for a file without PDF magic bytes")
	}
}

func TestResumeHandler_UploadResume_InvalidFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.Close() // Missing 'resume' file part

	c.Request = httptest.NewRequest("POST", "/api/resume", body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())

	mockSvc := &mockResumeService{}
	h := handlers.NewResumeHandler(mockSvc)

	h.UploadResume(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
}

func TestResumeHandler_UploadResume_PayloadTooLarge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.MaxMultipartMemory = 8 << 20

	mockSvc := &mockResumeService{}
	h := handlers.NewResumeHandler(mockSvc)
	r.POST("/api/resume", middleware.MaxBodySize(handlers.MaxResumeUploadBytes), h.UploadResume)

	body, contentType := streamMultipartFile(
		nil,
		"resume", "huge-cv.pdf",
		[]byte("%PDF-1.7 "),
		handlers.MaxResumeUploadBytes+1,
	)

	req := httptest.NewRequest("POST", "/api/resume", body)
	req.Header.Set("Content-Type", contentType)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 Payload Too Large, got %d (body: %s)", w.Code, w.Body.String())
	}
	if mockSvc.called {
		t.Fatal("service must not be called when resume exceeds size limit")
	}
}

func TestResumeHandler_GetResume(t *testing.T) {
	for _, tc := range []struct {
		svc  mockResumeService
		want int
	}{
		{mockResumeService{getErr: status.Error(codes.NotFound, "missing")}, 404},
		{mockResumeService{getErr: status.Error(codes.Unavailable, "offline")}, 500},
		{mockResumeService{}, 404}, {mockResumeService{fileURL: "https://example.com/cv.pdf"}, 200},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/resume", nil)
		handlers.NewResumeHandler(&tc.svc).GetResume(c)
		if w.Code != tc.want {
			t.Errorf("got %d, want %d", w.Code, tc.want)
		}
	}
}
