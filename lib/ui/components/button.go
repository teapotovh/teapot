package components

import (
	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

const buttonBaseStyle = `
	display: inline-flex;
	align-items: center;
	justify-content: center;
	gap: var(--size-1);
	padding: var(--size-1) var(--size-2);
	border: var(--theme-border-width) solid transparent;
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
		background: var(--theme-background-3);
		border-color: var(--theme-border-0);
		color: var(--theme-muted-0);
		cursor: not-allowed;
	}
`

var (
	// ButtonPrimaryStyle is the main action button style.
	ButtonPrimaryStyle = ui.MustParseStyle(buttonBaseStyle + `
		color: var(--theme-background-0);
		background: var(--theme-brand-1);

		&:visited {
			color: var(--theme-background-0);
		}

		&:hover:not([disabled]) {
			background: var(--theme-link-1);
		}
	`)

	// ButtonSecondaryStyle is the neutral button style.
	ButtonSecondaryStyle = ui.MustParseStyle(buttonBaseStyle + `
		color: var(--theme-foreground-0);
		background: var(--theme-surface-0);
		border-color: var(--theme-border-0);

		&:visited {
			color: var(--theme-foreground-0);
		}

		&:hover:not([disabled]) {
			background: var(--theme-background-3);
			border-color: var(--theme-border-1);
		}
	`)

	// ButtonDangerStyle is the destructive action button style.
	ButtonDangerStyle = ui.MustParseStyle(buttonBaseStyle + `
		color: var(--theme-error-foreground-0);
		background: var(--theme-error-0);

		&:visited {
			color: var(--theme-error-foreground-0);
		}

		&:hover:not([disabled]) {
			background: var(--theme-error-1);
		}

		&:focus-visible {
			outline-color: var(--theme-error-1);
		}
	`)
)

func Button(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonPrimaryStyle)))
}

// SecondaryButton renders a neutral button.
func SecondaryButton(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonSecondaryStyle)))
}

// DangerButton renders a destructive button.
func DangerButton(ctx ui.Context, children ...g.Node) g.Node {
	return h.Button(c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonDangerStyle)))
}

func DialogButton(ctx ui.Context, dialogURL string, children ...g.Node) g.Node {
	return h.Button(
		h.Type("button"),
		hx.Get(dialogURL),
		hx.Target("#"+DialogID+" #"+DialogContentID),
		hx.Swap("inner"),
		c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonPrimaryStyle)),
	)
}

// SecondaryDialogButton renders a neutral button that opens a dialog.
func SecondaryDialogButton(ctx ui.Context, dialogURL string, children ...g.Node) g.Node {
	return h.Button(
		h.Type("button"),
		hx.Get(dialogURL),
		hx.Target("#"+DialogID+" #"+DialogContentID),
		hx.Swap("inner"),
		c.JoinAttrs("class", g.Group(children), ctx.Class(ButtonSecondaryStyle)),
	)
}
