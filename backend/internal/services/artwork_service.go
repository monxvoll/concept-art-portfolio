package services

import (
	"context"
	"log/slog"
	"mime/multipart"
	"time"

	"backend/internal/clients"
	"backend/internal/models"
)

type ArtworkService struct {
	storage clients.StorageClient
	db      clients.DatabaseClient
}

func NewArtworkService(storage clients.StorageClient, db clients.DatabaseClient) *ArtworkService {
	return &ArtworkService{
		storage: storage,
		db:      db,
	}
}

func (s *ArtworkService) CreateArtwork(ctx context.Context, artwork models.Artwork, file *multipart.FileHeader) (models.Artwork, error) {
	exists, err := s.db.ArtworkSlugExists(ctx, artwork.Slug)
	if err != nil {
		return models.Artwork{}, err
	}
	if exists {
		return models.Artwork{}, models.ErrSlugExists
	}
	// Upload image to Storage
	upload, err := s.storage.UploadImage(ctx, file)
	if err != nil {
		slog.Error("failed to upload image", "error", err)
		return models.Artwork{}, err
	}

	// Update artwork model with storage details
	artwork.ImageURL = upload.URL
	artwork.CloudinaryID = upload.PublicID
	artwork.Width = upload.Width
	artwork.Height = upload.Height

	// Save artwork to Database
	err = s.db.SaveArtwork(ctx, artwork)
	if err != nil {
		slog.Error("failed to save artwork to database, initiating rollback", "error", err)
		// Rollback: delete the uploaded image
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		rollbackErr := s.storage.DeleteImage(cleanup, upload.PublicID)
		if rollbackErr != nil {
			// If rollback fails, we have an orphaned image. Log critically.
			slog.Error("CRITICAL: failed to rollback image deletion after db save failure",
				"error", rollbackErr,
				"publicID", upload.PublicID,
			)
		}
		return models.Artwork{}, err
	}

	return artwork, nil
}

func (s *ArtworkService) GetArtworks(ctx context.Context) ([]models.Artwork, error) {
	return s.db.GetArtworks(ctx)
}

func (s *ArtworkService) DeleteArtwork(ctx context.Context, id string) error {
	artwork, err := s.db.GetArtworkByID(ctx, id)
	if err != nil {
		slog.Error("failed to get artwork from database", "error", err)
		return err
	}

	err = s.db.DeleteArtwork(ctx, id)
	if err != nil {
		slog.Error("failed to delete artwork from database", "error", err)
		return err
	}

	if artwork.CloudinaryID != "" {
		cleanup, cancel := cleanupContext(ctx)
		defer cancel()
		storageErr := s.storage.DeleteImage(cleanup, artwork.CloudinaryID)
		if storageErr != nil {
			slog.Error("CRITICAL: failed to delete image from storage", "error", storageErr, "publicID", artwork.CloudinaryID)
		}
	}
	return nil
}

// UpdateArtwork overwrites the editable fields of an existing artwork and
// returns the resulting artwork. Image, slug and identifiers are preserved.
func (s *ArtworkService) UpdateArtwork(ctx context.Context, id string, update models.ArtworkUpdate) (models.Artwork, error) {
	artwork, err := s.db.GetArtworkByID(ctx, id)
	if err != nil {
		slog.Error("failed to get artwork from database", "error", err)
		return models.Artwork{}, err
	}

	if err := s.db.UpdateArtwork(ctx, id, update); err != nil {
		slog.Error("failed to update artwork in database", "error", err)
		return models.Artwork{}, err
	}

	if update.Project != nil {
		artwork.Project = *update.Project
	}
	artwork.Title = update.Title
	artwork.Description = update.Description
	artwork.Category = update.Category
	artwork.ArtworkDate = update.ArtworkDate
	return artwork, nil
}

// Cleanup must finish even if the client disconnected after the upload.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}
