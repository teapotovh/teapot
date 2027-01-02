package alertmanager

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/httplog"
)

// AlertManagerSpec is the on-disk form of AlertManagerConfig.
type AlertManagerSpec struct {
	HTTPLog           httplog.HTTPLogSpec         `toml:"http_log"`
	HTTPHandler       httphandler.HTTPHandlerSpec `toml:"http_handler"`
	GrafanaURL        config.Value[string]        `toml:"grafana_url"`
	GrafanaDatasource config.Value[string]        `toml:"grafana_datasource"`
}

// Resolve returns the runtime alert manager configuration.
func (c AlertManagerSpec) Resolve() AlertManagerConfig {
	return AlertManagerConfig{
		HTTPLog:           c.HTTPLog.Resolve(),
		HTTPHandler:       c.HTTPHandler.Resolve(),
		GrafanaURL:        c.GrafanaURL.Or("https://grafana.teapot.ovh"),
		GrafanaDatasource: c.GrafanaDatasource.Or(""),
	}
}

// Ensure AlertManagerSpec implements config.Resolver[AlertManagerConfig].
var _ config.Resolver[AlertManagerConfig] = AlertManagerSpec{}
