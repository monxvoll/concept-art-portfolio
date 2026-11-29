package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const pdfMagic = "%PDF-"

type ResumeServiceInterface interface {
	UploadResume(ctx context.Context, file *multipart.FileHeader) (string, error)
	GetResumeURL(ctx context.Context) (string, error)
}

type ResumeHandler struct {
	svc ResumeServiceInterface
}

func NewResumeHandler(svc ResumeServiceInterface) *ResumeHandler {
	return &ResumeHandler{svc: svc}
}

func (h *ResumeHandler) UploadResume(c *gin.Context) {
	if !parseLimitedMultipartForm(c, MaxResumeUploadBytes) {
		return
	}
	defer removeMultipartForm(c)

	file, err := c.FormFile("resume")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "resume file is required"})
		return
	}

	ok, err := isPDF(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read resume file"})
		return
	}
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "resume must be a PDF file"})
		return
	}

	url, err := h.svc.UploadResume(c.Request.Context(), file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to upload resume"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"url": url})
}

func (h *ResumeHandler) GetResume(c *gin.Context) {
	url, err := h.svc.GetResumeURL(c.Request.Context())
	if err != nil && !isNotFound(err) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load resume"})
		return
	}
	if err != nil || strings.TrimSpace(url) == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "resume not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": url})
}

// isPDF reports whether the uploaded file has a .pdf extension and
// contains the PDF header and a complete final cross-reference trailer.
func isPDF(file *multipart.FileHeader) (bool, error) {
	if !strings.EqualFold(filepath.Ext(file.Filename), ".pdf") {
		return false, nil
	}

	f, err := file.Open()
	if err != nil {
		return false, err
	}
	defer f.Close()

	header := make([]byte, len(pdfMagic))
	if _, err := io.ReadFull(f, header); err != nil {
		// Files shorter than the magic header are not PDFs.
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, err
	}
	if string(header) != pdfMagic {
		return false, nil
	}
	// Both classic xref tables and xref streams end with this trailer.
	tail := make([]byte, min(file.Size, 1024))
	if _, err := f.ReadAt(tail, file.Size-int64(len(tail))); err != nil {
		return false, err
	}
	fields := bytes.Fields(tail)
	n := len(fields)
	if n < 3 || string(fields[n-1]) != "%%EOF" || string(fields[n-3]) != "startxref" {
		return false, nil
	}
	offset, err := strconv.ParseInt(string(fields[n-2]), 10, 64)
	return err == nil && offset >= int64(len(pdfMagic)) && offset < file.Size, nil
}
