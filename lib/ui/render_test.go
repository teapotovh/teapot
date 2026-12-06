package ui

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
)

func TestRenderPageAddsFavicon(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(RendererConfig{AssetPath: "/static"}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	var body bytes.Buffer

	err = renderer.RenderPage(context.Background(), &body, EmptyAlreadyLoaded(), c.HTML5Props{
		Title:    "test",
		Language: "en",
	}, ComponentFunc(func(ctx Context) g.Node {
		return g.Text("body")
	}))
	require.NoError(t, err)

	faviconPath, err := renderer.dependencyPath(favicon)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(faviconPath, ".svg"))
	require.Contains(t, body.String(), `<link rel="icon" type="image/svg+xml" href="`+faviconPath+`">`)
}
