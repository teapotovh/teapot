package externalip

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// ExternalIPSpec is the on-disk form of ExternalIPConfig.
type ExternalIPSpec struct {
	Server     config.Value[string]        `toml:"server"`
	RetryDelay config.Value[time.Duration] `toml:"retry_delay"`
	MaxRetries config.Value[uint64]        `toml:"max_retries"`
	Interval   config.Value[time.Duration] `toml:"interval"`
}

// Resolve returns the runtime external IP configuration.
func (c ExternalIPSpec) Resolve() ExternalIPConfig {
	return ExternalIPConfig{
		Server:     c.Server.Or("https://api4.ipify.org"),
		RetryDelay: c.RetryDelay.Or(2 * time.Second),
		MaxRetries: c.MaxRetries.Or(7),
		Interval:   c.Interval.Or(30 * time.Second),
	}
}

// Ensure ExternalIPSpec implements config.Resolver[ExternalIPConfig].
var _ config.Resolver[ExternalIPConfig] = ExternalIPSpec{}
