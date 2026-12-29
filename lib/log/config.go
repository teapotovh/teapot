package log

import "github.com/teapotovh/teapot/lib/config"

// LogSpec is the on-disk form of LogConfig.
type LogSpec struct {
	Level  config.Value[string] `toml:"level"`
	Format config.Value[string] `toml:"format"`
}

// Resolve returns the runtime log configuration.
func (c LogSpec) Resolve() LogConfig {
	return LogConfig{
		Level:  c.Level.Or("info"),
		Format: c.Format.Or("text"),
	}
}

// Ensure LogSpec implements config.Resolver[LogConfig].
var _ config.Resolver[LogConfig] = LogSpec{}
