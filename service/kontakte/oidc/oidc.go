package oidc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	zitadeloidc "github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/text/language"

	ldapusers "github.com/teapotovh/teapot/lib/ldap/users"
)

const (
	oidcScopeGroups = "groups"

	oidcApplicationTypeWeb    = "web"
	oidcApplicationTypeNative = "native"
)

var (
	// ErrInvalidOIDCClients means the OIDC client configuration is not valid.
	ErrInvalidOIDCClients = errors.New("invalid OIDC clients configuration")
	// ErrMissingOIDCClientSecret means an OIDC client has no configured secret.
	ErrMissingOIDCClientSecret = errors.New("missing OIDC client secret")
	// ErrMissingOIDCLoginURL means the OIDC options have no login URL builder.
	ErrMissingOIDCLoginURL = errors.New("missing OIDC login URL")
)

type LoginURL func(id string) string

type OIDCConfig struct {
	Issuer   string
	Secret   string
	Clients  map[string]OIDCClientConfig
	LoginURL LoginURL
}

type OIDCClientConfig struct {
	ID              string
	Name            string
	ApplicationType string
	Secret          string
	RedirectURIs    []string
}

// OIDC is the OpenID Connect provider.
type OIDC struct {
	provider *op.Provider
	store    oidcStore
}

// NewOIDC builds the OpenID Connect provider backed by the LDAP directory.
func NewOIDC(config OIDCConfig, users ldapusers.Get) (*OIDC, error) {
	if config.LoginURL == nil {
		return nil, ErrMissingOIDCLoginURL
	}

	applicationTypes := make(map[string]op.ApplicationType, len(config.Clients))

	for id, cfg := range config.Clients {
		if id == "" {
			return nil, fmt.Errorf("%w: client id is required", ErrInvalidOIDCClients)
		}

		if len(cfg.RedirectURIs) == 0 {
			return nil, fmt.Errorf("%w: client %q has no redirect URIs", ErrInvalidOIDCClients, id)
		}

		applicationType, err := parseApplicationType(cfg.ApplicationType)
		if err != nil {
			return nil, fmt.Errorf("client %q: %w", id, err)
		}

		if cfg.Secret == "" {
			return nil, fmt.Errorf("%w: %q", ErrMissingOIDCClientSecret, id)
		}

		applicationTypes[id] = applicationType
	}

	key, err := parseOIDCKey(config.Secret)
	if err != nil {
		return nil, err
	}

	cryptoKey := sha256.Sum256([]byte("kontakte oidc crypto: " + config.Secret))
	crypto := op.NewAES256GCMCrypto(cryptoKey, key.id)

	clients := make(map[string]oidcClient, len(config.Clients))
	for id, cfg := range config.Clients {
		cfg.ID = id

		clients[id] = oidcClient{
			OIDCClientConfig: cfg,
			applicationType:  applicationTypes[id],
			loginURL:         config.LoginURL,
		}
	}

	store := oidcStore{
		issuer:  config.Issuer,
		key:     key,
		crypto:  crypto,
		clients: clients,
		users:   users,
	}

	providerConfig := &op.Config{
		CryptoKey:             cryptoKey,
		CryptoKeyId:           key.id,
		CodeMethodS256:        true,
		AuthMethodPost:        true,
		GrantTypeRefreshToken: true,
		SupportedUILocales:    []language.Tag{language.English},
		SupportedClaims:       append(slices.Clone(op.DefaultSupportedClaims), oidcScopeGroups),
		SupportedScopes:       append(slices.Clone(op.DefaultSupportedScopes), oidcScopeGroups),
	}

	provider, err := op.NewProvider(
		providerConfig,
		&store,
		op.StaticIssuer(config.Issuer),
	)
	if err != nil {
		return nil, fmt.Errorf("error while constructing OIDC provider: %w", err)
	}

	return &OIDC{provider: provider, store: store}, nil
}

// Middleware populates the issuer in the request context.
func (o *OIDC) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(op.ContextWithIssuer(r.Context(), o.store.issuer))
		next.ServeHTTP(w, r)
	})
}

// Authorizer returns the OIDC authorizer.
func (o *OIDC) Authorizer() op.Authorizer {
	return o.provider
}

// Exchanger returns the OIDC token exchanger.
func (o *OIDC) Exchanger() op.Exchanger {
	return o.provider
}

// UserinfoProvider returns the OIDC userinfo provider.
func (o *OIDC) UserinfoProvider() op.UserinfoProvider {
	return o.provider
}

// KeyProvider returns the OIDC key provider.
func (o *OIDC) KeyProvider() op.KeyProvider {
	return &o.store
}

func parseApplicationType(value string) (op.ApplicationType, error) {
	switch value {
	case "", oidcApplicationTypeWeb:
		return op.ApplicationTypeWeb, nil
	case oidcApplicationTypeNative:
		return op.ApplicationTypeNative, nil
	default:
		return 0, fmt.Errorf("%w: invalid application type %q", ErrInvalidOIDCClients, value)
	}
}

// ParseAuthRequest parses a signed authorization request token.
func (o *OIDC) ParseAuthRequest(id string) (*AuthRequest, error) {
	return o.store.parseAuthRequest(id)
}

// ClientName returns the display name of a client.
func (o *OIDC) ClientName(clientID string) (string, bool) {
	client, ok := o.store.clients[clientID]
	if !ok {
		return "", false
	}

	if client.Name == "" {
		return client.ID, true
	}

	return client.Name, true
}

// AuthorizeRequest marks an authorization request as approved and returns its
// signed token.
func (o *OIDC) AuthorizeRequest(request *AuthRequest, username string) (string, error) {
	authorized := *request
	authorized.UserID = username
	authorized.AuthTime = time.Now().Unix()
	authorized.AMR = []string{"pwd"}

	return o.store.encodeAuthRequest(&authorized)
}

// LoginRequiredURL returns the client error redirect URL for prompt=none.
func (o *OIDC) LoginRequiredURL(ctx context.Context, request *AuthRequest) (string, error) {
	return o.errorURL(ctx, request, zitadeloidc.ErrLoginRequired())
}

// AccessDeniedURL returns the client error redirect URL for a denied request.
func (o *OIDC) AccessDeniedURL(ctx context.Context, request *AuthRequest) (string, error) {
	return o.errorURL(ctx, request, zitadeloidc.ErrAccessDenied())
}

func (o *OIDC) errorURL(ctx context.Context, request *AuthRequest, err error) (string, error) {
	redirect, err := op.TryErrorRedirectWithIssuer(
		ctx,
		request,
		err,
		o.provider.Encoder(),
		op.AuthorizationResponseIss(ctx, o.provider),
	)
	if err != nil {
		return "", err
	}

	return redirect.URL, nil
}
