package kontakte

import (
	"fmt"
	"net/http"

	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/pagetitle"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

func (k *Kontakte) Users(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodGet:
		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		usrs, err := client.Users(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(fmt.Errorf("error while enumerating users from LDAP: %w", err), nil)
		}

		component := users{
			users: usrs,
		}

		return webhandler.NewPage(
			pagetitle.Title("Browse all users", App),
			"Browse all users stored in the LDAP directory",
			component,
		), nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

type users struct {
	users []ldap.User
}

var UsersHeaderStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: row;
	justify-content: space-between;
	align-items: center;
`)

func (u users) Render(ctx ui.Context) g.Node {
	rows := make([]g.Node, 0, len(u.users)+1)

	for _, user := range u.users {
		rows = append(rows, h.Tr(ctx.Class(TableRowStyle),
			h.Td(ctx.Class(TableCellStyle),
				h.Div(ctx.Class(TableUserStyle),
					h.A(
						hx.Boost("true"),
						h.Href(PathUser(user.Username)),
						g.Text(user.Username),
					),
					g.If(user.Admin, components.DangerTag(ctx, g.Text("admin"))),
				),
			),
			h.Td(ctx.Class(TableCellStyle, TableCellDNStyle), g.Text(user.DN)),
			h.Td(ctx.Class(TableCellStyle, TableCellActionsStyle),
				h.A(ctx.Class(components.ButtonStyle, components.ButtonSecondaryStyle),
					hx.Boost("true"),
					h.Href(PathPasswd(user.Username)),
					g.Text("Change Password"),
				),
			),
		))
	}

	if len(u.users) == 0 {
		rows = append(rows, h.Tr(ctx.Class(TableRowStyle),
			h.Td(h.ColSpan("3"), ctx.Class(TableCellStyle, TableEmptyStyle), g.Text("No users found.")),
		))
	}

	return h.Section(
		h.Div(ctx.Class(UsersHeaderStyle),
			h.H2(ctx.Class(HeaderStyle), g.Text("Users")),
			h.A(ctx.Class(components.ButtonStyle, components.ButtonPrimaryStyle),
				hx.Boost("true"),
				h.Href(PathNewUser),
				g.Text("Add User"),
			),
		),
		h.Table(ctx.Class(TableStyle), h.Aria("label", "Users"),
			h.THead(
				h.Tr(
					h.Th(h.Scope("col"), ctx.Class(TableHeadCellStyle), g.Text("User")),
					h.Th(h.Scope("col"), ctx.Class(TableHeadCellStyle, TableCellDNStyle), g.Text("Distinguished Name")),
					h.Th(h.Scope("col"), ctx.Class(TableHeadCellStyle, TableCellActionsStyle), g.Text("Actions")),
				),
			),
			h.TBody(g.Group(rows)),
		),
	)
}
