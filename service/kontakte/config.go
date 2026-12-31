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
	OIDC       OIDCSpec                  `toml:"oidc"`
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
		OIDC:       c.OIDC.Resolve(),
		Mail:       c.Mail.Resolve(),
	}
}

// OIDCSpec is the on-disk form of OIDCConfig.
type OIDCSpec struct {
	Issuer  config.Value[string]      `toml:"issuer"`
	Secret  config.Value[string]      `toml:"secret"`
	Clients map[string]OIDCClientSpec `toml:"clients"`
}

// OIDCClientSpec is the on-disk form of OIDCClientConfig.
type OIDCClientSpec struct {
	Name            config.Value[string]   `toml:"name"`
	ApplicationType config.Value[string]   `toml:"application_type"`
	Secret          config.Value[string]   `toml:"secret"`
	RedirectURIs    config.Value[[]string] `toml:"redirect_uris"`
}

// OIDCConfig is the runtime OIDC configuration.
type OIDCConfig struct {
	Issuer  string
	Secret  string
	Clients map[string]OIDCClientConfig
}

// OIDCClientConfig is the runtime OIDC client configuration.
type OIDCClientConfig struct {
	Name            string
	ApplicationType string
	Secret          string
	RedirectURIs    []string
}

// Resolve returns the runtime OIDC configuration.
func (c OIDCSpec) Resolve() OIDCConfig {
	clients := make(map[string]OIDCClientConfig, len(c.Clients))
	for id, client := range c.Clients {
		clients[id] = OIDCClientConfig{
			Name:            client.Name.Or(""),
			ApplicationType: client.ApplicationType.Or(""),
			Secret:          client.Secret.Or(""),
			RedirectURIs:    client.RedirectURIs.Or(nil),
		}
	}

	return OIDCConfig{
		Issuer:  c.Issuer.Or("https://teapot.ovh"),
		Secret:  c.Secret.Or(""),
		Clients: clients,
	}
}

// Ensure KontakteSpec implements config.Resolver[KontakteConfig].
var _ config.Resolver[KontakteConfig] = KontakteSpec{}

// Ensure OIDCSpec implements config.Resolver[OIDCConfig].
var _ config.Resolver[OIDCConfig] = OIDCSpec{}
