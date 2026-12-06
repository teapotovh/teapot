package components

import (
	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var HeaderStyle = ui.MustParseStyle(`
	height: var(--size-8);
	border-bottom: var(--theme-border-width) solid var(--theme-border-0);

	.logo {
	  justify-content: flex-end;
	  align-items: center;
	  padding-right: var(--size-4);

	  display: none;
	  @media (min-width: 1024px) {
	    display: flex;
	  }
	}

	.clamp {
	  display: flex;
	  flex-direction: row;
	  justify-content: space-between;
	  align-items: stretch;
	  min-width: 0;

	  div {
	    display: flex;
	    flex-direction: row;
	    align-items: stretch;
	    min-width: 0;
	  }

	  .right { align-items: center; gap: var(--size-1); }
	}
`)

func Header(ctx ui.Context, left g.Node, right g.Node) g.Node {
	return Grid(ctx, h.Nav, ctx.Class(HeaderStyle),
		OutsideLeft(ctx, h.Div, h.Class("logo"), Logo(ctx)),
		Clamp(ctx, h.Main, h.Class("clamp"), ctx.Class(WireframeStyle),
			h.Div(h.Class("left"), left),
			h.Div(h.Class("right"), right),
		),
	)
}

var HeaderTitleStyle = ui.MustParseStyle(`
	font-size: var(--font-size-1);
	font-weight: var(--font-weight-6);

	display: flex;
	align-items: center;
	white-space: nowrap;

	margin-right: var(--size-1);

	@media (min-width: 1024px) {
	  font-size: var(--font-size-3);
	  margin-right: var(--size-2);
	}

	& a {
			color: var(--theme-foreground-0);
			text-decoration: none;
	}

	& a:visited {
			color: var(--theme-foreground-0);
	}

	& a:hover {
			color: var(--theme-brand-0);
	}
`)

func HeaderTitle(ctx ui.Context, opts ...g.Node) g.Node {
	return h.H1(ctx.Class(HeaderTitleStyle), h.A(append(g.Group{hx.Boost("true")}, opts...)...))
}

var HeaderLinkStyle = ui.MustParseStyle(`
	font-size: var(--font-size-0);
	color: var(--theme-foreground-1);
	text-decoration: none;

	display: flex;
	align-items: center;
	padding: 0 var(--size-2);
	border-bottom: var(--theme-focus-width) solid transparent;

	&:visited {
		color: var(--theme-foreground-1);
	}

	&:hover {
		color: var(--theme-foreground-0);
		background: var(--theme-background-2);
	}

	&[aria-current="page"] {
		color: var(--theme-foreground-0);
		background: var(--theme-background-3);
		border-bottom-color: var(--theme-brand-1);
		font-weight: var(--font-weight-6);
	}

	@media (min-width: 1024px) {
	  font-size: var(--font-size-2);
	  padding: 0 var(--size-3);
	}
`)

// HeaderLink renders a header navigation tab.
func HeaderLink(ctx ui.Context, active bool, opts ...g.Node) g.Node {
	attrs := []g.Node{c.JoinAttrs("class", g.Group(opts), ctx.Class(HeaderLinkStyle))}
	if active {
		attrs = append(attrs, h.Aria("current", "page"))
	}

	return h.A(attrs...)
}

var HeaderUserStyle = ui.MustParseStyle(`
	font-size: var(--font-size-0);
	color: var(--theme-muted-0);

	padding: 0 var(--size-1);
	max-width: 8rem;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
`)

func HeaderUser(ctx ui.Context, username string) g.Node {
	return h.Span(ctx.Class(HeaderUserStyle), g.Textf("Hi %s!", username))
}

var HeaderActionStyle = ui.MustParseStyle(`
	font-size: var(--font-size-0);
	color: var(--theme-muted-0);
	text-decoration: none;

	display: flex;
	align-items: center;
	padding: var(--size-1) var(--size-2);
	border: var(--theme-border-width) solid var(--theme-border-0);

	&:visited {
		color: var(--theme-muted-0);
	}

	&:hover {
		color: var(--theme-foreground-0);
		background: var(--theme-background-2);
	}
`)

// HeaderAction renders a compact header action link, such as login or logout.
func HeaderAction(ctx ui.Context, opts ...g.Node) g.Node {
	return h.A(c.JoinAttrs("class", g.Group(opts), ctx.Class(HeaderActionStyle)))
}
