package components

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

// ProgressStyle places the fixed loading bar at the top of the page.
var ProgressStyle = ui.MustParseStyle(`
	position: fixed;
	top: 0;
	left: 0;
	width: 100%;
	height: 3px;
	overflow: hidden;
	pointer-events: none;
	z-index: 9999;
	display: none;

	html[data-loading] & {
		display: block;
	}
`)

// ProgressBarStyle is the inner bar. Its width is controlled by the client.
var ProgressBarStyle = ui.MustParseStyle(`
	display: block;
	width: 0;
	height: 100%;
	background: var(--theme-brand-1);
	transition: width 0.2s var(--ease-out-3);
`)

func Progress(ctx ui.Context) g.Node {
	return h.Div(
		ctx.Class(ProgressStyle),
		h.Aria("hidden", "true"),
		h.Div(h.ID("progress-bar"), ctx.Class(ProgressBarStyle)),
	)
}
