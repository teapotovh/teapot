package webauth

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httpauth"
)

// WebAuthSpec is the on-disk form of WebAuthConfig.
type WebAuthSpec struct {
	JWTAuth          httpauth.JWTAuthSpec `toml:"jwt"`
	ResetPasswordURL config.Value[string] `toml:"reset_password_url"`
}

// Resolve returns the runtime web authentication configuration.
func (c WebAuthSpec) Resolve() WebAuthConfig {
	return WebAuthConfig{
		JWTAuth:          c.JWTAuth.Resolve(),
		ResetPasswordURL: c.ResetPasswordURL.Or("https://user.teapot.ovh/recover"),
	}
}

// Ensure WebAuthSpec implements config.Resolver[WebAuthConfig].
var _ config.Resolver[WebAuthConfig] = WebAuthSpec{}
