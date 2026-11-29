// Backfill missing dimensions for already-uploaded artwork.
package main

import (
	"backend/internal/clients"
	"backend/internal/config"
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := backfill(ctx); err != nil {
		log.Fatal(err)
	}
}
func backfill(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store, err := clients.NewCloudinaryClient(cfg.CloudinaryURL)
	if err != nil {
		return err
	}
	db, err := clients.NewFirestoreClient(ctx, cfg.FirebaseProjectID)
	if err != nil {
		return err
	}
	defer db.Close()
	artworks, err := db.GetArtworks(ctx)
	if err != nil {
		return err
	}
	failed := 0
	for _, art := range artworks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if art.Width > 0 && art.Height > 0 {
			continue
		}
		if art.CloudinaryID == "" {
			log.Printf("%s: missing cloudinary_id", art.ID)
			failed++
			continue
		}
		width, height, err := store.ImageDimensions(ctx, art.CloudinaryID)
		if err == nil {
			err = db.UpdateDimensions(ctx, art.ID, width, height)
		}
		if err != nil {
			log.Printf("%s: %v", art.ID, err)
			failed++
			continue
		}
		log.Printf("%s: saved %dx%d", art.ID, width, height)
	}
	if failed > 0 {
		return fmt.Errorf("failed to backfill %d artworks", failed)
	}
	return nil
}
