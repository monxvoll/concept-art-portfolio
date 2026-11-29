package services

import (
	"context"
	"log/slog"
	"mime/multipart"

	"backend/internal/clients"
)

type ResumeService struct {
	storage clients.ResumeStorageClient
	db      clients.ResumeDatabaseClient
}

func NewResumeService(storage clients.ResumeStorageClient, db clients.ResumeDatabaseClient) *ResumeService {
	return &ResumeService{
		storage: storage,
		db:      db,
	}
}

func (s *ResumeService) UploadResume(ctx context.Context, file *multipart.FileHeader) (string, error) {
	url, publicID, err := s.storage.UploadRaw(ctx, file)
	if err != nil {
		return "", err
	}

	previous, err := s.db.ReplaceResume(ctx, url, publicID)
	cleanup, cancel := cleanupContext(ctx)
	defer cancel()
	if err != nil {
		if cleanupErr := s.storage.DeleteRaw(cleanup, publicID); cleanupErr != nil {
			slog.Error("failed to roll back resume upload", "publicID", publicID, "error", cleanupErr)
		}
		return "", err
	}
	if previous != "" && previous != publicID {
		if err := s.storage.DeleteRaw(cleanup, previous); err != nil {
			slog.Error("failed to delete replaced resume", "publicID", previous, "error", err)
		}
	}

	return url, nil
}

func (s *ResumeService) GetResumeURL(ctx context.Context) (string, error) {
	return s.db.GetResumeURL(ctx)
}
