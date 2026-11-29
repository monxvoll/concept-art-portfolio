package services

import (
	"backend/internal/models"
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A canceled or lost commit response can arrive after Firestore published the
// document. Delete the new asset only on a definitive database rejection.
func rollbackUpload(ctx context.Context, publicID string, saveErr error, remove func(context.Context, string) error) {
	if !errors.Is(saveErr, models.ErrSlugExists) {
		switch status.Code(saveErr) {
		case codes.InvalidArgument, codes.FailedPrecondition, codes.AlreadyExists, codes.Aborted, codes.PermissionDenied, codes.Unauthenticated, codes.NotFound, codes.ResourceExhausted:
		default:
			slog.Error("retained upload after uncertain database commit", "publicID", publicID, "error", saveErr)
			return
		}
	}
	cleanup, cancel := cleanupContext(ctx)
	defer cancel()
	if err := remove(cleanup, publicID); err != nil {
		slog.Error("failed to roll back rejected upload", "publicID", publicID, "error", err)
	}
}

// Cleanup must finish even if the client disconnected after the upload.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}
