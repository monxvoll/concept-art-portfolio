package clients

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"backend/internal/models"
)

type FirestoreClient struct {
	client *firestore.Client
}

// NewFirestoreClient initializes a new Firestore client.
func NewFirestoreClient(ctx context.Context, projectID string) (*FirestoreClient, error) {
	client, err := firestore.NewClient(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return &FirestoreClient{
		client: client,
	}, nil
}

// A fixed-size key also works for long Unicode slugs.
func (f *FirestoreClient) slugRef(slug string) *firestore.DocumentRef {
	return f.client.Collection("artwork_slugs").Doc(fmt.Sprintf("%x", sha256.Sum256([]byte(slug))))
}

func (f *FirestoreClient) ArtworkSlugExists(ctx context.Context, slug string) (bool, error) {
	// Include older links with an eight-character UUID suffix.
	iter := f.client.Collection("artworks").Where("slug", ">=", slug).Where("slug", "<", slug+".").Documents(ctx)
	defer iter.Stop()
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		stored, _ := doc.Data()["slug"].(string)
		id := doc.Ref.ID
		if stored == slug || (len(id) >= 8 && strings.TrimSuffix(stored, "-"+id[:8]) == slug) {
			return true, nil
		}
	}
}

// SaveArtwork saves an artwork document to Firestore.
func (f *FirestoreClient) SaveArtwork(ctx context.Context, artwork models.Artwork) error {
	batch := f.client.Batch()
	batch.Create(f.slugRef(artwork.Slug), map[string]string{"id": artwork.ID})
	batch.Create(f.client.Collection("artworks").Doc(artwork.ID), artwork)
	_, err := batch.Commit(ctx)
	if status.Code(err) != codes.AlreadyExists {
		return err
	}
	// A retry of a successful batch can hit its own create preconditions.
	// Compare the unique upload with the published document before rollback.
	stored, readErr := f.GetArtworkByID(ctx, artwork.ID)
	if readErr != nil && status.Code(readErr) != codes.NotFound {
		return status.Errorf(codes.Unknown, "could not confirm artwork write: %v", readErr)
	}
	if readErr == nil && stored.CloudinaryID == artwork.CloudinaryID && stored.Slug == artwork.Slug {
		return nil
	}
	return models.ErrSlugExists
}

// GetArtworks retrieves all artwork documents from Firestore.
func (f *FirestoreClient) GetArtworks(ctx context.Context) ([]models.Artwork, error) {
	var artworks []models.Artwork
	iter := f.client.Collection("artworks").Documents(ctx)
	defer iter.Stop()

	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}

		var artwork models.Artwork
		if err := doc.DataTo(&artwork); err != nil {
			return nil, err
		}
		if artwork.ID == "" {
			artwork.ID = doc.Ref.ID
		}
		artworks = append(artworks, artwork)
	}

	slices.SortFunc(artworks, compareArtworksDesc)
	return artworks, nil
}

// DeleteArtwork deletes an artwork document from Firestore by ID.
func (f *FirestoreClient) DeleteArtwork(ctx context.Context, id string) error {
	ref := f.client.Collection("artworks").Doc(id)
	return f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		doc, err := tx.Get(ref)
		if err != nil {
			return err
		}
		slug, _ := doc.Data()["slug"].(string)
		claim := f.slugRef(slug)
		owner, err := tx.Get(claim)
		if err == nil && owner.Data()["id"] == id {
			if err := tx.Delete(claim); err != nil {
				return err
			}
		} else if err != nil && status.Code(err) != codes.NotFound {
			return err
		}
		return tx.Delete(ref)
	})
}

// UpdateArtwork overwrites only the editable fields of an artwork document.
// Firestore returns a NotFound error if the document does not exist.
func (f *FirestoreClient) UpdateArtwork(ctx context.Context, id string, update models.ArtworkUpdate) error {
	fields := []firestore.Update{
		{Path: "title", Value: update.Title},
		{Path: "description", Value: update.Description},
		{Path: "category", Value: update.Category},
		{Path: "artwork_date", Value: update.ArtworkDate},
	}
	if update.Project != nil {
		fields = append(fields, firestore.Update{Path: "project", Value: *update.Project})
	}
	_, err := f.client.Collection("artworks").Doc(id).Update(ctx, fields)
	return err
}

// GetArtworkByID retrieves a single artwork document from Firestore by ID.
func (f *FirestoreClient) GetArtworkByID(ctx context.Context, id string) (models.Artwork, error) {
	doc, err := f.client.Collection("artworks").Doc(id).Get(ctx)
	if err != nil {
		return models.Artwork{}, err
	}
	var artwork models.Artwork
	err = doc.DataTo(&artwork)
	if artwork.ID == "" {
		artwork.ID = doc.Ref.ID
	}
	return artwork, err
}

func compareArtworksDesc(a, b models.Artwork) int {
	ta, oka := time.Parse(time.DateOnly, a.ArtworkDate)
	tb, okb := time.Parse(time.DateOnly, b.ArtworkDate)
	switch {
	case oka == nil && okb == nil:
		if !ta.Equal(tb) {
			return tb.Compare(ta)
		}
	case oka == nil:
		return -1
	case okb == nil:
		return 1
	}
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return b.CreatedAt.Compare(a.CreatedAt)
	}
	return cmp.Compare(a.ID, b.ID)
}

// ReplaceResume swaps the asset atomically so concurrent uploads each clean up
// only the asset they replaced. Older resume documents contain just the URL.
func (f *FirestoreClient) ReplaceResume(ctx context.Context, url, publicID string) (string, error) {
	ref := f.client.Collection("config").Doc("resume")
	var previous string
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		doc, err := tx.Get(ref)
		previous = ""
		if err == nil {
			previous, _ = doc.Data()["public_id"].(string)
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		return tx.Set(ref, map[string]string{"url": url, "public_id": publicID})
	})
	return previous, err
}

// GetResumeURL retrieves the resume download URL from Firestore under config/resume.
func (f *FirestoreClient) GetResumeURL(ctx context.Context) (string, error) {
	doc, err := f.client.Collection("config").Doc("resume").Get(ctx)
	if err != nil {
		return "", err
	}
	data := doc.Data()
	if url, ok := data["url"].(string); ok {
		return url, nil
	}
	return "", nil
}

func (f *FirestoreClient) Close() error { return f.client.Close() }

func (f *FirestoreClient) UpdateDimensions(ctx context.Context, id string, width, height int) error {
	_, err := f.client.Collection("artworks").Doc(id).Update(ctx, []firestore.Update{
		{Path: "width", Value: width}, {Path: "height", Value: height},
	})
	return err
}
