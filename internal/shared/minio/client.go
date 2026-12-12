package minioutil

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"insta-go/config"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Client wraps MinIO S3 operations for presigned uploads, verification, and public URL building.
type Client struct {
	internal      *minio.Client
	presign       *minio.Client
	bucket        string
	publicBaseURL string
}

// NewClient initializes MinIO clients (internal for StatObject, public for browser-facing presign URLs).
func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	if cfg.MinIOEndpoint == "" {
		return nil, fmt.Errorf("minio: MINIO_ENDPOINT is required")
	}

	internal, err := minio.New(cfg.MinIOEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
		Secure: cfg.MinIOUseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("init minio internal client: %w", err)
	}

	publicEndpoint := cfg.MinIOPublicEndpoint
	if publicEndpoint == "" {
		publicEndpoint = cfg.MinIOEndpoint
	}

	presign := internal
	if publicEndpoint != cfg.MinIOEndpoint {
		presign, err = minio.New(publicEndpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
			Secure: cfg.MinIOUseSSL,
		})
		if err != nil {
			return nil, fmt.Errorf("init minio presign client: %w", err)
		}
	}

	scheme := "http"
	if cfg.MinIOUseSSL {
		scheme = "https"
	}

	c := &Client{
		internal:      internal,
		presign:       presign,
		bucket:        cfg.MinIOBucket,
		publicBaseURL: fmt.Sprintf("%s://%s/%s", scheme, strings.TrimRight(publicEndpoint, "/"), cfg.MinIOBucket),
	}

	bucketCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.ensureBucket(bucketCtx); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) ensureBucket(ctx context.Context) error {
	exists, err := c.internal.BucketExists(ctx, c.bucket)
	if err != nil {
		return fmt.Errorf("check minio bucket %s: %w", c.bucket, err)
	}
	if exists {
		return nil
	}

	if err := c.internal.MakeBucket(ctx, c.bucket, minio.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("create minio bucket %s: %w", c.bucket, err)
	}

	// Allow public object reads for direct browser <img> / <video> playback.
	policy := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`, c.bucket)
	if err := c.internal.SetBucketPolicy(ctx, c.bucket, policy); err != nil {
		return fmt.Errorf("set minio bucket policy: %w", err)
	}
	return nil
}

// PresignPut generates a short-lived Presigned PUT URL usable directly from the browser.
func (c *Client) PresignPut(ctx context.Context, objectKey string, ttl time.Duration) (string, error) {
	u, err := c.presign.PresignedPutObject(ctx, c.bucket, objectKey, ttl)
	if err != nil {
		return "", fmt.Errorf("presign put %s: %w", objectKey, err)
	}
	return u.String(), nil
}

// StatObject verifies an object exists in MinIO and returns its metadata (including byte size).
func (c *Client) StatObject(ctx context.Context, objectKey string) (minio.ObjectInfo, error) {
	info, err := c.internal.StatObject(ctx, c.bucket, objectKey, minio.StatObjectOptions{})
	if err != nil {
		return minio.ObjectInfo{}, fmt.Errorf("stat object %s: %w", objectKey, err)
	}
	return info, nil
}

// PublicURL builds a stable browser-accessible URL for an object key.
func (c *Client) PublicURL(objectKey string) string {
	if objectKey == "" {
		return ""
	}
	escaped := strings.Split(strings.TrimLeft(objectKey, "/"), "/")
	for i, seg := range escaped {
		escaped[i] = url.PathEscape(seg)
	}
	return c.publicBaseURL + "/" + strings.Join(escaped, "/")
}

// DownloadFile fetches objectKey from MinIO to a local destination path.
func (c *Client) DownloadFile(ctx context.Context, objectKey, destPath string) error {
	if err := c.internal.FGetObject(ctx, c.bucket, objectKey, destPath, minio.GetObjectOptions{}); err != nil {
		return fmt.Errorf("download object %s: %w", objectKey, err)
	}
	return nil
}

// UploadFile uploads a local file to objectKey in MinIO.
func (c *Client) UploadFile(ctx context.Context, objectKey, srcPath, contentType string) error {
	if _, err := c.internal.FPutObject(ctx, c.bucket, objectKey, srcPath, minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return fmt.Errorf("upload object %s: %w", objectKey, err)
	}
	return nil
}
