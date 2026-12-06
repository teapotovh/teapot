package components

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
)

var NotificationStyle = ui.MustParseStyle(`
	padding: var(--size-1) var(--size-2);
	border: var(--theme-border-width) solid var(--theme-border-0);
	border-left: 4px solid var(--theme-notification-accent, var(--theme-border-0));
	background: color-mix(in srgb, var(--theme-notification-accent, var(--theme-border-0)) 12%, var(--theme-background-0));
	font-size: var(--font-size-1);
	line-height: var(--font-lineheight-2);
`)

func Notification(ctx ui.Context, children ...g.Node) g.Node {
	return h.Div(c.JoinAttrs("class", g.Group(children), ctx.Class(NotificationStyle)))
}

var ErrorNotificationStyle = ui.MustParseStyle(`
	--theme-notification-accent: var(--theme-error-0);
`)

func ErrorNotification(ctx ui.Context, err error) g.Node {
	return Notification(ctx, ctx.Class(ErrorNotificationStyle), g.Group{g.Textf("Error: %s", err)})
}

var SuccessNotificationStyle = ui.MustParseStyle(`
	--theme-notification-accent: var(--theme-success-0);
`)

func SuccessNotification(ctx ui.Context, msg g.Node) g.Node {
	return Notification(ctx, ctx.Class(SuccessNotificationStyle), g.Group{msg})
}

var WarningNotificationStyle = ui.MustParseStyle(`
	--theme-notification-accent: var(--theme-warning-1);
`)

func WarningNotification(ctx ui.Context, msg g.Node) g.Node {
	return Notification(ctx, ctx.Class(WarningNotificationStyle), g.Group{msg})
}
