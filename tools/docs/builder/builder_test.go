package builder_test

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/tools/docs/builder"
)

func pageContent(title, body string) []byte {
	return []byte(
		"---\n" +
			`{"title": "` + title + `", "description": "Test page.", "createdAt": "2025-05-13T00:00:00Z"}` +
			"\n---\n" + body,
	)
}

func TestBuild(t *testing.T) {
	t.Parallel()

	content := fstest.MapFS{
		"index.md":       &fstest.MapFile{Data: pageContent("Home", "# Home\n")},
		"guide/index.md": &fstest.MapFile{Data: pageContent("Guide", "# Guide\n")},
		"guide/page.md": &fstest.MapFile{
			Data: pageContent("Guide page", "# Guide page\n"),
		},
		"guide/logo.svg": &fstest.MapFile{Data: []byte("<svg></svg>")},
		"guide/example.md": &fstest.MapFile{
			Data: pageContent("Example", "```example\nkontakte-login-recover\n```\n"),
		},
		"kontakte/index.md": &fstest.MapFile{Data: pageContent("Kontakte", "# Kontakte\n")},
		"kontakte/recovery.md": &fstest.MapFile{
			Data: pageContent("Recovery", "# Recovery\n"),
		},
	}

	renderer, err := ui.NewRenderer(ui.RendererConfig{AssetPath: "/static"}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	dir := t.TempDir()
	b := builder.New(content, renderer, "Teapot Docs", "CNAME")
	require.NoError(t, b.Build(context.Background(), dir, "docs.teapot.ovh"))

	index, err := fs.ReadFile(os.DirFS(dir), "index.html")
	require.NoError(t, err)
	require.Contains(t, string(index), "<title>Home</title>")
	require.Contains(t, string(index), "<h1>Home</h1>")
	require.Contains(t, string(index), "docs-tree")
	require.Contains(t, string(index), "Kontakte/")
	require.Contains(t, string(index), `href="/kontakte/recovery/index.html"`)
	require.Contains(t, string(index), "Test page.")

	kontakte, err := fs.ReadFile(os.DirFS(dir), "kontakte/index.html")
	require.NoError(t, err)
	require.NotContains(t, string(kontakte), "docs-tree")

	page, err := fs.ReadFile(os.DirFS(dir), "guide/page/index.html")
	require.NoError(t, err)
	require.Contains(t, string(page), "<h1>Guide page</h1>")

	logo, err := fs.ReadFile(os.DirFS(dir), "guide/logo.svg")
	require.NoError(t, err)
	require.Equal(t, "<svg></svg>", string(logo))

	examplePage, err := fs.ReadFile(os.DirFS(dir), "guide/example/index.html")
	require.NoError(t, err)
	require.Contains(t, string(examplePage), `<iframe src="/examples/kontakte-login-recover/"`)
	require.Contains(t, string(examplePage), `class="docs-example-browser"`)

	example, err := fs.ReadFile(os.DirFS(dir), "examples/kontakte-login-recover/index.html")
	require.NoError(t, err)
	require.Contains(t, string(example), `a[href="/recover"]`)

	cname, err := fs.ReadFile(os.DirFS(dir), "CNAME")
	require.NoError(t, err)
	require.Equal(t, "docs.teapot.ovh\n", string(cname))

	for depPath := range renderer.Dependencies() {
		depFile := filepath.Join(dir, strings.TrimPrefix(depPath, "/"))
		require.FileExists(t, depFile)
	}
}
