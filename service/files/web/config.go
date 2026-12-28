package web

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

// WebSpec is the on-disk form of WebConfig.
type WebSpec struct {
	HTTPLog    httplog.HTTPLogSpec       `toml:"http_log"`
	WebHandler webhandler.WebHandlerSpec `toml:"web_handler"`
	WebAuth    webauth.WebAuthSpec       `toml:"web_auth"`
}

// Resolve returns the runtime files web configuration.
func (c WebSpec) Resolve() WebConfig {
	c.WebAuth.JWTAuth.Issuer = c.WebAuth.JWTAuth.Issuer.WithDefault("files/web")

	return WebConfig{
		HTTPLog:    c.HTTPLog.Resolve(),
		WebHandler: c.WebHandler.Resolve(),
		WebAuth:    c.WebAuth.Resolve(),
	}
}

// Ensure WebSpec implements config.Resolver[WebConfig].
var _ config.Resolver[WebConfig] = WebSpec{}
