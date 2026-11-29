package handlers

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"backend/internal/models"
)

const imageSniffBytes = 512

var allowedImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

type ArtworkServiceInterface interface {
	CreateArtwork(ctx context.Context, artwork models.Artwork, file *multipart.FileHeader) (models.Artwork, error)
	GetArtworks(ctx context.Context) ([]models.Artwork, error)
	DeleteArtwork(ctx context.Context, id string) error
	UpdateArtwork(ctx context.Context, id string, update models.ArtworkUpdate) (models.Artwork, error)
}

type ArtworkHandler struct {
	svc ArtworkServiceInterface
}

func NewArtworkHandler(svc ArtworkServiceInterface) *ArtworkHandler {
	return &ArtworkHandler{svc: svc}
}

func (h *ArtworkHandler) CreateArtwork(c *gin.Context) {
	if !parseLimitedMultipartForm(c, MaxArtworkUploadBytes) {
		return
	}
	defer removeMultipartForm(c)

	fields := models.ArtworkUpdate{
		Title: c.PostForm("title"), Description: c.PostForm("description"), Category: c.PostForm("category"), ArtworkDate: c.PostForm("artwork_date"),
	}
	if !validateArtworkFields(c, &fields) {
		return
	}
	file, err := c.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image file is required"})
		return
	}

	ok, err := isAllowedImage(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read image file"})
		return
	}
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "image must be a JPEG, PNG, or WebP file"})
		return
	}

	id := uuid.New().String()
	artwork := models.Artwork{
		ID:          id,
		Title:       fields.Title,
		Slug:        slugify(fields.Title),
		Description: fields.Description,
		Category:    fields.Category,
		Project:     strings.TrimSpace(c.PostForm("project")),
		CreatedAt:   time.Now(),
		ArtworkDate: fields.ArtworkDate,
	}

	artwork, err = h.svc.CreateArtwork(c.Request.Context(), artwork, file)
	if err != nil {
		if errors.Is(err, models.ErrSlugExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "an artwork with this title already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create artwork"})
		return
	}

	c.JSON(http.StatusCreated, artwork)
}

func (h *ArtworkHandler) GetArtworks(c *gin.Context) {
	artworks, err := h.svc.GetArtworks(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get artworks"})
		return
	}
	// Return an empty array instead of null if there are no artworks
	if artworks == nil {
		artworks = []models.Artwork{}
	}
	c.JSON(http.StatusOK, artworks)
}

// isNotFound reports whether err means the artwork does not exist
// (Firestore gRPC NotFound, or a plain "not found" error from lower layers).
func isNotFound(err error) bool {
	return status.Code(err) == codes.NotFound || strings.Contains(strings.ToLower(err.Error()), "not found")
}

func (h *ArtworkHandler) DeleteArtwork(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "artwork id is required"})
		return
	}

	err := h.svc.DeleteArtwork(c.Request.Context(), id)
	if err != nil {
		if isNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "artwork not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete artwork"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "artwork deleted"})
}

func (h *ArtworkHandler) UpdateArtwork(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "artwork id is required"})
		return
	}

	if c.Request.ContentLength > MaxJSONBodyBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
		return
	}
	if c.Request.Body != nil {
		c.Request.Body = http.MaxBytesReader(unwrapResponseWriter(c.Writer), c.Request.Body, MaxJSONBodyBytes)
	}

	var update models.ArtworkUpdate
	if err := c.ShouldBindJSON(&update); err != nil {
		if isRequestTooLarge(err) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}

	if !validateArtworkFields(c, &update) {
		return
	}

	artwork, err := h.svc.UpdateArtwork(c.Request.Context(), id, update)
	if err != nil {
		if isNotFound(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "artwork not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update artwork"})
		return
	}

	c.JSON(http.StatusOK, artwork)
}

// isAllowedImage reports whether the uploaded file's leading bytes match an
// allowed raster image content type (JPEG, PNG, or WebP) as detected by
// http.DetectContentType.
func isAllowedImage(file *multipart.FileHeader) (bool, error) {
	f, err := file.Open()
	if err != nil {
		return false, err
	}
	defer f.Close()

	header := make([]byte, imageSniffBytes)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	if n == 0 {
		return false, nil
	}

	contentType := http.DetectContentType(header[:n])
	return allowedImageTypes[contentType], nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = norm.NFD.String(s)

	var b strings.Builder
	var lastDash bool
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteRune('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func validateArtworkFields(c *gin.Context, update *models.ArtworkUpdate) bool {
	if update.Project != nil {
		*update.Project = strings.TrimSpace(*update.Project)
	}
	update.Title = strings.TrimSpace(update.Title)
	update.Description = strings.TrimSpace(update.Description)
	update.Category = strings.TrimSpace(update.Category)
	update.ArtworkDate = strings.TrimSpace(update.ArtworkDate)

	if update.Title == "" || update.Description == "" || update.Category == "" || update.ArtworkDate == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title, description, category, and artwork_date are required"})
		return false
	}

	if slugify(update.Title) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title must contain a letter or number"})
		return false
	}
	if _, err := time.Parse(time.DateOnly, update.ArtworkDate); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "artwork_date must be a valid date in YYYY-MM-DD format"})
		return false
	}
	return true
}
