package kontakte

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/sendmail"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

// KontakteSpec is the on-disk form of KontakteConfig.
type KontakteSpec struct {
	HTTPLog    httplog.HTTPLogSpec       `toml:"http_log"`
	WebHandler webhandler.WebHandlerSpec `toml:"web_handler"`
	LDAP       ldap.LDAPSpec             `toml:"ldap"`
	WebAuth    webauth.WebAuthSpec       `toml:"web_auth"`
	Mail       sendmail.SendMailSpec     `toml:"mail"`
}

// Resolve returns the runtime kontakte configuration.
func (c KontakteSpec) Resolve() KontakteConfig {
	c.WebAuth.JWTAuth.Issuer = c.WebAuth.JWTAuth.Issuer.WithDefault("kontakte")

	return KontakteConfig{
		HTTPLog:    c.HTTPLog.Resolve(),
		WebHandler: c.WebHandler.Resolve(),
		LDAP:       c.LDAP.Resolve(),
		WebAuth:    c.WebAuth.Resolve(),
		Mail:       c.Mail.Resolve(),
	}
}

// Ensure KontakteSpec implements config.Resolver[KontakteConfig].
var _ config.Resolver[KontakteConfig] = KontakteSpec{}
