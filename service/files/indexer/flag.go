package indexer

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/search"
)

// IndexerFlagSet returns the flags for an indexer config.
func IndexerFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("files/indexer", flag.ExitOnError)

	ldapFS, getLDAPConfig := ldap.LDAPFlagSet()
	fs.AddFlagSet(ldapFS)

	filesFS, getFilesConfig := remotefiles.RemoteFilesFlagSet()
	fs.AddFlagSet(filesFS)

	embedFS, getEmbedConfig := embed.EmbedFlagSet()
	fs.AddFlagSet(embedFS)

	indexFS, getIndexConfig := search.IndexerFlagSet()
	fs.AddFlagSet(indexFS)

	s3FS, getS3Config := s3.ConfigFlagSet()
	fs.AddFlagSet(s3FS)

	maxFileSize := fs.Int64(
		"files-indexer-max-file-size",
		DefaultMaxFileSize,
		"maximum size in bytes of a file to index",
	)

	return fs, func() Config {
		return Config{
			LDAP:        getLDAPConfig(),
			Files:       getFilesConfig(),
			S3:          getS3Config(),
			Embed:       getEmbedConfig(),
			Index:       getIndexConfig(),
			MaxFileSize: *maxFileSize,
		}
	}
}
