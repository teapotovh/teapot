package builder

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/tools/docs/examples"
	"github.com/teapotovh/teapot/tools/docs/markdown"
	"github.com/teapotovh/teapot/tools/docs/sections"
)

// ErrBuildCanceled reports a build stopped by a signal.
var ErrBuildCanceled = errors.New("build canceled")

// ErrNotDirectory reports an output path that is not a directory.
var ErrNotDirectory = errors.New("not a directory")

// ErrUnknownExample reports an example name that is not registered.
var ErrUnknownExample = errors.New("unknown example")

var pageStyle = ui.MustParseStyle(`
	max-width: calc(var(--size-15) * 2);
	margin: 0 auto;
	padding: var(--size-3) var(--size-2);
`)

var contentStyle = ui.MustParseStyle(`
	font-family: var(--font-system-ui);
	font-size: var(--font-size-1);
	line-height: var(--font-lineheight-4);

	& h1 {
		max-inline-size: none;
		margin-block-start: var(--size-5);
		margin-block-end: var(--size-2);
		font-size: var(--font-size-5);
		font-weight: var(--font-weight-7);
		line-height: var(--font-lineheight-1);
	}

	& h1:first-child {
		margin-block-start: 0;
	}

	& h2 {
		max-inline-size: none;
		margin-block-start: var(--size-6);
		margin-block-end: var(--size-2);
		font-size: var(--font-size-4);
		font-weight: var(--font-weight-6);
		line-height: var(--font-lineheight-2);
	}

	& p {
		max-inline-size: none;
		margin-block: 0 var(--size-2);
		font-size: var(--font-size-1);
	}

	& ul,
	& ol {
		margin-block: 0 var(--size-3);
		font-size: var(--font-size-1);
	}

	& li {
		margin-block: var(--size-1);
	}

	& table {
		width: 100%;
		margin-block: 0 var(--size-4);
		border: var(--theme-border-width) solid var(--theme-border-0);
		border-collapse: collapse;
		background: var(--theme-background-0);
		font-size: var(--font-size-1);
	}

	& th,
	& td {
		padding: var(--size-2) var(--size-3);
		border: var(--theme-border-width) solid var(--theme-border-0);
		text-align: left;
		vertical-align: top;
	}

	& th {
		background: var(--theme-background-2);
		font-weight: var(--font-weight-6);
	}

	& tbody tr:nth-child(even) {
		background: var(--theme-background-1);
	}

	& pre {
		margin-block: 0 var(--size-4);
		padding: var(--size-3);
		overflow-x: auto;
		border: var(--theme-border-width) solid var(--theme-border-0);
		background: var(--theme-surface-0);
		font-family: var(--font-mono);
		font-size: var(--font-size-0);
		line-height: var(--font-lineheight-3);
		max-inline-size: none;
		tab-size: 2;
		white-space: pre;
	}

	& pre code {
		padding: 0;
		border: 0;
		background: transparent;
		font-family: inherit;
		font-size: inherit;
		white-space: inherit;
	}

	& :not(pre) > code {
		padding: 0 var(--size-1);
		border: var(--theme-border-width) solid var(--theme-border-0);
		background: var(--theme-surface-0);
		font-family: var(--font-mono);
		font-size: var(--font-size-0);
	}

	& a {
		color: var(--theme-link-0);
	}

	& a:visited {
		color: var(--theme-link-1);
	}

`)

var exampleStyle = ui.MustParseStyle(`
	& .docs-example {
		margin: var(--size-4) 0;
	}

	& .docs-example-browser {
		width: 100%;
		border: var(--theme-border-width) solid var(--theme-border-0);
	}

	& .docs-example-bar {
		display: flex;
		align-items: center;
		padding: var(--size-1) var(--size-2);
		border-bottom: var(--theme-border-width) solid var(--theme-border-0);
		background: var(--theme-background-2);
	}

	& .docs-example-url {
		overflow: hidden;
		color: var(--theme-muted-0);
		font-size: var(--font-size-0);
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	& .docs-example iframe {
		width: 100%;
		pointer-events: none;
	}
`)

var exampleBlockPattern = regexp.MustCompile(
	`(?s)<pre><code class="language-example">\s*([a-z0-9-]+)\s*</code></pre>`,
)

type Builder struct {
	contentFS fs.FS
	renderer  *ui.Renderer
	appName   string
	cnameFile string
	tree      tree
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

	b.tree = buildTree(content)

	if err := b.writeExamples(ctx, buildDir); err != nil {
		return err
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

func (b *Builder) writeExamples(ctx context.Context, buildDir string) error {
	for _, example := range examples.All() {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%w: %w", ErrBuildCanceled, err)
		}

		var buf bytes.Buffer

		opts := c.HTML5Props{
			Title:    example.Title,
			Language: "en",
			Head:     g.Group{h.StyleEl(g.Raw(highlightCSS(example.Highlight)))},
		}

		if err := b.renderer.RenderPage(ctx, &buf, ui.EmptyAlreadyLoaded(), opts, example.Component); err != nil {
			return fmt.Errorf("error while rendering example %q: %w", example.Name, err)
		}

		path := filepath.Join(buildDir, "examples", example.Name, "index.html")
		if err := writeFile(path, buf.Bytes()); err != nil {
			return fmt.Errorf("error while writing example %q: %w", example.Name, err)
		}
	}

	return nil
}

func (b *Builder) writePage(ctx context.Context, page sections.Page, buildDir string) error {
	content, err := expandExamples(page.Content)
	if err != nil {
		return fmt.Errorf("error while expanding examples for page %q: %w", page.Source, err)
	}

	page.Content = content

	var buf bytes.Buffer

	opts := c.HTML5Props{
		Title:    page.Title,
		Language: "en",
	}

	component := pageComponent{page: page, appName: b.appName, tree: b.tree}
	if err := b.renderer.RenderPage(ctx, &buf, ui.EmptyAlreadyLoaded(), opts, component); err != nil {
		return fmt.Errorf("error while rendering page %q: %w", page.Source, err)
	}

	if err := writeFile(filepath.Join(buildDir, page.URL), buf.Bytes()); err != nil {
		return fmt.Errorf("error while writing page %q: %w", page.Source, err)
	}

	return nil
}

func expandExamples(content string) (string, error) {
	var firstErr error

	result := exampleBlockPattern.ReplaceAllStringFunc(content, func(block string) string {
		if firstErr != nil {
			return block
		}

		matches := exampleBlockPattern.FindStringSubmatch(block)
		if len(matches) != 2 {
			return block
		}

		example, ok := examples.Find(matches[1])
		if !ok {
			firstErr = fmt.Errorf("%w: %q", ErrUnknownExample, matches[1])

			return block
		}

		return exampleHTML(example)
	})

	return result, firstErr
}

func exampleHTML(example examples.Example) string {
	return fmt.Sprintf(
		`<figure class="docs-example"><div class="docs-example-browser"><div class="docs-example-bar"><span class="docs-example-url">%s</span></div><iframe src="/examples/%s/" title="%s" tabindex="-1" style="height:%s"></iframe></div></figure>`,
		html.EscapeString(example.URL),
		html.EscapeString(example.Name),
		html.EscapeString(example.Title),
		html.EscapeString(example.Height),
	)
}

func highlightCSS(selectors []string) string {
	var builder strings.Builder

	for _, selector := range selectors {
		fmt.Fprintf(
			&builder,
			"%s { outline: var(--theme-focus-width) solid var(--theme-highlight-0); outline-offset: var(--theme-focus-offset); }\n",
			selector,
		)
	}

	return builder.String()
}

type pageComponent struct {
	page    sections.Page
	appName string
	tree    tree
}

func (p pageComponent) Render(ctx ui.Context) g.Node {
	article := []g.Node{g.Raw(p.page.Content)}
	if p.page.Source == "index.md" && len(p.tree) > 0 {
		article = append(article, p.tree.Render(ctx))
	}

	return g.Group{
		components.Header(ctx,
			g.Group{components.HeaderTitle(ctx, h.Href("/"), g.Text(p.appName))},
			g.Group{},
		),
		h.Main(ctx.Class(pageStyle),
			h.Article(ctx.Class(contentStyle, exampleStyle), g.Group(article)),
		),
		components.Dialog(ctx),
	}
}
