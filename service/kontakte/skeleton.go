package kontakte

import (
	"net/http"
	"strings"

	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
)

type skeleton struct {
	auth *webauth.Auth
	body ui.Component
	path string
}

func Skeleton(r *http.Request, component ui.Component) (ui.Component, error) {
	auth := webauth.GetAuth(r)

	return skeleton{
		body: component,
		auth: auth,
		path: r.URL.Path,
	}, nil
}

func (skeleton skeleton) Render(ctx ui.Context) g.Node {
	body := skeleton.body.Render(ctx)

	var login g.Node
	if skeleton.auth != nil {
		login = g.Group{
			components.HeaderUser(ctx, skeleton.auth.Username),
			components.HeaderAction(ctx, h.Href(PathLogout), g.Text("Logout")),
		}
	} else {
		login = components.HeaderAction(ctx, hx.Boost("true"), h.Href(PathLogin), g.Text("Login"))
	}

	return g.Group{
		components.Header(ctx,
			g.Group{
				components.HeaderTitle(ctx, h.Href(PathIndex), g.Text(AppShort)),
				components.HeaderLink(
					ctx,
					strings.HasPrefix(skeleton.path, PathUsers),
					hx.Boost("true"),
					h.Href(PathUsers),
					g.Text(PageUsers),
				),
				components.HeaderLink(
					ctx,
					strings.HasPrefix(skeleton.path, PathGroups),
					hx.Boost("true"),
					h.Href(PathGroups),
					g.Text(PageGroups),
				),
			},
			g.Group{login},
		),
		components.Body(ctx, body),
		components.Dialog(ctx),
	}
}
