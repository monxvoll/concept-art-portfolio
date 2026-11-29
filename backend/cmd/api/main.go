package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	firebase "firebase.google.com/go/v4"
	"github.com/gin-gonic/gin"

	"backend/internal/clients"
	"backend/internal/config"
	"backend/internal/handlers"
	"backend/internal/middleware"
	"backend/internal/services"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Init Cloudinary
	storageClient, err := clients.NewCloudinaryClient(cfg.CloudinaryURL)
	if err != nil {
		return fmt.Errorf("failed to init cloudinary: %w", err)
	}

	// Init Firestore
	dbClient, err := clients.NewFirestoreClient(ctx, cfg.FirebaseProjectID)
	if err != nil {
		return fmt.Errorf("failed to init firestore: %w", err)
	}

	defer dbClient.Close()

	// Init Firebase Auth for Middleware.
	// Fail fast: never start the server with protected routes left unprotected.
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: cfg.FirebaseProjectID})
	if err != nil {
		return fmt.Errorf("failed to init firebase app: %w", err)
	}
	authClient, err := app.Auth(ctx)
	if err != nil {
		return fmt.Errorf("failed to init firebase auth: %w", err)
	}
	authMiddleware := middleware.FirebaseAuth(authClient, cfg.AdminUID)

	// Wire up layers
	artworkSvc := services.NewArtworkService(storageClient, dbClient)
	artworkHandler := handlers.NewArtworkHandler(artworkSvc)

	resumeSvc := services.NewResumeService(storageClient, dbClient)
	resumeHandler := handlers.NewResumeHandler(resumeSvc)

	r := gin.Default()
	if err := r.SetTrustedProxies(nil); err != nil {
		return err
	}
	// Buffer up to 8 MiB of multipart uploads in RAM before spilling to temp files.
	r.MaxMultipartMemory = 8 << 20

	// CORS: only the configured frontend origin may call the API
	r.Use(middleware.CORS(cfg.FrontendOrigin))

	// Serves the entire frontend folder under "/frontend"
	dir, err := frontendDirectory(cfg.FrontendDir)
	if err != nil {
		return err
	}
	frontend := r.Group("/frontend", func(c *gin.Context) {
		if c.Param("filepath") == "/js/defaultApiUrl.js" {
			c.Data(http.StatusOK, "text/javascript; charset=utf-8", []byte("export const defaultApiUrl = '/api';"))
			c.Abort()
		}
	})
	frontend.StaticFS("/", http.Dir(dir))
	r.GET("/", func(c *gin.Context) {
		dest := "/frontend/"
		if c.Request.URL.RawQuery != "" {
			dest += "?" + c.Request.URL.RawQuery
		}
		c.Redirect(http.StatusTemporaryRedirect, dest)
	})

	// Routes
	api := r.Group("/api")

	// Public routes
	api.GET("/artworks", artworkHandler.GetArtworks)
	api.GET("/resume", resumeHandler.GetResume)

	// Protected routes
	protected := api.Group("/")
	protected.Use(authMiddleware)
	{
		protected.GET("/admin/session", func(c *gin.Context) { c.Status(http.StatusNoContent) })
		protected.POST("/artworks", middleware.MaxBodySize(handlers.MaxArtworkUploadBytes), artworkHandler.CreateArtwork)
		protected.PUT("/artworks/:id", middleware.MaxBodySize(handlers.MaxJSONBodyBytes), artworkHandler.UpdateArtwork)
		protected.DELETE("/artworks/:id", artworkHandler.DeleteArtwork)
		protected.POST("/resume", middleware.MaxBodySize(handlers.MaxResumeUploadBytes), resumeHandler.UploadResume)
	}

	server := &http.Server{Addr: ":" + cfg.Port, Handler: r, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	stopCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		return err
	case <-stopCtx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func frontendDirectory(configured string) (string, error) {
	candidates := []string{"frontend", "../frontend"}
	if configured != "" {
		candidates = []string{configured}
	}
	for _, dir := range candidates {
		if stat, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && stat.Mode().IsRegular() {
			return filepath.Abs(dir)
		}
	}
	return "", fmt.Errorf("frontend index.html missing in %v (set FRONTEND_DIR)", candidates)
}
