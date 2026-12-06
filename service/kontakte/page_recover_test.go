package kontakte

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/tmplstring"
	"github.com/teapotovh/teapot/lib/webauth"
)

func TestRecoveryURL(t *testing.T) {
	t.Parallel()

	link, err := recoveryURL("https://user.example.com/recover?source=mail", "token value")
	require.NoError(t, err)
	require.Equal(t, "https://user.example.com/recover?source=mail&token=token+value", link)

	_, err = recoveryURL("://invalid", "token")
	require.Error(t, err)
}

func TestRecoveryMailTemplate(t *testing.T) {
	t.Parallel()

	tmpl, err := tmplstring.NewTMPL[recoveryMailData](recoveryMailTemplate)
	require.NoError(t, err)

	body, err := tmpl.Render(recoveryMailData{
		Name:     "Alice",
		Username: "alice",
		URL:      "https://user.example.com/recover/token",
	})
	require.NoError(t, err)

	require.Contains(t, body, "Hello Alice,")
	require.Contains(t, body, "the user alice")
	require.Contains(t, body, "https://user.example.com/recover/token")
	require.NotContains(t, body, "<")
	require.NotContains(t, body, "\r")
	require.True(t, strings.HasSuffix(body, "\n"))
}

func TestResetPasswdInvalidToken(t *testing.T) {
	t.Parallel()

	//nolint:gosec // the secret is only used in tests
	wa, err := webauth.NewWebAuth(nil, webauth.WebAuthConfig{
		JWTAuth: httpauth.JWTAuthConfig{
			Secret:   "secret",
			Issuser:  "kontakte",
			Duration: time.Hour,
			Prefix:   "/",
		},
		ResetPasswordURL: "https://user.example.com/recover",
	}, webauth.WebAuthOptions{
		LoginPath:  PathLogin,
		LogoutPath: PathLogout,
		App:        App,
	}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	k := Kontakte{webAuth: wa}

	request := httptest.NewRequest(http.MethodGet, PathRecover+"?"+recoveryTokenID+"=invalid", nil)
	response := httptest.NewRecorder()

	component, err := k.ResetPasswd(response, request)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, response.Code)

	var buf bytes.Buffer
	require.NoError(t, component.Render(testContext{}).Render(&buf))
	require.Contains(t, buf.String(), ErrRecoveryLinkInvalid.Error())
	require.Contains(t, buf.String(), `hx-post="`+PathRecover+`"`)
}
