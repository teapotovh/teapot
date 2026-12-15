package store

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/s3cache"
)

const defaultQuota = 8 << 30

// StoreFlagSet registers the store flags.
func StoreFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("files/store", flag.ExitOnError)

	psqlURL := fs.String("files-store-psql-url", "", "PostgreSQL connection string for the file store")
	quota := fs.Int64("files-store-quota", defaultQuota, "maximum bytes each user can store, 0 for no limit")

	s3FS, getS3Config := s3cache.ConfigFlagSet()
	fs.AddFlagSet(s3FS)

	return fs, func() Config {
		return Config{
			URL:   *psqlURL,
			S3:    getS3Config(),
			Quota: *quota,
		}
	}
}
