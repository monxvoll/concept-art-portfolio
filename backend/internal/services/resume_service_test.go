package services_test

import (
	"context"
	"errors"
	"mime/multipart"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"backend/internal/clients"
	"backend/internal/services"
)

// Mock ResumeDatabaseClient
var _ clients.ResumeDatabaseClient = (*mockResumeDatabaseClient)(nil)

type mockResumeDatabaseClient struct {
	previousID string
	savedID    string
	savedURL   string
	saveErr    error
	getURL     string
	getErr     error
}

func (m *mockResumeDatabaseClient) ReplaceResume(ctx context.Context, url, publicID string) (string, error) {
	m.savedURL = url
	m.savedID = publicID
	return m.previousID, m.saveErr
}

func (m *mockResumeDatabaseClient) GetResumeURL(ctx context.Context) (string, error) {
	return m.getURL, m.getErr
}

func TestResumeService_UploadResume_Success(t *testing.T) {
	mockStorage := &mockStorageClient{
		uploadID: "new.pdf", uploadURL: "https://cloudinary.com/dummy/cv.pdf",
	}
	mockDB := &mockResumeDatabaseClient{previousID: "old.pdf"}

	svc := services.NewResumeService(mockStorage, mockDB)

	header := &multipart.FileHeader{Filename: "cv.pdf"}
	url, err := svc.UploadResume(t.Context(), header)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if url != "https://cloudinary.com/dummy/cv.pdf" {
		t.Fatalf("expected url 'https://cloudinary.com/dummy/cv.pdf', got '%s'", url)
	}

	if mockDB.savedID != "new.pdf" || len(mockStorage.deletedIDs) != 1 || mockStorage.deletedIDs[0] != "old.pdf" {
		t.Fatal("did not replace previous resume")
	}
	if mockDB.savedURL != url {
		t.Fatalf("expected db to save url '%s', got '%s'", url, mockDB.savedURL)
	}
}

func TestResumeService_UploadResume_StorageError(t *testing.T) {
	mockStorage := &mockStorageClient{
		uploadErr: errors.New("upload failed"),
	}
	mockDB := &mockResumeDatabaseClient{}

	svc := services.NewResumeService(mockStorage, mockDB)

	header := &multipart.FileHeader{Filename: "cv.pdf"}
	_, err := svc.UploadResume(t.Context(), header)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if mockDB.savedURL != "" {
		t.Fatalf("expected db not to be called, got '%s'", mockDB.savedURL)
	}
}

func TestResumeService_UploadResume_DBFailure(t *testing.T) {
	mockStorage := &mockStorageClient{
		uploadID: "new.pdf", uploadURL: "https://cloudinary.com/dummy/cv.pdf",
	}
	mockDB := &mockResumeDatabaseClient{
		saveErr: status.Error(codes.PermissionDenied, "db save rejected"),
	}

	svc := services.NewResumeService(mockStorage, mockDB)

	header := &multipart.FileHeader{Filename: "cv.pdf"}
	_, err := svc.UploadResume(t.Context(), header)
	if len(mockStorage.deletedIDs) != 1 || mockStorage.deletedIDs[0] != "new.pdf" {
		t.Fatal("expected rollback of new PDF")
	}
	if err == nil {
		t.Fatal("expected error when db fails to save resume url, got nil")
	}
}

func TestResumeService_GetResumeURL_Success(t *testing.T) {
	mockDB := &mockResumeDatabaseClient{
		getURL: "https://cloudinary.com/dummy/cv.pdf",
	}

	svc := services.NewResumeService(nil, mockDB)

	url, err := svc.GetResumeURL(t.Context())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if url != "https://cloudinary.com/dummy/cv.pdf" {
		t.Fatalf("expected url 'https://cloudinary.com/dummy/cv.pdf', got '%s'", url)
	}
}

func TestResumeService_GetResumeURL_Error(t *testing.T) {
	mockDB := &mockResumeDatabaseClient{
		getErr: errors.New("not found"),
	}

	svc := services.NewResumeService(nil, mockDB)

	_, err := svc.GetResumeURL(t.Context())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func (m *mockStorageClient) UploadRaw(ctx context.Context, file *multipart.FileHeader) (string, string, error) {
	return m.uploadURL, m.uploadID, m.uploadErr
}

func (m *mockStorageClient) DeleteRaw(ctx context.Context, publicID string) error {
	m.deletedIDs = append(m.deletedIDs, publicID)
	return m.deleteErr
}

func TestUploadResume_UncertainCommitKeepsBothAssets(t *testing.T) {
	storage := &mockStorageClient{uploadID: "new.pdf", uploadURL: "https://example.test/new.pdf"}
	db := &mockResumeDatabaseClient{previousID: "old.pdf", saveErr: status.Error(codes.DeadlineExceeded, "commit timed out")}
	svc := services.NewResumeService(storage, db)
	_, err := svc.UploadResume(t.Context(), &multipart.FileHeader{})
	if status.Code(err) != codes.DeadlineExceeded || len(storage.deletedIDs) != 0 {
		t.Fatalf("err=%v deleted=%v", err, storage.deletedIDs)
	}
}
