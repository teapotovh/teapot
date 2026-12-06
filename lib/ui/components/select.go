package components

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var SelectStyle = ui.MustParseStyle(`
  font-size: var(--font-size-4);
  border: var(--theme-border-width) solid var(--theme-border-0);
  background: var(--theme-input-0);
  padding: calc(var(--size-1) / 2) var(--size-2);
  color: inherit;
  transition: outline 0.1s var(--ease-in-out-1);
  min-width: 0;

  &:focus-visible {
    outline: var(--theme-focus-width) solid var(--theme-link-0);
    outline-offset: var(--theme-focus-offset);
  }
`)

func Select(ctx ui.Context, children ...g.Node) g.Node {
	return h.Select(c.JoinAttrs("class", g.Group(children), ctx.Class(SelectStyle)))
}
