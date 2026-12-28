package files

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/service/files/store"
)

// FilesSpec is the on-disk form of FilesConfig.
type FilesSpec struct {
	Store store.Spec    `toml:"store"`
	LDAP  ldap.LDAPSpec `toml:"ldap"`
}

// Resolve returns the runtime files configuration.
func (c FilesSpec) Resolve() FilesConfig {
	return FilesConfig{
		Store: c.Store.Resolve(),
		LDAP:  c.LDAP.Resolve(),
	}
}

// Ensure FilesSpec implements config.Resolver[FilesConfig].
var _ config.Resolver[FilesConfig] = FilesSpec{}
