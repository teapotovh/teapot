package oidc

import (
	"slices"
	"time"

	zitadeloidc "github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

type oidcClient struct {
	OIDCClientConfig

	applicationType op.ApplicationType
	loginURL        LoginURL
}

// Ensure oidcClient implements op.Client.
var _ op.Client = oidcClient{}

// GetID implements op.Client.
func (c oidcClient) GetID() string {
	return c.ID
}

// RedirectURIs implements op.Client.
func (c oidcClient) RedirectURIs() []string {
	return c.OIDCClientConfig.RedirectURIs
}

// PostLogoutRedirectURIs implements op.Client.
func (c oidcClient) PostLogoutRedirectURIs() []string {
	return nil
}

// ApplicationType implements op.Client.
func (c oidcClient) ApplicationType() op.ApplicationType {
	return c.applicationType
}

// AuthMethod implements op.Client.
func (c oidcClient) AuthMethod() zitadeloidc.AuthMethod {
	return zitadeloidc.AuthMethodBasic
}

// ResponseTypes implements op.Client.
func (c oidcClient) ResponseTypes() []zitadeloidc.ResponseType {
	return []zitadeloidc.ResponseType{zitadeloidc.ResponseTypeCode}
}

// GrantTypes implements op.Client.
func (c oidcClient) GrantTypes() []zitadeloidc.GrantType {
	return []zitadeloidc.GrantType{zitadeloidc.GrantTypeCode, zitadeloidc.GrantTypeRefreshToken}
}

// LoginURL implements op.Client.
func (c oidcClient) LoginURL(id string) string {
	return c.loginURL(id)
}

// AccessTokenType implements op.Client.
func (c oidcClient) AccessTokenType() op.AccessTokenType {
	return op.AccessTokenTypeBearer
}

// IDTokenLifetime implements op.Client.
func (c oidcClient) IDTokenLifetime() time.Duration {
	return oidcIDTokenLifetime
}

// DevMode implements op.Client.
func (c oidcClient) DevMode() bool {
	return false
}

// RestrictAdditionalIdTokenScopes implements op.Client.
//
//nolint:staticcheck // The method name is required by op.Client.
func (c oidcClient) RestrictAdditionalIdTokenScopes() func(scopes []string) []string {
	return func(scopes []string) []string {
		return scopes
	}
}

// RestrictAdditionalAccessTokenScopes implements op.Client.
func (c oidcClient) RestrictAdditionalAccessTokenScopes() func(scopes []string) []string {
	return func(scopes []string) []string {
		return scopes
	}
}

// IsScopeAllowed implements op.Client.
func (c oidcClient) IsScopeAllowed(scope string) bool {
	return scope == oidcScopeGroups
}

// IDTokenUserinfoClaimsAssertion implements op.Client.
func (c oidcClient) IDTokenUserinfoClaimsAssertion() bool {
	return true
}

// ClockSkew implements op.Client.
func (c oidcClient) ClockSkew() time.Duration {
	return 0
}

// AuthRequest is the serialized OIDC authorization request payload.
type AuthRequest struct {
	zitadeloidc.AuthRequest

	UserID   string   `json:"userId,omitempty"`
	AuthTime int64    `json:"authTime,omitempty"`
	AMR      []string `json:"amr,omitempty"`
}

// storedAuthRequest carries the raw signed JWT as the authorization request ID.
type storedAuthRequest struct {
	AuthRequest

	id string
}

// Ensure storedAuthRequest implements op.AuthRequest.
var _ op.AuthRequest = (*storedAuthRequest)(nil)

// GetID implements op.AuthRequest.
func (a *storedAuthRequest) GetID() string {
	return a.id
}

// GetACR implements op.AuthRequest.
func (a *AuthRequest) GetACR() string {
	return ""
}

// GetAMR implements op.AuthRequest.
func (a *AuthRequest) GetAMR() []string {
	return a.AMR
}

// GetAudience implements op.AuthRequest.
func (a *AuthRequest) GetAudience() []string {
	return []string{a.ClientID}
}

// GetAuthTime implements op.AuthRequest.
func (a *AuthRequest) GetAuthTime() time.Time {
	if a.AuthTime == 0 {
		return time.Time{}
	}

	return time.Unix(a.AuthTime, 0)
}

// GetClientID implements op.AuthRequest.
func (a *AuthRequest) GetClientID() string {
	return a.ClientID
}

// GetCodeChallenge implements op.AuthRequest.
func (a *AuthRequest) GetCodeChallenge() *zitadeloidc.CodeChallenge {
	if a.CodeChallenge == "" {
		return nil
	}

	return &zitadeloidc.CodeChallenge{
		Challenge: a.CodeChallenge,
		Method:    a.CodeChallengeMethod,
	}
}

// GetNonce implements op.AuthRequest.
func (a *AuthRequest) GetNonce() string {
	return a.Nonce
}

// GetScopes implements op.AuthRequest.
func (a *AuthRequest) GetScopes() []string {
	return a.Scopes
}

// GetSubject implements op.AuthRequest.
func (a *AuthRequest) GetSubject() string {
	return a.UserID
}

// Done implements op.AuthRequest.
func (a *AuthRequest) Done() bool {
	return a.UserID != "" && a.AuthTime != 0
}

// SetCurrentScopes implements op.RefreshTokenRequest.
func (a *AuthRequest) SetCurrentScopes(scopes []string) {
	a.Scopes = scopes
}

// PromptNone reports whether the request sets prompt=none.
func (a *AuthRequest) PromptNone() bool {
	return slices.Contains(a.Prompt, zitadeloidc.PromptNone)
}
