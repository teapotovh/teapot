package httpauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/teapotovh/teapot/lib/ldap"
)

const (
	cookieName = "teapot-auth"
)

type JWTAuth struct {
	logger *slog.Logger

	secret   string
	issuer   string
	duration time.Duration
	prefix   string
	secure   bool

	authenticator ldap.Authenticator
	metrics       metrics
}

type JWTAuthConfig struct {
	// Secret is the JWT signing secret. When multiple instances of the
	// application are deployed, all instances must use the same secret.
	Secret string
	// Issuer is the name of the application (the issuer of the tokens)
	Issuser string
	// Duration is the duration of the JWT
	Duration time.Duration
	// Prefix is the HTTP prefix under which the web application is served
	Prefix string
	// Secrue marks the generated cookies as Secure: true, meaning they're HTTPS-only.
	// Disable during development.
	Secure bool
}

func NewJWTAuth(authenticator ldap.Authenticator, config JWTAuthConfig, logger *slog.Logger) *JWTAuth {
	ja := &JWTAuth{
		logger: logger,

		secret:   config.Secret,
		issuer:   config.Issuser,
		duration: config.Duration,
		prefix:   config.Prefix,
		secure:   config.Secure,

		authenticator: authenticator,
	}
	ja.metrics.init(metricsSubsystemJWT)

	return ja
}

func (ja *JWTAuth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jwtAuth := ja.checkAuthCookie(r)
		if jwtAuth != nil && jwtAuth.Issuer == ja.issuer {
			auth := Auth{
				ExpiresAt: &jwtAuth.ExpiresAt.Time,
				Username:  jwtAuth.Subject,
				Admin:     jwtAuth.Admin,
			}
			r = r.WithContext(context.WithValue(r.Context(), authContextKey, &auth))
		}

		next.ServeHTTP(w, r)
	})
}

func (ja *JWTAuth) Authenticate(ctx context.Context, username, password string) (*http.Cookie, *Auth, error) {
	user, err := authenticate(ctx, ja.authenticator, username, password, &ja.metrics, ja.logger)
	if err != nil {
		return nil, nil, err
	}

	auth := Auth{
		ExpiresAt: nil,
		Username:  user.Username,
		Admin:     user.Admin,
	}

	cookie, err := ja.authCookie(user.Username, user.Admin)
	if err != nil {
		return nil, nil, fmt.Errorf("error while generating JWT cookie: %w", err)
	}

	return cookie, &auth, nil
}

func (ja *JWTAuth) DeAuthenticate() http.Cookie {
	return http.Cookie{ //nolint:gosec
		Name:     cookieName,
		Value:    "",
		Path:     ja.prefix,
		Secure:   ja.secure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

type jwtAuth struct {
	jwt.RegisteredClaims

	Admin bool `json:"admin,omitempty"`
}

func (ja *JWTAuth) authCookie(username string, admin bool) (*http.Cookie, error) {
	now := time.Now()
	expiry := now.Add(ja.duration)

	claims := &jwtAuth{
		ExpiresAt: jwt.NewNumericDate(expiry),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		Issuer:    ja.issuer,
		Subject:   username,
		Admin:     admin,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	ss, err := token.SignedString([]byte(ja.secret))
	if err != nil {
		return nil, fmt.Errorf("error while signing JWT for %q: %w", username, err)
	}

	return &http.Cookie{ //nolint:gosec
		Name:     cookieName,
		Value:    ss,
		Path:     ja.prefix,
		Expires:  expiry,
		Secure:   ja.secure,
		HttpOnly: true,
		// SameSite Strict blocks cross-site form posts, which protects from CSRF.
		SameSite: http.SameSiteStrictMode,
	}, nil
}

func (ja *JWTAuth) checkAuthCookie(r *http.Request) *jwtAuth {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		if !errors.Is(err, http.ErrNoCookie) {
			ja.logger.ErrorContext(r.Context(), "unexpected error while fetching authentication cookie", "err", err)
		}

		return nil
	}

	if cookie == nil || len(cookie.Value) <= 0 {
		return nil
	}

	token, err := jwt.ParseWithClaims(cookie.Value, &jwtAuth{}, func(token *jwt.Token) (any, error) {
		return []byte(ja.secret), nil
	})
	if err != nil {
		ja.logger.WarnContext(r.Context(), "error while validating authentication cookie", "err", err)
		return nil
	} else if claims, ok := token.Claims.(*jwtAuth); ok {
		return claims
	} else {
		ja.logger.WarnContext(r.Context(), "validation token is of unexpected type", "err", err)
		return nil
	}
}
