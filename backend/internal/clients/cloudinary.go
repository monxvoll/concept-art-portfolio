package clients

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"mime/multipart"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
)

type CloudinaryClient struct {
	cld *cloudinary.Cloudinary
}

// NewCloudinaryClient initializes a new Cloudinary client using the Cloudinary URL.
func NewCloudinaryClient(url string) (*CloudinaryClient, error) {
	cld, err := cloudinary.NewFromURL(url)
	if err != nil {
		return nil, err
	}
	return &CloudinaryClient{cld: cld}, nil
}

// UploadImage uploads a file to Cloudinary and returns its secure URL and public ID.
func (c *CloudinaryClient) UploadImage(ctx context.Context, file *multipart.FileHeader) (string, string, error) {
	return c.upload(ctx, file, uploader.UploadParams{Folder: "concept-art-portfolio", ResourceType: "image"})
}
func (c *CloudinaryClient) UploadRaw(ctx context.Context, file *multipart.FileHeader) (string, string, error) {
	return c.upload(ctx, file, uploader.UploadParams{Folder: "concept-art-portfolio", ResourceType: "raw", PublicID: uuid.NewString() + ".pdf"})
}
func (c *CloudinaryClient) upload(ctx context.Context, file *multipart.FileHeader, params uploader.UploadParams) (string, string, error) {
	f, err := file.Open()
	if err != nil {
		return "", "", err
	}
	defer f.Close()

	resp, err := c.cld.Upload.Upload(ctx, f, params)
	if err != nil {
		return "", "", err
	}

	if resp.Error.Message != "" {
		return "", "", errors.New(resp.Error.Message)
	}
	if resp.SecureURL == "" || resp.PublicID == "" {
		return "", "", errors.New("Cloudinary returned incomplete asset metadata")
	}
	return resp.SecureURL, resp.PublicID, nil
}

// DeleteImage deletes an image from Cloudinary using its public ID.
func (c *CloudinaryClient) DeleteImage(ctx context.Context, publicID string) error {
	return c.destroy(ctx, publicID, "image")
}

func (c *CloudinaryClient) DeleteRaw(ctx context.Context, publicID string) error {
	return c.destroy(ctx, publicID, "raw")
}

func (c *CloudinaryClient) destroy(ctx context.Context, publicID, resourceType string) error {
	resp, err := c.cld.Upload.Destroy(ctx, uploader.DestroyParams{
		PublicID: publicID, ResourceType: resourceType,
	})
	if err != nil {
		return err
	}
	if resp.Error.Message != "" {
		return errors.New(resp.Error.Message)
	}
	if resp.Result != "ok" && resp.Result != "not found" {
		return fmt.Errorf("unexpected Cloudinary destroy result %q", resp.Result)
	}
	return nil
}
