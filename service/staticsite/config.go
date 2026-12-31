package staticsite

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3cache"
)

// Spec is the on-disk form of Config.
type Spec struct {
	HTTPLog     httplog.HTTPLogSpec `toml:"http_log"`
	LDAP        ldap.LDAPSpec       `toml:"ldap"`
	Users       users.CacheSpec     `toml:"users"`
	RemoteFiles remotefiles.Spec    `toml:"remote_files"`
	S3          s3cache.Spec        `toml:"cache"`
	WellKnown   WellKnownSpec       `toml:"well_known"`
}

// Resolve returns the runtime static site configuration.
func (c Spec) Resolve() Config {
	return Config{
		HTTPLog:     c.HTTPLog.Resolve(),
		LDAP:        c.LDAP.Resolve(),
		Users:       c.Users.Resolve(),
		RemoteFiles: c.RemoteFiles.Resolve(),
		S3:          c.S3.Resolve(),
		WellKnown:   c.WellKnown.Resolve(),
	}
}

// WellKnownSpec is the on-disk form of WellKnownConfig.
type WellKnownSpec struct {
	CalendarURL               config.Value[string] `toml:"calendar_url"`
	WebDavURL                 config.Value[string] `toml:"webdav_url"`
	DocsURL                   config.Value[string] `toml:"docs_url"`
	MatrixURL                 config.Value[string] `toml:"matrix_url"`
	MatrixServer              config.Value[string] `toml:"matrix_server"`
	MailDomain                config.Value[string] `toml:"mail_domain"`
	MailIMAP                  config.Value[string] `toml:"mail_imap"`
	MailSMTP                  config.Value[string] `toml:"mail_smtp"`
	OIDCIssuer                config.Value[string] `toml:"oidc_issuer"`
	OIDCAuthorizationEndpoint config.Value[string] `toml:"oidc_authorization_endpoint"`
	OIDCTokenEndpoint         config.Value[string] `toml:"oidc_token_endpoint"`
	OIDCUserinfoEndpoint      config.Value[string] `toml:"oidc_userinfo_endpoint"`
	OIDCJWKSURI               config.Value[string] `toml:"oidc_jwks_uri"`
}

// Resolve returns the runtime well-known configuration.
func (c WellKnownSpec) Resolve() WellKnownConfig {
	return WellKnownConfig{
		CalendarURL:               c.CalendarURL.Or("https://calendar.teapot.ovh"),
		WebDavURL:                 c.WebDavURL.Or("https://files.teapot.ovh/dav"),
		DocsURL:                   c.DocsURL.Or("https://docs.teapot.ovh/"),
		MatrixURL:                 c.MatrixURL.Or("https://matrix.teapot.ovh"),
		MatrixServer:              c.MatrixServer.Or("matrix.teapot.ovh:443"),
		MailDomain:                c.MailDomain.Or("teapot.ovh"),
		MailIMAP:                  c.MailIMAP.Or("imap.teapot.ovh"),
		MailSMTP:                  c.MailSMTP.Or("smtp.teapot.ovh"),
		OIDCIssuer:                c.OIDCIssuer.Or("https://teapot.ovh"),
		OIDCAuthorizationEndpoint: c.OIDCAuthorizationEndpoint.Or("https://user.teapot.ovh/oidc/authorize"),
		OIDCTokenEndpoint:         c.OIDCTokenEndpoint.Or("https://user.teapot.ovh/oidc/oauth/token"),
		OIDCUserinfoEndpoint:      c.OIDCUserinfoEndpoint.Or("https://user.teapot.ovh/oidc/userinfo"),
		OIDCJWKSURI:               c.OIDCJWKSURI.Or("https://user.teapot.ovh/oidc/keys"),
	}
}

// Ensure Spec implements config.Resolver[Config].
var _ config.Resolver[Config] = Spec{}

// Ensure WellKnownSpec implements config.Resolver[WellKnownConfig].
var _ config.Resolver[WellKnownConfig] = WellKnownSpec{}
