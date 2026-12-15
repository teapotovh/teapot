package s3

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Config configures an S3 bucket.
type Config struct {
	// URL is the S3 endpoint with optional credentials.
	URL string
	// Region is the S3 region.
	Region string
	// Bucket is the bucket name.
	Bucket string
}

// NewClient creates an S3 client. A nil transport uses the default transport.
func NewClient(config Config, transport http.RoundTripper) (*minio.Client, error) {
	u, err := url.Parse(config.URL)
	if err != nil {
		return nil, fmt.Errorf("error while parsing the S3 URL: %w", err)
	}

	key := u.User.Username()
	secret, _ := u.User.Password()

	if transport == nil {
		transport = http.DefaultTransport
	}

	client, err := minio.New(u.Host, &minio.Options{
		Creds:     credentials.NewStaticV4(key, secret, ""),
		Secure:    u.Scheme == "https",
		Region:    config.Region,
		Transport: transport,
	})
	if err != nil {
		return nil, fmt.Errorf("error while creating the S3 client: %w", err)
	}

	return client, nil
}
