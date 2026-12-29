package httphandler

import "github.com/teapotovh/teapot/lib/config"

// HTTPHandlerSpec is the on-disk form of HTTPHandlerConfig.
type HTTPHandlerSpec struct {
	Contact config.Value[string] `toml:"contact"`
}

// Resolve returns the runtime HTTP handler configuration.
func (c HTTPHandlerSpec) Resolve() HTTPHandlerConfig {
	return HTTPHandlerConfig{Contact: c.Contact.Or("root@teapot.ovh")}
}

// Ensure HTTPHandlerSpec implements config.Resolver[HTTPHandlerConfig].
var _ config.Resolver[HTTPHandlerConfig] = HTTPHandlerSpec{}
