package builder

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/tools/docs/markdown"
	"github.com/teapotovh/teapot/tools/docs/sections"
)

// ErrBuildCanceled reports a build stopped by a signal.
var ErrBuildCanceled = errors.New("build canceled")

// ErrNotDirectory reports an output path that is not a directory.
var ErrNotDirectory = errors.New("not a directory")

var contentStyle = ui.MustParseStyle(`
	line-height: 1.6;

	& pre { overflow-x: auto; }
	& img { max-width: 100%; }
`)

type Builder struct {
	contentFS fs.FS
	renderer  *ui.Renderer
	appName   string
	cnameFile string
}

func New(contentFS fs.FS, renderer *ui.Renderer, appName string, cnameFile string) *Builder {
	return &Builder{
		contentFS: contentFS,
		renderer:  renderer,
		appName:   appName,
		cnameFile: cnameFile,
	}
}

func validateBuildDir(buildDir string) error {
	info, err := os.Stat(buildDir)
	if info != nil && !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrNotDirectory, buildDir)
	}

	if err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

func (b *Builder) Build(ctx context.Context, buildDir string, cname string) error {
	if err := validateBuildDir(buildDir); err != nil {
		return err
	}

	content, err := sections.FromFS(b.contentFS, markdown.Parse)
	if err != nil {
		return fmt.Errorf("error while reading content: %w", err)
	}

	for _, section := range content {
		for _, file := range section.Files {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%w: %w", ErrBuildCanceled, err)
			}

			if err := copyFile(b.contentFS, file.URL, buildDir); err != nil {
				return fmt.Errorf("error while copying file %q: %w", file.URL, err)
			}
		}

		for _, page := range section.Pages {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%w: %w", ErrBuildCanceled, err)
			}

			if err := b.writePage(ctx, page, buildDir); err != nil {
				return err
			}
		}
	}

	if err := writeFile(filepath.Join(buildDir, b.cnameFile), []byte(cname+"\n")); err != nil {
		return fmt.Errorf("error while writing CNAME: %w", err)
	}

	for depPath, data := range b.renderer.Dependencies() {
		dest := filepath.Join(buildDir, strings.TrimPrefix(depPath, "/"))
		if err := writeFile(dest, data); err != nil {
			return fmt.Errorf("error while writing dependency %q: %w", depPath, err)
		}
	}

	return nil
}

func (b *Builder) writePage(ctx context.Context, page sections.Page, buildDir string) error {
	var buf bytes.Buffer

	opts := c.HTML5Props{
		Title:    page.Title,
		Language: "en",
	}

	component := pageComponent{page: page, appName: b.appName}
	if err := b.renderer.RenderPage(ctx, &buf, ui.EmptyAlreadyLoaded(), opts, component); err != nil {
		return fmt.Errorf("error while rendering page %q: %w", page.Source, err)
	}

	if err := writeFile(filepath.Join(buildDir, page.URL), buf.Bytes()); err != nil {
		return fmt.Errorf("error while writing page %q: %w", page.Source, err)
	}

	return nil
}

type pageComponent struct {
	page    sections.Page
	appName string
}

func (p pageComponent) Render(ctx ui.Context) g.Node {
	return g.Group{
		components.Header(ctx,
			g.Group{components.HeaderTitle(ctx, h.Href("/"), g.Text(p.appName))},
			g.Group{},
		),
		components.Body(ctx,
			h.Article(ctx.Class(contentStyle), g.Raw(p.page.Content)),
		),
		components.Dialog(ctx),
	}
}
