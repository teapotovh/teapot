package webhandler

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httphandler"
	"github.com/teapotovh/teapot/lib/ui"
)

// WebHandlerSpec is the on-disk form of WebHandlerConfig.
type WebHandlerSpec struct {
	HTTPHandler httphandler.HTTPHandlerSpec `toml:"http_handler"`
	Renderer    ui.RendererSpec             `toml:"renderer"`
}

// Resolve returns the runtime web handler configuration.
func (c WebHandlerSpec) Resolve() WebHandlerConfig {
	return WebHandlerConfig{
		HTTPHandler: c.HTTPHandler.Resolve(),
		Renderer:    c.Renderer.Resolve(),
	}
}

// Ensure WebHandlerSpec implements config.Resolver[WebHandlerConfig].
var _ config.Resolver[WebHandlerConfig] = WebHandlerSpec{}
