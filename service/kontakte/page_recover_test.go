package kontakte

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/tmplstring"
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
