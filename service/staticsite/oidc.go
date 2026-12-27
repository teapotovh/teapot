package staticsite

import (
	"context"
	"net/http"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/text/language"
)

type oidcConfiguration struct {
	issuer                string
	authorizationEndpoint string
	tokenEndpoint         string
	userinfoEndpoint      string
	jwksURI               string
}

// IssuerFromRequest implements op.Configuration.
func (c oidcConfiguration) IssuerFromRequest(*http.Request) string {
	return c.issuer
}

// Insecure implements op.Configuration.
func (c oidcConfiguration) Insecure() bool {
	return false
}

// AuthorizationEndpoint implements op.Configuration.
func (c oidcConfiguration) AuthorizationEndpoint() *op.Endpoint {
	return op.NewEndpointWithURL("", c.authorizationEndpoint)
}

// TokenEndpoint implements op.Configuration.
func (c oidcConfiguration) TokenEndpoint() *op.Endpoint {
	return op.NewEndpointWithURL("", c.tokenEndpoint)
}

// IntrospectionEndpoint implements op.Configuration.
func (c oidcConfiguration) IntrospectionEndpoint() *op.Endpoint {
	return nil
}

// UserinfoEndpoint implements op.Configuration.
func (c oidcConfiguration) UserinfoEndpoint() *op.Endpoint {
	return op.NewEndpointWithURL("", c.userinfoEndpoint)
}

// RevocationEndpoint implements op.Configuration.
func (c oidcConfiguration) RevocationEndpoint() *op.Endpoint {
	return nil
}

// EndSessionEndpoint implements op.Configuration.
func (c oidcConfiguration) EndSessionEndpoint() *op.Endpoint {
	return nil
}

// KeysEndpoint implements op.Configuration.
func (c oidcConfiguration) KeysEndpoint() *op.Endpoint {
	return op.NewEndpointWithURL("", c.jwksURI)
}

// DeviceAuthorizationEndpoint implements op.Configuration.
func (c oidcConfiguration) DeviceAuthorizationEndpoint() *op.Endpoint {
	return nil
}

// CheckSessionIframe implements op.Configuration.
func (c oidcConfiguration) CheckSessionIframe() *op.Endpoint {
	return nil
}

// AuthMethodPostSupported implements op.Configuration.
func (c oidcConfiguration) AuthMethodPostSupported() bool {
	return true
}

// CodeMethodS256Supported implements op.Configuration.
func (c oidcConfiguration) CodeMethodS256Supported() bool {
	return true
}

// AuthMethodPrivateKeyJWTSupported implements op.Configuration.
func (c oidcConfiguration) AuthMethodPrivateKeyJWTSupported() bool {
	return false
}

// TokenEndpointSigningAlgorithmsSupported implements op.Configuration.
func (c oidcConfiguration) TokenEndpointSigningAlgorithmsSupported() []string {
	return []string{"RS256"}
}

// GrantTypeRefreshTokenSupported implements op.Configuration.
func (c oidcConfiguration) GrantTypeRefreshTokenSupported() bool {
	return true
}

// GrantTypeTokenExchangeSupported implements op.Configuration.
func (c oidcConfiguration) GrantTypeTokenExchangeSupported() bool {
	return false
}

// GrantTypeJWTAuthorizationSupported implements op.Configuration.
func (c oidcConfiguration) GrantTypeJWTAuthorizationSupported() bool {
	return false
}

// GrantTypeClientCredentialsSupported implements op.Configuration.
func (c oidcConfiguration) GrantTypeClientCredentialsSupported() bool {
	return false
}

// GrantTypeDeviceCodeSupported implements op.Configuration.
func (c oidcConfiguration) GrantTypeDeviceCodeSupported() bool {
	return false
}

// IntrospectionAuthMethodPrivateKeyJWTSupported implements op.Configuration.
func (c oidcConfiguration) IntrospectionAuthMethodPrivateKeyJWTSupported() bool {
	return true
}

// IntrospectionEndpointSigningAlgorithmsSupported implements op.Configuration.
func (c oidcConfiguration) IntrospectionEndpointSigningAlgorithmsSupported() []string {
	return []string{"RS256"}
}

// RevocationAuthMethodPrivateKeyJWTSupported implements op.Configuration.
func (c oidcConfiguration) RevocationAuthMethodPrivateKeyJWTSupported() bool {
	return true
}

// RevocationEndpointSigningAlgorithmsSupported implements op.Configuration.
func (c oidcConfiguration) RevocationEndpointSigningAlgorithmsSupported() []string {
	return []string{"RS256"}
}

// RequestObjectSupported implements op.Configuration.
func (c oidcConfiguration) RequestObjectSupported() bool {
	return false
}

// RequestObjectSigningAlgorithmsSupported implements op.Configuration.
func (c oidcConfiguration) RequestObjectSigningAlgorithmsSupported() []string {
	return []string{"RS256"}
}

// SupportedUILocales implements op.Configuration.
func (c oidcConfiguration) SupportedUILocales() []language.Tag {
	return []language.Tag{language.English}
}

// DeviceAuthorization implements op.Configuration.
func (c oidcConfiguration) DeviceAuthorization() op.DeviceAuthorizationConfig {
	return op.DeviceAuthorizationConfig{}
}

// BackChannelLogoutSupported implements op.Configuration.
func (c oidcConfiguration) BackChannelLogoutSupported() bool {
	return false
}

// BackChannelLogoutSessionSupported implements op.Configuration.
func (c oidcConfiguration) BackChannelLogoutSessionSupported() bool {
	return false
}

// SignatureAlgorithms implements op.DiscoverStorage.
func (c oidcConfiguration) SignatureAlgorithms(context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.ES256}, nil
}
