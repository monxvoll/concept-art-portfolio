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
	"strings"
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

	// Lightweight health check for Render and uptime monitors (no disk or Firestore reads).
	registerHealthRoutes(r)

	// Serves the frontend directly at "/" while keeping "/api" isolated.
	dir, err := frontendDirectory(cfg.FrontendDir)
	if err != nil {
		return err
	}
	registerFrontendRoutes(r, dir)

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

func registerHealthRoutes(r *gin.Engine) {
	healthz := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if c.Request.Method == http.MethodHead {
			c.Header("Content-Type", "application/json; charset=utf-8")
			c.Status(http.StatusOK)
			return
		}
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(`{"status":"ok"}`))
	}
	r.GET("/healthz", healthz)
	r.HEAD("/healthz", healthz)
}

func registerFrontendRoutes(r *gin.Engine, dir string) {
	fs := http.Dir(dir)
	fileServer := http.FileServer(fs)

	serveDefaultAPIURL := func(c *gin.Context) {
		if c.Request.Method == http.MethodHead {
			c.Header("Content-Type", "text/javascript; charset=utf-8")
			c.Status(http.StatusOK)
			return
		}
		c.Data(http.StatusOK, "text/javascript; charset=utf-8", []byte("export const defaultApiUrl = '/api';"))
	}
	r.GET("/js/defaultApiUrl.js", serveDefaultAPIURL)
	r.HEAD("/js/defaultApiUrl.js", serveDefaultAPIURL)

	serveIndex := func(c *gin.Context) {
		fileServer.ServeHTTP(c.Writer, c.Request)
	}
	r.GET("/", serveIndex)
	r.HEAD("/", serveIndex)

	redirectLegacyFrontend := func(c *gin.Context) {
		trimmed := strings.TrimLeft(c.Param("filepath"), "/")
		dest := "/" + trimmed
		if trimmed == "index.html" {
			dest = "/"
		}
		if c.Request.URL.RawQuery != "" {
			dest += "?" + c.Request.URL.RawQuery
		}
		c.Redirect(http.StatusTemporaryRedirect, dest)
	}
	r.GET("/frontend", redirectLegacyFrontend)
	r.HEAD("/frontend", redirectLegacyFrontend)
	r.GET("/frontend/*filepath", redirectLegacyFrontend)
	r.HEAD("/frontend/*filepath", redirectLegacyFrontend)

	r.NoRoute(func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			return
		}
		reqPath := c.Request.URL.Path
		if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") {
			return
		}
		for _, segment := range strings.Split(reqPath, "/") {
			if strings.HasPrefix(segment, ".") {
				return
			}
		}
		f, err := fs.Open(reqPath)
		if err != nil {
			return
		}
		stat, err := f.Stat()
		_ = f.Close()
		if err != nil || stat.IsDir() {
			return
		}
		c.Status(http.StatusOK)
		fileServer.ServeHTTP(c.Writer, c.Request)
	})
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
