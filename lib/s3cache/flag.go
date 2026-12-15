package s3cache

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/s3"
)

// ConfigFlagSet returns the flags for an S3 cache config.
func ConfigFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("s3cache", flag.ExitOnError)

	s3FS, getS3Config := s3.ConfigFlagSet()
	fs.AddFlagSet(s3FS)

	path := fs.String("s3cache-path", "/s3cache", "the path where the S3 data is cached")

	return fs, func() Config {
		return Config{
			S3:   getS3Config(),
			Path: *path,
		}
	}
}
