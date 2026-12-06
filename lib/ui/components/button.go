package components

import (
	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var ButtonStyle = ui.MustParseStyle(`
	display: inline-flex;
	align-items: center;
	justify-content: center;
	gap: var(--size-1);
	padding: var(--size-1) var(--size-2);
	border: var(--theme-border-width) solid var(--theme-button-border-color, transparent);
	background: var(--theme-button-background, transparent);
	color: var(--theme-button-color, var(--theme-foreground-0));
	font-size: var(--font-size-1);
	font-weight: var(--font-weight-5);
	line-height: var(--font-lineheight-2);
	text-decoration: none;
	white-space: nowrap;
	cursor: pointer;
	transition: background 0.1s var(--ease-in-out-1), border-color 0.1s var(--ease-in-out-1),
		color 0.1s var(--ease-in-out-1);

	&:focus-visible {
		outline: var(--theme-focus-width) solid var(--theme-link-0);
		outline-offset: var(--theme-focus-offset);
	}

	&[disabled] {
		--theme-button-background: var(--theme-background-3);
		--theme-button-border-color: var(--theme-border-0);
		--theme-button-color: var(--theme-muted-0);
		cursor: not-allowed;
	}
`)

var (
	// ButtonPrimaryStyle is the main action button style.
	ButtonPrimaryStyle = ui.MustParseStyle(`
		--theme-button-color: var(--theme-background-0);
		--theme-button-background: var(--theme-brand-1);
		--theme-button-border-color: var(--theme-brand-1);

		&:visited {
			--theme-button-color: var(--theme-background-0);
		}

		&:hover:not([disabled]) {
			--theme-button-background: var(--theme-link-1);
		}
	`)

	// ButtonSecondaryStyle is the neutral button style.
	ButtonSecondaryStyle = ui.MustParseStyle(`
		--theme-button-color: var(--theme-foreground-0);
		--theme-button-background: var(--theme-surface-0);
		--theme-button-border-color: var(--theme-border-0);

		&:visited {
			--theme-button-color: var(--theme-foreground-0);
		}

		&:hover:not([disabled]) {
			--theme-button-background: var(--theme-background-3);
			--theme-button-border-color: var(--theme-border-1);
		}
	`)

	// ButtonDangerStyle is the destructive button style.
	ButtonDangerStyle = ui.MustParseStyle(`
		--theme-button-color: var(--theme-error-foreground-0);
		--theme-button-background: var(--theme-error-0);
		--theme-button-border-color: var(--theme-error-0);

		&:visited {
			--theme-button-color: var(--theme-error-foreground-0);
		}

		&:hover:not([disabled]) {
			--theme-button-background: var(--theme-error-1);
		}

		&:focus-visible {
			outline-color: var(--theme-error-1);
		}
	`)
)

func Button(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonStyle, ButtonPrimaryStyle)))
}

// SecondaryButton renders a neutral button.
func SecondaryButton(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonStyle, ButtonSecondaryStyle)))
}

// DangerButton renders a destructive button.
func DangerButton(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonStyle, ButtonDangerStyle)))
}

func DialogButton(ctx ui.Context, dialogURL string, children ...g.Node) g.Node {
	return h.Button(
		h.Type("button"),
		hx.Get(dialogURL),
		hx.Target("#"+DialogID+" #"+DialogContentID),
		hx.Swap("inner"),
		c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonStyle, ButtonPrimaryStyle)),
	)
}

// SecondaryDialogButton renders a neutral button that opens a dialog.
func SecondaryDialogButton(ctx ui.Context, dialogURL string, children ...g.Node) g.Node {
	return h.Button(
		h.Type("button"),
		hx.Get(dialogURL),
		hx.Target("#"+DialogID+" #"+DialogContentID),
		hx.Swap("inner"),
		c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonStyle, ButtonSecondaryStyle)),
	)
}
