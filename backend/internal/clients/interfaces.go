package clients

import (
	"context"
	"mime/multipart"

	"backend/internal/models"
)

type UploadResult struct {
	URL, PublicID string
	Width, Height int
}

type StorageClient interface {
	UploadImage(ctx context.Context, file *multipart.FileHeader) (UploadResult, error)
	DeleteImage(ctx context.Context, publicID string) error
}

type ResumeStorageClient interface {
	DeleteRaw(ctx context.Context, publicID string) error
	UploadRaw(ctx context.Context, file *multipart.FileHeader) (string, string, error)
}
type DatabaseClient interface {
	ArtworkSlugExists(ctx context.Context, slug string) (bool, error)
	SaveArtwork(ctx context.Context, artwork models.Artwork) error
	GetArtworkByID(ctx context.Context, id string) (models.Artwork, error)
	GetArtworks(ctx context.Context) ([]models.Artwork, error)
	DeleteArtwork(ctx context.Context, id string) error
	UpdateArtwork(ctx context.Context, id string, update models.ArtworkUpdate) error
}

type ResumeDatabaseClient interface {
	ReplaceResume(ctx context.Context, url, publicID string) (previousID string, err error)
	GetResumeURL(ctx context.Context) (string, error)
}
