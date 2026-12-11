package clients_test

import (
	"errors"
	"os"
	"testing"

	"backend/internal/models"
	"github.com/google/uuid"

	"backend/internal/clients"
)

// We verify that the FirestoreClient struct complies with the DatabaseClient interface
func TestFirestoreClient_ImplementsDatabaseClient(t *testing.T) {
	// This will fail to compile if FirestoreClient does not exist or doesn't implement the interface.
	var _ clients.DatabaseClient = (*clients.FirestoreClient)(nil)
}

func TestSaveArtwork_ReplayedCreate(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	db, err := clients.NewFirestoreClient(t.Context(), "portfolio-test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	art := models.Artwork{ID: uuid.NewString(), Slug: uuid.NewString(), CloudinaryID: "original"}
	if err := db.SaveArtwork(t.Context(), art); err != nil {
		t.Fatal(err)
	}
	defer db.DeleteArtwork(t.Context(), art.ID)
	if err := db.SaveArtwork(t.Context(), art); err != nil {
		t.Fatalf("replay: %v", err)
	}
	art.ID = uuid.NewString()
	art.CloudinaryID = "competing-upload"
	if err := db.SaveArtwork(t.Context(), art); !errors.Is(err, models.ErrSlugExists) {
		t.Fatalf("competing create: %v", err)
	}
}
