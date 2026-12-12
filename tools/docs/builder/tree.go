package builder

import (
	"fmt"
	"path"
	"slices"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/tools/docs/markdown"
	"github.com/teapotovh/teapot/tools/docs/sections"
)

type treeRow struct {
	Title       string
	Description string
	URL         string
	Depth       int
	Directory   bool
}

type tree []treeRow

var (
	treeStyle = ui.MustParseStyle(`
		display: grid;
		grid-template-columns: minmax(0, max-content) minmax(0, 1fr);
		column-gap: var(--size-3);
		row-gap: var(--size-1);
		margin-block-start: var(--size-4);
	`)

	treeRowStyle = ui.MustParseStyle(`
		display: contents;
	`)

	treeLinkStyle = ui.MustParseStyle(`
		padding-inline-start: calc(var(--size-3) * var(--theme-docs-tree-depth, 0));
	`)

	treeDirStyle = ui.MustParseStyle(`
		font-weight: var(--font-weight-6);
	`)

	treeDescStyle = ui.MustParseStyle(`
		color: var(--theme-muted-0);
	`)
)

func buildTree(content map[string]*sections.Section) tree {
	children := map[string][]string{}

	for dir := range content {
		if dir != "." {
			parent := path.Dir(dir)
			children[parent] = append(children[parent], dir)
		}
	}

	for _, dirs := range children {
		slices.Sort(dirs)
	}

	var rows tree

	var walk func(dir string, depth int)

	walk = func(dir string, depth int) {
		section := content[dir]
		if section == nil {
			return
		}

		index, pages := splitPages(section, dir)

		if dir != "." {
			title := path.Base(dir)
			description := ""
			url := "/" + dir + "/"

			if index != nil {
				title = index.Title
				description = index.Description
				url = markdown.Link(index.Source)
			}

			rows = append(rows, treeRow{
				Title:       title + "/",
				Description: description,
				URL:         url,
				Depth:       depth,
				Directory:   true,
			})

			depth++
		}

		for _, page := range pages {
			rows = append(rows, treeRow{
				Title:       page.Title,
				Description: page.Description,
				URL:         markdown.Link(page.Source),
				Depth:       depth,
			})
		}

		for _, child := range children[dir] {
			walk(child, depth)
		}
	}

	walk(".", 0)

	return rows
}

func splitPages(section *sections.Section, dir string) (*sections.Page, []sections.Page) {
	var index *sections.Page

	pages := make([]sections.Page, 0, len(section.Pages))
	indexSource := path.Join(dir, "index.md")

	for i := range section.Pages {
		if section.Pages[i].Source == indexSource {
			index = &section.Pages[i]

			continue
		}

		pages = append(pages, section.Pages[i])
	}

	slices.SortFunc(pages, func(a, b sections.Page) int {
		return strings.Compare(a.Title, b.Title)
	})

	return index, pages
}

func (t tree) Render(ctx ui.Context) g.Node {
	if len(t) == 0 {
		return g.Group{}
	}

	return h.Nav(ctx.Class(treeStyle), h.Aria("label", "Documentation"),
		g.Map([]treeRow(t), func(row treeRow) g.Node {
			linkStyles := []*ui.Style{treeLinkStyle}
			if row.Directory {
				linkStyles = append(linkStyles, treeDirStyle)
			}

			return h.Div(ctx.Class(treeRowStyle),
				h.A(
					ctx.Class(linkStyles...),
					h.Href(row.URL),
					g.Attr("style", fmt.Sprintf("--theme-docs-tree-depth: %d", row.Depth)),
					g.Text(row.Title),
				),
				h.Span(ctx.Class(treeDescStyle), g.Text(row.Description)),
			)
		}),
	)
}
