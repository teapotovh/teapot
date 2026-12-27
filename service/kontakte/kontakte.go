package kontakte

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	ldapusers "github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/sendmail"
	"github.com/teapotovh/teapot/lib/tmplstring"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
	koidc "github.com/teapotovh/teapot/service/kontakte/oidc"
)

// Kontakte is the kontakte HTTP server that renders web pages for users to
// modify their LDAP information.
type Kontakte struct {
	logger *slog.Logger

	httpLog          *httplog.HTTPLog
	webHandler       *webhandler.WebHandler
	ldapFactory      *ldap.Factory
	webAuth          *webauth.WebAuth
	oidc             *koidc.OIDC
	mailer           *sendmail.Queue
	recoveryMailTmpl *tmplstring.TMPL[recoveryMailData]
}

type KontakteConfig struct {
	HTTPLog    httplog.HTTPLogConfig
	WebHandler webhandler.WebHandlerConfig
	LDAP       ldap.LDAPConfig
	WebAuth    webauth.WebAuthConfig
	OIDC       OIDCConfig
	Mail       sendmail.SendMailConfig
}

func NewKontakte(config KontakteConfig, logger *slog.Logger) (*Kontakte, error) {
	httpLog, err := httplog.NewHTTPLog(config.HTTPLog, logger.With("component", "httplog"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing httplog: %w", err)
	}

	webHandler, err := webhandler.NewWebHandler(
		config.WebHandler,
		Skeleton,
		webhandler.DefaultErrorHandlers,
		logger.With("component", "webhandler"),
	)
	if err != nil {
		return nil, fmt.Errorf("error while constructing webhandler: %w", err)
	}

	ldapFactory, err := ldap.NewFactory(config.LDAP, logger.With("component", "ldap"))
	if err != nil {
		return nil, fmt.Errorf("error while building LDAP factory: %w", err)
	}

	webAuth, err := webauth.NewWebAuth(ldapFactory, config.WebAuth, webauth.WebAuthOptions{
		LoginPath:  PathLogin,
		LogoutPath: PathLogout,
		ReturnPath: func(auth httpauth.Auth) string {
			return PathUser(auth.Username)
		},
		App: App,
	}, logger.With("component", "auth"))
	if err != nil {
		return nil, fmt.Errorf("error while constructing webauth: %w", err)
	}

	recoveryMailTmpl, err := tmplstring.NewTMPL[recoveryMailData](recoveryMailTemplate)
	if err != nil {
		return nil, fmt.Errorf("error while parsing recovery mail template: %w", err)
	}

	mailer, err := sendmail.NewSendMail(config.Mail)
	if err != nil {
		return nil, fmt.Errorf("error while constructing mailer: %w", err)
	}

	queue := sendmail.NewQueue(mailer, logger.With("component", "sendmail"))

	clients := make(map[string]koidc.OIDCClientConfig, len(config.OIDC.Clients))
	for id, client := range config.OIDC.Clients {
		clients[id] = koidc.OIDCClientConfig{
			ID:              id,
			Name:            client.Name,
			ApplicationType: client.ApplicationType,
			Secret:          client.Secret,
			RedirectURIs:    client.RedirectURIs,
		}
	}

	oidc, err := koidc.NewOIDC(
		koidc.OIDCConfig{
			Issuer:   config.OIDC.Issuer,
			Secret:   config.OIDC.Secret,
			Clients:  clients,
			LoginURL: OIDCAuthenticateURL,
		},
		ldapusers.NewDirect(ldapFactory),
	)
	if err != nil {
		return nil, fmt.Errorf("error while constructing OIDC provider: %w", err)
	}

	kontakte := Kontakte{
		logger: logger,

		httpLog:          httpLog,
		webHandler:       webHandler,
		ldapFactory:      ldapFactory,
		webAuth:          webAuth,
		oidc:             oidc,
		mailer:           queue,
		recoveryMailTmpl: recoveryMailTmpl,
	}

	return &kontakte, nil
}

func (k *Kontakte) LDAPFactory() *ldap.Factory {
	return k.ldapFactory
}

// Run implements run.Runnable.
func (k *Kontakte) Run(step run.Step) error {
	step.Add("ldap", k.ldapFactory)
	step.Add("mail", k.mailer)
	step.Wait()
	step.Notify()

	<-step.Context().Done()

	return nil
}

// Handler implements httpsrv.HTTPService.
func (k *Kontakte) Handler(prefix string) http.Handler {
	mux := http.NewServeMux()

	mux.Handle(k.webHandler.AssetPath, k.webHandler.AssetHandler)

	mux.Handle(PathLogin, k.webHandler.Adapt(k.webAuth.Login))
	mux.Handle(PathLogout, k.webHandler.Adapt(k.webAuth.Logout))

	oidcMux := http.NewServeMux()
	oidcMux.Handle(PathOIDCAuthenticate, k.webHandler.Adapt(k.OIDCAuthenticate))
	oidcMux.Handle(PathOIDCAuthorize, k.webHandler.AdaptHTTP(k.OIDCAuthorize))
	oidcMux.Handle(PathOIDCAuthorizeCallback, k.webHandler.AdaptHTTP(k.OIDCAuthorizeCallback))
	oidcMux.Handle(PathOIDCToken, k.webHandler.AdaptHTTP(k.OIDCToken))
	oidcMux.Handle(PathOIDCUserInfo, k.webHandler.AdaptHTTP(k.OIDCUserInfo))
	oidcMux.Handle(PathOIDCKeys, k.webHandler.AdaptHTTP(k.OIDCKeys))

	mux.Handle(PathOIDCPrefix+"/", k.oidc.Middleware(oidcMux))

	mux.Handle(PathRecover, k.webHandler.Adapt(k.RecoverPasswd))

	mux.Handle(PathUsers, k.webHandler.Adapt(k.Users))
	mux.Handle(PathNewUser, k.webHandler.Adapt(k.NewUser))
	mux.Handle(PathUser("{username}"), k.webHandler.Adapt(k.User))
	mux.Handle(PathPasswd("{username}"), k.webHandler.Adapt(k.Passwd))
	mux.Handle(PathUserGroupMembership("{username}"), k.webHandler.Adapt(k.UserGroupMembership))
	mux.Handle(PathUserAccessMembership("{username}"), k.webHandler.Adapt(k.UserAccessMembership))
	mux.Handle(PathUserGroupRemoval("{username}"), k.webHandler.Adapt(k.UserGroupRemoval))
	mux.Handle(PathUserAccessRemoval("{username}"), k.webHandler.Adapt(k.UserAccessRemoval))

	mux.Handle(PathGroups, k.webHandler.Adapt(k.Groups))
	mux.Handle(PathGroup("{groupname}"), k.webHandler.Adapt(k.Group))

	mux.Handle("/{path...}", k.webHandler.Adapt(k.NotFound))

	var handler http.Handler = mux

	handler = k.webAuth.Middleware(handler)
	handler = k.httpLog.LogMiddleware(handler)
	handler = k.httpLog.ExtractMiddleware(handler)

	return handler
}

func (k *Kontakte) NotFound(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	if r.URL.Path == PathIndex {
		return k.Index(w, r)
	}

	return nil, webhandler.ErrNotFound
}
