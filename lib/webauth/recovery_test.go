package webauth

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/httpauth"
)

const (
	testSecret = "secret"
	testIssuer = "kontakte"
)

func newTestWebAuth(t *testing.T) *WebAuth {
	t.Helper()

	//nolint:gosec // the secret is only used in tests
	wa, err := NewWebAuth(nil, WebAuthConfig{
		JWTAuth: httpauth.JWTAuthConfig{
			Secret:   testSecret,
			Issuser:  testIssuer,
			Duration: time.Hour,
			Prefix:   "/",
		},
		ResetPasswordURL: "https://user.example.com/recover",
	}, WebAuthOptions{
		LoginPath:  "/login",
		LogoutPath: "/logout",
		App:        "Kontakte",
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	return wa
}

func TestRecoveryTokenRoundTrip(t *testing.T) {
	t.Parallel()

	wa := newTestWebAuth(t)

	token, err := wa.NewRecoveryToken("alice")
	require.NoError(t, err)

	username, err := wa.ValidateRecoveryToken(token)
	require.NoError(t, err)
	require.Equal(t, "alice", username)

	require.Equal(t, "https://user.example.com/recover", wa.ResetPasswordURL())
}

func TestRecoveryTokenCannotAuthenticate(t *testing.T) {
	t.Parallel()

	wa := newTestWebAuth(t)

	token, err := wa.NewRecoveryToken("alice")
	require.NoError(t, err)

	var auth *httpauth.Auth

	handler := wa.auth.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		auth = httpauth.GetAuth(r)
	}))

	request, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)

	request.AddCookie(&http.Cookie{
		Name:     "teapot-auth",
		Value:    token,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	handler.ServeHTTP(httptest.NewRecorder(), request)

	require.Nil(t, auth)
}

func TestRecoveryTokenInvalid(t *testing.T) {
	t.Parallel()

	wa := newTestWebAuth(t)

	token, err := wa.NewRecoveryToken("alice")
	require.NoError(t, err)

	_, err = wa.ValidateRecoveryToken(token + "tampered")
	require.ErrorIs(t, err, ErrInvalidRecoveryToken)

	_, err = wa.ValidateRecoveryToken(strings.ReplaceAll(token, ".", ""))
	require.ErrorIs(t, err, ErrInvalidRecoveryToken)
}

func TestRecoveryTokenExpired(t *testing.T) {
	t.Parallel()

	wa := newTestWebAuth(t)

	claims := jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		Issuer:    recoveryIssuer(testIssuer),
		Subject:   "alice",
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	require.NoError(t, err)

	_, err = wa.ValidateRecoveryToken(token)
	require.ErrorIs(t, err, ErrInvalidRecoveryToken)
}
