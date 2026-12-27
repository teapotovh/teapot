package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"github.com/zitadel/oidc/v3/pkg/op"
)

const (
	oidcAuthTokenKind    = "auth_request"
	oidcRefreshTokenKind = "refresh_token"

	oidcAccessTokenLifetime  = 5 * time.Minute
	oidcIDTokenLifetime      = time.Hour
	oidcAuthCodeLifetime     = time.Minute
	oidcAuthRequestLifetime  = 30 * time.Minute
	oidcRefreshTokenLifetime = 30 * 24 * time.Hour
)

var (
	// ErrInvalidOIDCToken means an OIDC token is not valid.
	ErrInvalidOIDCToken = errors.New("invalid OIDC token")
	// ErrUnexpectedOIDCKeyID means an OIDC token uses an unknown key id.
	ErrUnexpectedOIDCKeyID = errors.New("unexpected OIDC key id")
	// ErrInvalidOIDCKey means the OIDC signing key is not valid.
	ErrInvalidOIDCKey = errors.New("invalid OIDC key")
)

type oidcKey struct {
	key *ecdsa.PrivateKey
	id  string
}

// Ensure oidcKey implements op.SigningKey.
var _ op.SigningKey = (*oidcKey)(nil)

func parseOIDCKey(raw string) (oidcKey, error) {
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return oidcKey{}, fmt.Errorf("%w: missing PEM block", ErrInvalidOIDCKey)
	}

	var key *ecdsa.PrivateKey

	switch block.Type {
	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return oidcKey{}, fmt.Errorf("%w: %w", ErrInvalidOIDCKey, err)
		}

		var ok bool

		key, ok = parsed.(*ecdsa.PrivateKey)
		if !ok {
			return oidcKey{}, fmt.Errorf("%w: not an ECDSA private key", ErrInvalidOIDCKey)
		}

	case "EC PRIVATE KEY":
		parsed, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return oidcKey{}, fmt.Errorf("%w: %w", ErrInvalidOIDCKey, err)
		}

		key = parsed

	default:
		return oidcKey{}, fmt.Errorf("%w: unexpected PEM block %q", ErrInvalidOIDCKey, block.Type)
	}

	if key.Curve != elliptic.P256() {
		return oidcKey{}, fmt.Errorf("%w: unsupported curve %q", ErrInvalidOIDCKey, key.Curve.Params().Name)
	}

	public, err := key.PublicKey.Bytes()
	if err != nil {
		return oidcKey{}, fmt.Errorf("error while encoding OIDC public key: %w", err)
	}

	publicHash := sha256.Sum256(public)

	return oidcKey{
		key: key,
		id:  hex.EncodeToString(publicHash[:8]),
	}, nil
}

// SignatureAlgorithm implements op.SigningKey.
func (k *oidcKey) SignatureAlgorithm() jose.SignatureAlgorithm {
	return jose.ES256
}

// Key implements op.SigningKey.
func (k *oidcKey) Key() any {
	return k.key
}

// ID implements op.SigningKey.
func (k *oidcKey) ID() string {
	return k.id
}

func (k *oidcKey) sign(claims jwt.Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = k.id

	signed, err := token.SignedString(k.key)
	if err != nil {
		return "", fmt.Errorf("error while signing OIDC token: %w", err)
	}

	return signed, nil
}

func (k *oidcKey) parse(raw string, claims jwt.Claims, issuer string) error {
	token, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Header["kid"] != k.id {
				return nil, ErrUnexpectedOIDCKeyID
			}

			return &k.key.PublicKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return fmt.Errorf("error while parsing OIDC token: %w", err)
	}

	if !token.Valid {
		return ErrInvalidOIDCToken
	}

	return nil
}

type oidcPublicKey struct {
	key oidcKey
}

// Ensure oidcPublicKey implements op.Key.
var _ op.Key = (*oidcPublicKey)(nil)

// ID implements op.Key.
func (k *oidcPublicKey) ID() string {
	return k.key.id
}

// Algorithm implements op.Key.
func (k *oidcPublicKey) Algorithm() jose.SignatureAlgorithm {
	return jose.ES256
}

// Use implements op.Key.
func (k *oidcPublicKey) Use() string {
	return "sig"
}

// Key implements op.Key.
func (k *oidcPublicKey) Key() any {
	return &k.key.key.PublicKey
}

type oidcTokenClaims struct {
	jwt.RegisteredClaims

	Kind    string       `json:"kind"`
	Request *AuthRequest `json:"request"`
}

func (s *oidcStore) encodeRequest(
	kind string,
	request *AuthRequest,
	lifetime time.Duration,
) (string, error) {
	now := time.Now()
	claims := oidcTokenClaims{
		Issuer:    s.issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		Kind:      kind,
		Request:   request,
	}

	return s.key.sign(&claims)
}

func (s *oidcStore) encodeAuthRequest(request *AuthRequest) (string, error) {
	return s.encodeRequest(oidcAuthTokenKind, request, oidcAuthRequestLifetime)
}

func (s *oidcStore) parseRequest(raw string, kind string) (*AuthRequest, error) {
	var claims oidcTokenClaims

	if err := s.key.parse(raw, &claims, s.issuer); err != nil {
		return nil, err
	}

	if claims.Kind != kind || claims.Request == nil {
		return nil, fmt.Errorf("%w: invalid %s token", ErrInvalidOIDCToken, kind)
	}

	return claims.Request, nil
}

func (s *oidcStore) parseAuthRequest(raw string) (*AuthRequest, error) {
	return s.parseRequest(raw, oidcAuthTokenKind)
}

func (s *oidcStore) createAccessToken(request op.TokenRequest) (string, time.Time) {
	expiration := time.Now().Add(oidcAccessTokenLifetime)
	token := fmt.Sprintf("%d;%s", expiration.Unix(), strings.Join(request.GetScopes(), " "))

	return token, expiration
}

func parseAccessToken(raw string) (time.Time, []string, error) {
	rawExpiration, rawScopes, ok := strings.Cut(raw, ";")
	if !ok {
		return time.Time{}, nil, fmt.Errorf("%w: invalid access token", ErrInvalidOIDCToken)
	}

	expiration, err := strconv.ParseInt(rawExpiration, 10, 64)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("%w: invalid access token expiry", ErrInvalidOIDCToken)
	}

	return time.Unix(expiration, 0), strings.Fields(rawScopes), nil
}
