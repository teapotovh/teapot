package components

import (
	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

const (
	DialogID        = "dialog"
	DialogContentID = "content"
)

var DialogStyle = ui.MustParseStyle(`
	padding: 0;
	margin: auto;
	width: min(42rem, calc(100vw - 2rem));
	max-height: calc(100vh - 2rem);
	overflow-y: auto;
	border: var(--theme-border-width) solid var(--theme-border-0);
	border-radius: 0;
	background: var(--theme-surface-0);

	&::backdrop {
		background: rgb(0 0 0 / 45%);
	}

	&[open] {
		animation: teapot-dialog-open 0.12s var(--ease-out-3) both;
	}

	& .close {
		position: absolute;
		top: var(--size-2);
		right: var(--size-2);
	}

	& .content {
		padding: var(--size-4);
	}
`)

func Dialog(ctx ui.Context) g.Node {
	return g.Group{
		h.Dialog(
			ctx.Class(DialogStyle),
			h.ID(DialogID),
			hx.On("keydown", "if (event.key === 'Escape' || event.key === 'Esc') { disposeElements.call(this); };"),
			hx.On(":after-swap", "this.showModal();"),

			h.Form(
				h.Class("close"),
				h.Method("dialog"),
				hx.On("submit", "disposeElements.call(this);"),
				SecondaryButton(
					ctx,
					h.Type("submit"),
					h.Aria("label", "Close"),
					h.Title("Close"),
					g.Text("Close"),
				),
			),

			h.Div(h.ID(DialogContentID), h.Class("content")),
		),
		h.Script(g.Raw(`
	  function disposeElements() {
	    return this.closest("dialog").querySelector("#` + DialogContentID + `")?.childNodes.forEach(child => child.remove())
	  }
		`)),
	}
}
