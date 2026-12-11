package clients

import (
	"context"
	"errors"
	"fmt"

	"mime/multipart"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/admin"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/google/uuid"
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
func (c *CloudinaryClient) UploadImage(ctx context.Context, file *multipart.FileHeader) (UploadResult, error) {
	return c.upload(ctx, file, uploader.UploadParams{Folder: "concept-art-portfolio", ResourceType: "image"})
}
func (c *CloudinaryClient) UploadRaw(ctx context.Context, file *multipart.FileHeader) (string, string, error) {
	result, err := c.upload(ctx, file, uploader.UploadParams{Folder: "concept-art-portfolio", ResourceType: "raw", PublicID: uuid.NewString() + ".pdf"})
	return result.URL, result.PublicID, err
}
func (c *CloudinaryClient) upload(ctx context.Context, file *multipart.FileHeader, params uploader.UploadParams) (UploadResult, error) {
	f, err := file.Open()
	if err != nil {
		return UploadResult{}, err
	}
	defer f.Close()

	resp, err := c.cld.Upload.Upload(ctx, f, params)
	if err != nil {
		return UploadResult{}, err
	}

	if resp.Error.Message != "" {
		return UploadResult{}, errors.New(resp.Error.Message)
	}
	if resp.SecureURL == "" || resp.PublicID == "" {
		return UploadResult{}, errors.New("Cloudinary returned incomplete asset metadata")
	}
	return UploadResult{URL: resp.SecureURL, PublicID: resp.PublicID, Width: resp.Width, Height: resp.Height}, nil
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

func (c *CloudinaryClient) ImageDimensions(ctx context.Context, publicID string) (int, int, error) {
	asset, err := c.cld.Admin.Asset(ctx, admin.AssetParams{AssetType: "image", DeliveryType: "upload", PublicID: publicID})
	if err != nil {
		return 0, 0, err
	}
	if asset.Error.Message != "" {
		return 0, 0, errors.New(asset.Error.Message)
	}
	if asset.Width <= 0 || asset.Height <= 0 {
		return 0, 0, errors.New("missing Cloudinary image dimensions")
	}
	return asset.Width, asset.Height, nil
}
