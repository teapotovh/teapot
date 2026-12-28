package httpsrv

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// HTTPSrvSpec is the on-disk form of HTTPSrvConfig.
type HTTPSrvSpec struct {
	Address       config.Value[string]        `toml:"address"`
	ShutdownDelay config.Value[time.Duration] `toml:"shutdown_delay"`
}

// Resolve returns the runtime HTTP server configuration.
func (c HTTPSrvSpec) Resolve() HTTPSrvConfig {
	return HTTPSrvConfig{
		Address:       c.Address.Or("0.0.0.0:8145"),
		ShutdownDelay: c.ShutdownDelay.Or(time.Second),
	}
}

// Ensure HTTPSrvSpec implements config.Resolver[HTTPSrvConfig].
var _ config.Resolver[HTTPSrvConfig] = HTTPSrvSpec{}
