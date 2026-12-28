package observability

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// ObservabilitySpec is the on-disk form of ObservabilityConfig.
type ObservabilitySpec struct {
	Address config.Value[string]     `toml:"address"`
	Tracing ObservabilityTracingSpec `toml:"tracing"`
}

// Resolve returns the runtime observability configuration.
func (c ObservabilitySpec) Resolve() ObservabilityConfig {
	return ObservabilityConfig{
		Address: c.Address.Or("0.0.0.0:8146"),
		Tracing: c.Tracing.Resolve(),
	}
}

// ObservabilityTracingSpec is the on-disk form of ObservabilityTracingConfig.
type ObservabilityTracingSpec struct {
	Endpoint       config.Value[string]        `toml:"endpoint"`
	ServiceName    config.Value[string]        `toml:"service_name"`
	SampleRate     config.Value[float32]       `toml:"sample_rate"`
	ConnectTimeout config.Value[time.Duration] `toml:"connect_timeout"`
}

// Resolve returns the runtime observability tracing configuration.
func (c ObservabilityTracingSpec) Resolve() ObservabilityTracingConfig {
	return ObservabilityTracingConfig{
		Endpoint:       c.Endpoint.Or("127.0.0.1:4137"),
		ServiceName:    c.ServiceName.Or(""),
		SampleRate:     c.SampleRate.Or(0),
		ConnectTimeout: c.ConnectTimeout.Or(time.Minute),
	}
}

// Ensure ObservabilitySpec implements config.Resolver[ObservabilityConfig].
var _ config.Resolver[ObservabilityConfig] = ObservabilitySpec{}

// Ensure ObservabilityTracingSpec implements config.Resolver[ObservabilityTracingConfig].
var _ config.Resolver[ObservabilityTracingConfig] = ObservabilityTracingSpec{}
