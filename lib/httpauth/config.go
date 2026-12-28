package httpauth

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// JWTAuthSpec is the on-disk form of JWTAuthConfig.
type JWTAuthSpec struct {
	Secret   config.Value[string]        `toml:"secret"`
	Issuer   config.Value[string]        `toml:"issuer"`
	Duration config.Value[time.Duration] `toml:"duration"`
	Prefix   config.Value[string]        `toml:"prefix"`
	Secure   config.Value[bool]          `toml:"secure"`
}

// Resolve returns the runtime JWT authentication configuration.
func (c JWTAuthSpec) Resolve() JWTAuthConfig {
	return JWTAuthConfig{
		Secret:   c.Secret.Or(""),
		Issuer:   c.Issuer.Or(""),
		Duration: c.Duration.Or(48 * time.Hour),
		Prefix:   c.Prefix.Or(""),
		Secure:   c.Secure.Or(true),
	}
}

// Ensure JWTAuthSpec implements config.Resolver[JWTAuthConfig].
var _ config.Resolver[JWTAuthConfig] = JWTAuthSpec{}
