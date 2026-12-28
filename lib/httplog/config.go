package httplog

import "github.com/teapotovh/teapot/lib/config"

// HTTPLogSpec is the on-disk form of HTTPLogConfig.
type HTTPLogSpec struct {
	Level  config.Value[string] `toml:"level"`
	Ignore config.Value[string] `toml:"ignore"`
}

// Resolve returns the runtime HTTP log configuration.
func (c HTTPLogSpec) Resolve() HTTPLogConfig {
	return HTTPLogConfig{
		Level:  c.Level.Or("debug"),
		Ignore: c.Ignore.Or("(static|favicon)"),
	}
}

// Ensure HTTPLogSpec implements config.Resolver[HTTPLogConfig].
var _ config.Resolver[HTTPLogConfig] = HTTPLogSpec{}
