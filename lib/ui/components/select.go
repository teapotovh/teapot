package components

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var SelectStyle = ui.MustParseStyle(`
	width: 100%;
	min-width: 0;
	font-size: var(--font-size-1);
	font-family: inherit;
	color: var(--theme-foreground-0);
	border: var(--theme-border-width) solid var(--theme-border-0);
  background: var(--theme-input-0);
	padding: var(--size-1) var(--size-2);
	transition: border-color 0.1s var(--ease-in-out-1);

	&:hover:not([disabled]) {
		border-color: var(--theme-border-1);
	}

	&:focus-visible {
		outline: var(--theme-focus-width) solid var(--theme-link-0);
		outline-offset: var(--theme-focus-offset);
	}
`)

func Select(ctx ui.Context, children ...g.Node) g.Node {
	return h.Select(c.JoinAttrs("class", g.Group(children), ctx.Class(SelectStyle)))
}
