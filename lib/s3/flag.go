package s3

import (
	flag "github.com/spf13/pflag"
)

// ConfigFlagSet returns the flags for an S3 config.
func ConfigFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("s3", flag.ExitOnError)

	url := fs.String("s3-url", "", "S3 endpoint with optional credentials")
	region := fs.String("s3-region", "garage", "S3 region")
	bucket := fs.String("s3-bucket", "", "S3 bucket name")

	return fs, func() Config {
		return Config{
			URL:    *url,
			Region: *region,
			Bucket: *bucket,
		}
	}
}
