package staticsite

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log/slog"
	"net/http"

	zitadeloidc "github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/lib/wellknown"
)

// WellKnownConfig configures well-known discovery.
type WellKnownConfig struct {
	// CalendarURL is the CalDAV service URL.
	CalendarURL string
	// WebDavURL is the WebDAV service URL.
	WebDavURL string
	// DocsURL is the documentation site URL.
	DocsURL string
	// MatrixURL is the Matrix homeserver URL.
	MatrixURL string
	// MatrixServer is the Matrix server endpoint.
	MatrixServer string
	// MailDomain is the mail domain for client autoconfiguration.
	MailDomain string
	// MailIMAP is the IMAP hostname for client autoconfiguration.
	MailIMAP string
	// MailSMTP is the SMTP hostname for client autoconfiguration.
	MailSMTP string
	// OIDCIssuer is the OpenID Connect issuer.
	OIDCIssuer string
	// OIDCAuthorizationEndpoint is the OpenID Connect authorization endpoint.
	OIDCAuthorizationEndpoint string
	// OIDCTokenEndpoint is the OpenID Connect token endpoint.
	OIDCTokenEndpoint string
	// OIDCUserinfoEndpoint is the OpenID Connect userinfo endpoint.
	OIDCUserinfoEndpoint string
	// OIDCJWKSURI is the OpenID Connect JSON Web Key Set URI.
	OIDCJWKSURI string
}

type mailAutoconfig struct {
	XMLName  xml.Name             `xml:"clientConfig"`
	Version  string               `xml:"version,attr"`
	Provider mailAutoconfigTarget `xml:"emailProvider"`
}

type mailAutoconfigTarget struct {
	ID               string               `xml:"id,attr"`
	Domain           string               `xml:"domain"`
	DisplayName      string               `xml:"displayName"`
	DisplayShortName string               `xml:"displayShortName"`
	Incoming         mailAutoconfigServer `xml:"incomingServer"`
	Outgoing         mailAutoconfigServer `xml:"outgoingServer"`
}

type mailAutoconfigServer struct {
	Type           string `xml:"type,attr"`
	Hostname       string `xml:"hostname"`
	Port           int    `xml:"port"`
	SocketType     string `xml:"socketType"`
	Username       string `xml:"username"`
	Authentication string `xml:"authentication"`
}

type matrixServerTarget struct {
	Server string `json:"m.server"` //nolint:tagliatelle // Matrix protocol field.
}

type matrixHomeserver struct {
	BaseURL string `json:"base_url"` //nolint:tagliatelle // Matrix protocol field.
}

type matrixProxy struct {
	URL string `json:"url"`
}

type matrixClientTarget struct {
	Homeserver matrixHomeserver `json:"m.homeserver"`             //nolint:tagliatelle // Matrix protocol field.
	Proxy      matrixProxy      `json:"org.matrix.msc3575.proxy"` //nolint:tagliatelle // Matrix protocol field.
}

// Config configures the static site service.
type Config struct {
	HTTPLog     httplog.HTTPLogConfig
	LDAP        ldap.LDAPConfig
	Users       users.CacheConfig
	RemoteFiles remotefiles.Config
	S3          s3cache.Config
	WellKnown   WellKnownConfig
}

// StaticSite serves static sites from the files store.
type StaticSite struct {
	logger *slog.Logger

	httpLog     *httplog.HTTPLog
	ldapFactory *ldap.Factory
	users       Users
	userCache   *users.Cache
	files       Files
	remoteFiles *remotefiles.RemoteFiles
	wellKnown   wellknown.WellKnown
	docsURL     string
}

type remoteFilesAdapter struct {
	files *remotefiles.RemoteFiles
}

// For implements Files.
func (r remoteFilesAdapter) For(uid int64) FileSystem {
	return r.files.For(uid)
}

// NewStaticSite creates a static site service.
func NewStaticSite(fs fs.FS, config Config, logger *slog.Logger) (*StaticSite, error) {
	wellKnown, err := newWellKnown(config.WellKnown)
	if err != nil {
		return nil, fmt.Errorf("error while constructing well-known handlers: %w", err)
	}

	httpLog, err := httplog.NewHTTPLog(config.HTTPLog, logger.With("component", "httplog"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing httplog: %w", err)
	}

	ldapFactory, err := ldap.NewFactory(config.LDAP, logger.With("component", "ldap"))
	if err != nil {
		return nil, fmt.Errorf("error while building LDAP factory: %w", err)
	}

	userCache, err := users.NewCache(config.Users, ldapFactory, logger.With("component", "users"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing user cache: %w", err)
	}

	blobs, err := s3cache.NewS3Cache(fs, config.S3, logger.With("component", "s3cache"))
	if err != nil {
		return nil, fmt.Errorf("error while building s3 cache: %w", err)
	}

	remoteFiles, err := remotefiles.NewRemoteFiles(
		config.RemoteFiles,
		blobs,
		logger.With("component", "remotefiles"),
	)
	if err != nil {
		return nil, fmt.Errorf("error while constructing remote files: %w", err)
	}

	return &StaticSite{
		logger: logger,

		httpLog:     httpLog,
		ldapFactory: ldapFactory,
		users:       userCache,
		userCache:   userCache,
		files:       remoteFilesAdapter{files: remoteFiles},
		remoteFiles: remoteFiles,
		wellKnown:   wellKnown,
		docsURL:     config.WellKnown.DocsURL,
	}, nil
}

func newWellKnown(config WellKnownConfig) (wellknown.WellKnown, error) {
	server, err := json.Marshal(matrixServerTarget{Server: config.MatrixServer})
	if err != nil {
		return nil, fmt.Errorf("could not encode matrix server target: %w", err)
	}

	client, err := json.Marshal(matrixClientTarget{
		Homeserver: matrixHomeserver{BaseURL: config.MatrixURL},
		Proxy:      matrixProxy{URL: config.MatrixURL},
	})
	if err != nil {
		return nil, fmt.Errorf("could not encode matrix client target: %w", err)
	}

	autoconfig, err := xml.MarshalIndent(mailAutoconfig{
		Version: "1.1",
		Provider: mailAutoconfigTarget{
			ID:               config.MailDomain,
			Domain:           config.MailDomain,
			DisplayName:      "Teapot Mail",
			DisplayShortName: "Teapot",
			Incoming: mailAutoconfigServer{
				Type:           "imap",
				Hostname:       config.MailIMAP,
				Port:           993,
				SocketType:     "SSL",
				Username:       "%EMAILLOCALPART%",
				Authentication: "password-cleartext",
			},
			Outgoing: mailAutoconfigServer{
				Type:           "smtp",
				Hostname:       config.MailSMTP,
				Port:           465,
				SocketType:     "SSL",
				Username:       "%EMAILLOCALPART%",
				Authentication: "password-cleartext",
			},
		},
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("could not encode mail autoconfig target: %w", err)
	}

	oidc := oidcConfiguration{
		issuer:                config.OIDCIssuer,
		authorizationEndpoint: config.OIDCAuthorizationEndpoint,
		tokenEndpoint:         config.OIDCTokenEndpoint,
		userinfoEndpoint:      config.OIDCUserinfoEndpoint,
		jwksURI:               config.OIDCJWKSURI,
	}

	ctx := op.ContextWithIssuer(context.Background(), config.OIDCIssuer)
	oidcDiscovery := op.CreateDiscoveryConfig(ctx, oidc, oidc)
	oidcDiscovery.ResponseTypesSupported = []string{string(zitadeloidc.ResponseTypeCode)}
	oidcDiscovery.GrantTypesSupported = []zitadeloidc.GrantType{
		zitadeloidc.GrantTypeCode,
		zitadeloidc.GrantTypeRefreshToken,
	}
	oidcDiscovery.ScopesSupported = append(oidcDiscovery.ScopesSupported, "groups")
	oidcDiscovery.ClaimsSupported = append(oidcDiscovery.ClaimsSupported, "groups")

	discovery, err := json.Marshal(oidcDiscovery)
	if err != nil {
		return nil, fmt.Errorf("could not encode OIDC discovery target: %w", err)
	}

	return wellknown.WellKnown{
		wellknown.Caldav:              wellknown.ResolverEndpoint(config.CalendarURL),
		wellknown.Webdav:              wellknown.ResolverEndpoint(config.WebDavURL),
		wellknown.MatrixServer:        wellknown.ResolverJSON(json.RawMessage(server)),
		wellknown.MatrixClient:        wellknown.ResolverJSON(json.RawMessage(client)),
		wellknown.AutoconfigMail:      wellknown.ResolverXML(autoconfig),
		wellknown.OpenIDConfiguration: wellknown.ResolverJSON(json.RawMessage(discovery)),
	}, nil
}

// Handler implements httpsrv.HTTPService.
func (s *StaticSite) Handler(_ string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(wellknown.Prefix, s.wellKnown)
	mux.HandleFunc("/{username}", s.handle)
	mux.HandleFunc("/{username}/{path...}", s.handle)
	mux.HandleFunc("/{path...}", s.redirectDocs)

	handler := http.Handler(mux)
	handler = s.httpLog.LogMiddleware(handler)
	handler = s.httpLog.ExtractMiddleware(handler)

	return handler
}

// Run implements run.Runnable.
func (s *StaticSite) Run(step run.Step) error {
	step.Add("files", s.remoteFiles)
	step.Add("users", s.userCache)
	step.Wait()
	step.Notify()

	<-step.Context().Done()

	return nil
}
