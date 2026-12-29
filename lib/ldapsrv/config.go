package ldapsrv

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// LDAPSrvSpec is the on-disk form of LDAPSrvConfig.
type LDAPSrvSpec struct {
	Address       config.Value[string]        `toml:"address"`
	ShutdownDelay config.Value[time.Duration] `toml:"shutdown_delay"`
	ReadTimeout   config.Value[time.Duration] `toml:"read_timeout"`
	WriteTimeout  config.Value[time.Duration] `toml:"write_timeout"`
}

// Resolve returns the runtime LDAP server configuration.
func (c LDAPSrvSpec) Resolve() LDAPSrvConfig {
	return LDAPSrvConfig{
		Address:       c.Address.Or("0.0.0.0:1389"),
		ShutdownDelay: c.ShutdownDelay.Or(time.Second),
		ReadTimeout:   c.ReadTimeout.Or(0),
		WriteTimeout:  c.WriteTimeout.Or(0),
	}
}

// Ensure LDAPSrvSpec implements config.Resolver[LDAPSrvConfig].
var _ config.Resolver[LDAPSrvConfig] = LDAPSrvSpec{}
