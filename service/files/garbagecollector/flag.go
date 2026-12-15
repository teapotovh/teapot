package garbagecollector

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/s3"
)

// GarbageCollectorFlagSet returns the flags for a garbage collector config.
func GarbageCollectorFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("files/garbagecollector", flag.ExitOnError)

	url := fs.String("files-garbagecollector-psql-url", "", "PostgreSQL connection string")
	gracePeriod := fs.Duration(
		"files-garbagecollector-grace-period",
		DefaultGracePeriod,
		"minimum object age before deletion",
	)

	s3FS, getS3Config := s3.ConfigFlagSet()
	fs.AddFlagSet(s3FS)

	return fs, func() Config {
		return Config{
			URL:         *url,
			S3:          getS3Config(),
			GracePeriod: *gracePeriod,
		}
	}
}
