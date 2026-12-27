package oidc

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	ldapv3 "github.com/go-ldap/ldap/v3"
	zitadeloidc "github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	ldapusers "github.com/teapotovh/teapot/lib/ldap/users"
)

var (
	// ErrInvalidOIDCAuthCode means an OIDC authorization code is invalid or expired.
	ErrInvalidOIDCAuthCode = errors.New("invalid or expired OIDC authorization code")
	// ErrOIDCClientNotFound means an OIDC client does not exist.
	ErrOIDCClientNotFound = errors.New("OIDC client not found")
	// ErrInvalidOIDCClientSecret means an OIDC client secret is not valid.
	ErrInvalidOIDCClientSecret = errors.New("invalid OIDC client secret")
	// ErrOIDCClientKeyNotFound means an OIDC client key does not exist.
	ErrOIDCClientKeyNotFound = errors.New("OIDC client key not found")
)

type oidcStore struct {
	issuer  string
	key     oidcKey
	crypto  op.Crypto
	clients map[string]oidcClient
	users   ldapusers.Get
}

// Ensure oidcStore implements op.Storage.
var _ op.Storage = (*oidcStore)(nil)

// CreateAuthRequest implements op.AuthStorage.
func (s *oidcStore) CreateAuthRequest(
	_ context.Context,
	request *zitadeloidc.AuthRequest,
	userID string,
) (op.AuthRequest, error) {
	authRequest := AuthRequest{
		AuthRequest: *request,
		UserID:      userID,
	}

	token, err := s.encodeAuthRequest(&authRequest)
	if err != nil {
		return nil, err
	}

	return &storedAuthRequest{AuthRequest: authRequest, id: token}, nil
}

// AuthRequestByID implements op.AuthStorage.
func (s *oidcStore) AuthRequestByID(_ context.Context, id string) (op.AuthRequest, error) {
	request, err := s.parseAuthRequest(id)
	if err != nil {
		return nil, err
	}

	return &storedAuthRequest{AuthRequest: *request, id: id}, nil
}

// AuthRequestByCode implements op.AuthStorage.
func (s *oidcStore) AuthRequestByCode(_ context.Context, code string) (op.AuthRequest, error) {
	id, err := s.crypto.Decrypt(code)
	if err != nil {
		return nil, fmt.Errorf("error while decrypting OIDC authorization code: %w", err)
	}

	request, err := s.parseAuthRequest(id)
	if err != nil {
		return nil, err
	}

	if !request.Done() || time.Since(request.GetAuthTime()) > oidcAuthCodeLifetime {
		return nil, ErrInvalidOIDCAuthCode
	}

	return &storedAuthRequest{AuthRequest: *request, id: id}, nil
}

// SaveAuthCode implements op.AuthStorage.
func (s *oidcStore) SaveAuthCode(context.Context, string, string) error { return nil }

// DeleteAuthRequest implements op.AuthStorage.
func (s *oidcStore) DeleteAuthRequest(context.Context, string) error { return nil }

// CreateAccessToken implements op.AuthStorage.
func (s *oidcStore) CreateAccessToken(_ context.Context, request op.TokenRequest) (string, time.Time, error) {
	token, expiration := s.createAccessToken(request)

	return token, expiration, nil
}

// CreateAccessAndRefreshTokens implements op.AuthStorage.
func (s *oidcStore) CreateAccessAndRefreshTokens(
	_ context.Context,
	request op.TokenRequest,
	_ string,
) (string, string, time.Time, error) {
	accessToken, expiration := s.createAccessToken(request)

	var authRequest AuthRequest

	switch req := request.(type) {
	case *storedAuthRequest:
		authRequest = req.AuthRequest
	case *AuthRequest:
		authRequest = *req
	default:
		return "", "", time.Time{}, fmt.Errorf("%w: unsupported refresh token request", ErrInvalidOIDCToken)
	}

	refreshToken, err := s.encodeRequest(oidcRefreshTokenKind, &authRequest, oidcRefreshTokenLifetime)
	if err != nil {
		return "", "", time.Time{}, err
	}

	return accessToken, refreshToken, expiration, nil
}

// TokenRequestByRefreshToken implements op.AuthStorage.
func (s *oidcStore) TokenRequestByRefreshToken(
	_ context.Context,
	token string,
) (op.RefreshTokenRequest, error) {
	return s.parseRequest(token, oidcRefreshTokenKind)
}

// TerminateSession implements op.AuthStorage.
func (s *oidcStore) TerminateSession(context.Context, string, string) error { return nil }

// RevokeToken implements op.AuthStorage.
func (s *oidcStore) RevokeToken(context.Context, string, string, string) *zitadeloidc.Error {
	return nil
}

// GetRefreshTokenInfo implements op.AuthStorage.
func (s *oidcStore) GetRefreshTokenInfo(
	_ context.Context,
	clientID string,
	token string,
) (string, string, error) {
	request, err := s.parseRequest(token, oidcRefreshTokenKind)
	if err != nil || request.ClientID != clientID {
		return "", "", op.ErrInvalidRefreshToken
	}

	return request.UserID, "", nil
}

// SigningKey implements op.AuthStorage.
func (s *oidcStore) SigningKey(context.Context) (op.SigningKey, error) {
	return &s.key, nil
}

// SignatureAlgorithms implements op.AuthStorage.
func (s *oidcStore) SignatureAlgorithms(context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.ES256}, nil
}

// KeySet implements op.AuthStorage.
func (s *oidcStore) KeySet(context.Context) ([]op.Key, error) {
	return []op.Key{&oidcPublicKey{key: s.key}}, nil
}

// GetClientByClientID implements op.OPStorage.
func (s *oidcStore) GetClientByClientID(
	_ context.Context,
	clientID string,
) (op.Client, error) {
	client, ok := s.clients[clientID]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrOIDCClientNotFound, clientID)
	}

	return client, nil
}

// AuthorizeClientIDSecret implements op.OPStorage.
func (s *oidcStore) AuthorizeClientIDSecret(
	_ context.Context,
	clientID string,
	clientSecret string,
) error {
	client, ok := s.clients[clientID]
	if !ok {
		return fmt.Errorf("%w: %q", ErrOIDCClientNotFound, clientID)
	}

	if subtle.ConstantTimeCompare([]byte(client.Secret), []byte(clientSecret)) != 1 {
		return ErrInvalidOIDCClientSecret
	}

	return nil
}

// SetUserinfoFromScopes implements op.OPStorage.
func (s *oidcStore) SetUserinfoFromScopes(
	ctx context.Context,
	userinfo *zitadeloidc.UserInfo,
	userID string,
	_ string,
	scopes []string,
) error {
	return s.setUserinfo(ctx, userinfo, userID, scopes)
}

// SetUserinfoFromToken implements op.OPStorage.
func (s *oidcStore) SetUserinfoFromToken(
	ctx context.Context,
	userinfo *zitadeloidc.UserInfo,
	tokenID string,
	subject string,
	_ string,
) error {
	expiration, scopes, err := parseAccessToken(tokenID)
	if err != nil {
		return err
	}

	if time.Now().After(expiration) {
		return fmt.Errorf("%w: access token expired", ErrInvalidOIDCToken)
	}

	return s.setUserinfo(ctx, userinfo, subject, scopes)
}

// SetIntrospectionFromToken implements op.OPStorage.
func (s *oidcStore) SetIntrospectionFromToken(
	ctx context.Context,
	introspection *zitadeloidc.IntrospectionResponse,
	tokenID string,
	subject string,
	clientID string,
) error {
	expiration, scopes, err := parseAccessToken(tokenID)
	if err != nil {
		return err
	}

	if time.Now().After(expiration) {
		return fmt.Errorf("%w: access token expired", ErrInvalidOIDCToken)
	}

	introspection.Subject = subject
	introspection.ClientID = clientID
	introspection.Scope = scopes
	introspection.Expiration = zitadeloidc.FromTime(expiration)

	userinfo := new(zitadeloidc.UserInfo)
	if err := s.setUserinfo(ctx, userinfo, subject, scopes); err != nil {
		return err
	}

	introspection.SetUserInfo(userinfo)

	return nil
}

// GetPrivateClaimsFromScopes implements op.OPStorage.
func (s *oidcStore) GetPrivateClaimsFromScopes(
	context.Context,
	string,
	string,
	[]string,
) (map[string]any, error) {
	return map[string]any{}, nil
}

// GetKeyByIDAndClientID implements op.OPStorage.
func (s *oidcStore) GetKeyByIDAndClientID(
	context.Context,
	string,
	string,
) (*jose.JSONWebKey, error) {
	return nil, ErrOIDCClientKeyNotFound
}

// ValidateJWTProfileScopes implements op.OPStorage.
func (s *oidcStore) ValidateJWTProfileScopes(_ context.Context, _ string, scopes []string) ([]string, error) {
	return scopes, nil
}

// Health implements op.Storage.
func (s *oidcStore) Health(context.Context) error { return nil }

func (s *oidcStore) setUserinfo(
	ctx context.Context,
	userinfo *zitadeloidc.UserInfo,
	username string,
	scopes []string,
) error {
	user, err := s.users.Get(ctx, username)
	if err != nil {
		return fmt.Errorf("error while loading OIDC user %q: %w", username, err)
	}

	userinfo.Subject = user.Username
	if slices.Contains(scopes, zitadeloidc.ScopeProfile) {
		userinfo.PreferredUsername = user.Username
		userinfo.Name = strings.TrimSpace(user.Firstname + " " + user.Lastname)
		userinfo.GivenName = user.Firstname
		userinfo.FamilyName = user.Lastname
	}

	if slices.Contains(scopes, zitadeloidc.ScopeEmail) {
		userinfo.Email = user.Mail
		userinfo.EmailVerified = zitadeloidc.Bool(user.Mail != "")
	}

	if slices.Contains(scopes, oidcScopeGroups) {
		groups := make([]string, 0, len(user.Groups))

		for _, raw := range user.Groups {
			dn, err := ldapv3.ParseDN(raw)
			if err != nil || len(dn.RDNs) == 0 || len(dn.RDNs[0].Attributes) == 0 {
				continue
			}

			groups = append(groups, dn.RDNs[0].Attributes[0].Value)
		}

		if len(groups) > 0 {
			userinfo.AppendClaims(oidcScopeGroups, groups)
		}
	}

	return nil
}
