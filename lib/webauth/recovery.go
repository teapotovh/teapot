package webauth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidRecoveryToken means the password recovery token is not valid.
var ErrInvalidRecoveryToken = errors.New("invalid password recovery token")

const (
	recoveryIssuerSuffix  = "/recover"
	recoveryTokenDuration = 30 * time.Minute
)

func recoveryIssuer(issuer string) string {
	return issuer + recoveryIssuerSuffix
}

// NewRecoveryToken creates a token that allows a user to reset their password.
func (wa *WebAuth) NewRecoveryToken(username string) (string, error) {
	now := time.Now()

	claims := jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(now.Add(recoveryTokenDuration)),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		Issuer:    recoveryIssuer(wa.issuer),
		Subject:   username,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	ss, err := token.SignedString([]byte(wa.secret))
	if err != nil {
		return "", fmt.Errorf("error while signing password recovery token for %q: %w", username, err)
	}

	return ss, nil
}

// ValidateRecoveryToken checks a password recovery token and returns its user.
func (wa *WebAuth) ValidateRecoveryToken(token string) (string, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&jwt.RegisteredClaims{},
		func(_ *jwt.Token) (any, error) {
			return []byte(wa.secret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(recoveryIssuer(wa.issuer)),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidRecoveryToken, err)
	}

	claims, ok := parsed.Claims.(*jwt.RegisteredClaims)
	if !ok || claims.Subject == "" {
		return "", ErrInvalidRecoveryToken
	}

	return claims.Subject, nil
}

// ResetPasswordURL returns the URL of the password recovery page.
func (wa *WebAuth) ResetPasswordURL() string {
	return wa.resetURL.String()
}
