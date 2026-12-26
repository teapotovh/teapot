package staticsite

import (
	"time"

	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3cache"
)

// StaticSiteFlagSet returns the flags for a static site config.
func StaticSiteFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("staticsite", flag.ExitOnError)

	httpLogFS, getHTTPLogConfig := httplog.HTTPLogFlagSet()
	fs.AddFlagSet(httpLogFS)

	ldapFS, getLDAPConfig := ldap.LDAPFlagSet()
	fs.AddFlagSet(ldapFS)

	remoteFilesFS, getRemoteFilesConfig := remotefiles.RemoteFilesFlagSet()
	fs.AddFlagSet(remoteFilesFS)

	s3FS, getS3Config := s3cache.ConfigFlagSet()
	fs.AddFlagSet(s3FS)

	usersInterval := fs.Duration(
		"staticsite-users-interval",
		5*time.Minute,
		"the time between two user list refreshes",
	)
	calendarURL := fs.String("staticsite-calendar-url", "https://calendar.teapot.ovh", "the CalDAV service URL")
	webDavURL := fs.String("staticsite-webdav-url", "https://files.teapot.ovh/dav", "the WebDAV service URL")
	docsURL := fs.String("staticsite-docs-url", "https://docs.teapot.ovh/", "the documentation site URL")
	matrixURL := fs.String("staticsite-matrix-url", "https://matrix.teapot.ovh", "the Matrix homeserver URL")
	matrixServer := fs.String("staticsite-matrix-server", "matrix.teapot.ovh:443", "the Matrix server endpoint")
	mailDomain := fs.String("staticsite-mail-domain", "teapot.ovh", "the mail domain for client autoconfiguration")
	mailIMAP := fs.String("staticsite-mail-imap", "imap.teapot.ovh", "the IMAP hostname for client autoconfiguration")
	mailSMTP := fs.String("staticsite-mail-smtp", "smtp.teapot.ovh", "the SMTP hostname for client autoconfiguration")

	return fs, func() Config {
		return Config{
			HTTPLog: getHTTPLogConfig(),
			LDAP:    getLDAPConfig(),
			Users: users.CacheConfig{
				Interval: *usersInterval,
			},
			RemoteFiles: getRemoteFilesConfig(),
			S3:          getS3Config(),
			WellKnown: WellKnownConfig{
				CalendarURL:  *calendarURL,
				WebDavURL:    *webDavURL,
				DocsURL:      *docsURL,
				MatrixURL:    *matrixURL,
				MatrixServer: *matrixServer,
				MailDomain:   *mailDomain,
				MailIMAP:     *mailIMAP,
				MailSMTP:     *mailSMTP,
			},
		}
	}
}
