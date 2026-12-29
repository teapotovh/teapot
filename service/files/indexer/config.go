package indexer

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/search"
)

// Spec is the on-disk form of Config.
type Spec struct {
	LDAP        ldap.LDAPSpec       `toml:"ldap"`
	Files       remotefiles.Spec    `toml:"files"`
	S3          s3.Spec             `toml:"s3"`
	Embed       embed.Spec          `toml:"embed"`
	Index       search.Spec         `toml:"index"`
	MaxFileSize config.Value[int64] `toml:"max_file_size"`
}

// Resolve returns the runtime indexer configuration.
func (c Spec) Resolve() Config {
	return Config{
		LDAP:        c.LDAP.Resolve(),
		Files:       c.Files.Resolve(),
		S3:          c.S3.Resolve(),
		Embed:       c.Embed.Resolve(),
		Index:       c.Index.Resolve(),
		MaxFileSize: c.MaxFileSize.Or(DefaultMaxFileSize),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}
