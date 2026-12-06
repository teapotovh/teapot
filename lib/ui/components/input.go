package components

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var InputStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: column;
	gap: var(--size-1);
	width: 100%;

	& label {
		font-size: var(--font-size-0);
		color: var(--theme-muted-0);
	}

	& input {
		width: 100%;
		min-width: 0;
		font-size: var(--font-size-1);
		font-family: inherit;
		color: var(--theme-foreground-0);
		border: var(--theme-border-width) solid var(--theme-border-0);
		background: var(--theme-input-0);
		padding: var(--size-1) var(--size-2);
		transition: border-color 0.1s var(--ease-in-out-1);
	}

	& input:hover:not([disabled]) {
		border-color: var(--theme-border-1);
	}

	& input:focus-visible {
		outline: var(--theme-focus-width) solid var(--theme-link-0);
		outline-offset: var(--theme-focus-offset);
	}

	& input[disabled] {
		background: var(--theme-background-0);
		color: var(--theme-muted-0);
		cursor: not-allowed;
	}
`)

func Input(ctx ui.Context, id, typ, label string, opts ...g.Node) g.Node {
	return h.Div(c.JoinAttrs("class", append(g.Group{ctx.Class(InputStyle)}, opts...)),
		h.Label(h.For(id), g.Text(label)),
		h.Input(h.Type(typ), h.ID(id), h.Name(id)),
	)
}

var FileInputStyle = ui.MustParseStyle(`
	width: 100%;

	& label {
		display: block;
		width: 100%;
		font-size: var(--font-size-1);
		border: var(--theme-border-width) solid var(--theme-border-0);
		background: var(--theme-input-0);
		padding: var(--size-1) var(--size-2);
		cursor: pointer;
		transition: border-color 0.1s var(--ease-in-out-1);
	}

	& label:hover {
		border-color: var(--theme-border-1);
	}

	& label:focus-visible {
		outline: var(--theme-focus-width) solid var(--theme-link-0);
		outline-offset: var(--theme-focus-offset);
	}

	& input {
		display: none;
	}
`)

func FileInput(ctx ui.Context, id, label string, opts ...g.Node) g.Node {
	return h.Div(ctx.Class(FileInputStyle),
		h.Label(h.For(id), g.Text(label), h.TabIndex("0")),
		h.Input(append(g.Group{h.Type("file"), h.ID(id), h.Name(id)}, opts...)...),
	)
}

func ValueInput(ctx ui.Context, id, typ, label, value string, enabled bool, opts ...g.Node) g.Node {
	return ValueInputNamed(ctx, id, id, typ, label, value, enabled, opts...)
}

// ValueInputNamed returns an input with a custom form name.
func ValueInputNamed(ctx ui.Context, id, name, typ, label, value string, enabled bool, opts ...g.Node) g.Node {
	inputOpts := []g.Node{h.Type(typ), h.ID(id), h.Name(name), h.Value(value)}
	if !enabled {
		inputOpts = append(inputOpts, h.Disabled())
	}

	return h.Div(c.JoinAttrs("class", append(g.Group{ctx.Class(InputStyle)}, opts...)),
		h.Label(h.For(id), g.Text(label)),
		h.Input(inputOpts...),
	)
}
