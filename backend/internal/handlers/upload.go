package handlers

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	// MaxArtworkUploadBytes is the maximum allowed HTTP body size for
	// POST /api/artworks (10 MiB). It matches Cloudinary's Free plan image
	// limit, so any image that fits in the request is accepted by Cloudinary.
	MaxArtworkUploadBytes int64 = 10 << 20

	// MaxResumeUploadBytes is the maximum allowed HTTP body size for
	// POST /api/resume (10 MiB).
	MaxResumeUploadBytes int64 = 10 << 20

	// MaxJSONBodyBytes is the maximum allowed HTTP body size for JSON
	// mutation requests such as PUT /api/artworks/:id (1 MiB).
	MaxJSONBodyBytes int64 = 1 << 20
)

// isRequestTooLarge reports whether err indicates that the request body
// exceeded the configured maximum size.
func isRequestTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.As(err, &maxBytesErr) || errors.Is(err, multipart.ErrMessageTooLarge)
}

// parseLimitedMultipartForm enforces maxBytes on the request body and parses
// the multipart form before any field is read (c.PostForm silently swallows
// parse errors). On failure it writes 413 or 400 and returns false.
func parseLimitedMultipartForm(c *gin.Context, maxBytes int64) bool {
	if c.Request.ContentLength > maxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
		return false
	}
	if c.Request.Body != nil {
		c.Request.Body = http.MaxBytesReader(unwrapResponseWriter(c.Writer), c.Request.Body, maxBytes)
	}

	if _, err := c.MultipartForm(); err != nil {
		if isRequestTooLarge(err) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return false
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid multipart form"})
		return false
	}
	return true
}

// removeMultipartForm deletes any temporary files written to disk during
// multipart parsing. Safe to call multiple times or when no form was parsed.
func removeMultipartForm(c *gin.Context) {
	if c.Request != nil && c.Request.MultipartForm != nil {
		_ = c.Request.MultipartForm.RemoveAll()
	}
}

func unwrapResponseWriter(w http.ResponseWriter) http.ResponseWriter {
	for w != nil {
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		next := u.Unwrap()
		if next == nil {
			break
		}
		w = next
	}
	return w
}
