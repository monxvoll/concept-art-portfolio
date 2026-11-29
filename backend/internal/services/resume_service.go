package services

import (
	"context"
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
	url, _, err := s.storage.UploadRaw(ctx, file)
	if err != nil {
		return "", err
	}

	if err := s.db.SaveResumeURL(ctx, url); err != nil {
		return "", err
	}
	return url, nil
}

func (s *ResumeService) GetResumeURL(ctx context.Context) (string, error) {
	return s.db.GetResumeURL(ctx)
}
