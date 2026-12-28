package alertmanager

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/httplog"
)

// AlertManagerSpec is the on-disk form of AlertManagerConfig.
type AlertManagerSpec struct {
	HTTPLog     httplog.HTTPLogSpec         `toml:"http_log"`
	HTTPHandler httphandler.HTTPHandlerSpec `toml:"http_handler"`
}

// Resolve returns the runtime alert manager configuration.
func (c AlertManagerSpec) Resolve() AlertManagerConfig {
	return AlertManagerConfig{
		HTTPLog:     c.HTTPLog.Resolve(),
		HTTPHandler: c.HTTPHandler.Resolve(),
	}
}

// Ensure AlertManagerSpec implements config.Resolver[AlertManagerConfig].
var _ config.Resolver[AlertManagerConfig] = AlertManagerSpec{}
