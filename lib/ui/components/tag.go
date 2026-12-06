package components

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var TagStyle = ui.MustParseStyle(`
	display: inline-flex;
	align-items: center;
	padding: 0 var(--size-1);
	border: var(--theme-border-width) solid var(--theme-tag-border-color, transparent);
	background: var(--theme-tag-background, transparent);
	color: var(--theme-tag-color, var(--theme-muted-0));
	font-size: var(--font-size-0);
	font-weight: var(--font-weight-5);
	line-height: var(--font-lineheight-2);
	white-space: nowrap;
`)

var TagDangerStyle = ui.MustParseStyle(`
	--theme-tag-border-color: var(--theme-error-0);
	--theme-tag-background: var(--theme-error-0);
	--theme-tag-color: var(--theme-error-foreground-0);
`)

func Tag(ctx ui.Context, children ...g.Node) g.Node {
	return h.Span(c.JoinAttrs("class", g.Group(children), ctx.Class(TagStyle)))
}

// DangerTag renders a danger colored tag.
func DangerTag(ctx ui.Context, children ...g.Node) g.Node {
	return h.Span(c.JoinAttrs("class", g.Group(children), ctx.Class(TagStyle, TagDangerStyle)))
}
