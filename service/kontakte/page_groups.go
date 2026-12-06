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
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

func (k *Kontakte) Groups(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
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

		usrs, err := client.Groups(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while enumerating groups from LDAP: %w", err),
				nil,
			)
		}

		component := groups{
			groups: usrs,
		}

		return webhandler.NewPage(
			pagetitle.Title("Browse all groups", App),
			"Browse all groups stored in the LDAP directory",
			component,
		), nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

type groups struct {
	groups []ldap.Group
}

func (u groups) Render(ctx ui.Context) g.Node {
	rows := make([]g.Node, 0, len(u.groups)+1)

	for _, group := range u.groups {
		rows = append(rows, h.Tr(ctx.Class(TableRowStyle),
			h.Td(ctx.Class(TableCellStyle),
				h.A(
					hx.Boost("true"),
					h.Href(PathGroup(group.Groupname)),
					g.Text(group.Groupname),
				),
			),
			h.Td(ctx.Class(TableCellStyle, TableCellDNStyle), g.Text(group.DN)),
		))
	}

	if len(u.groups) == 0 {
		rows = append(rows, h.Tr(ctx.Class(TableRowStyle),
			h.Td(h.ColSpan("2"), ctx.Class(TableCellStyle, TableEmptyStyle), g.Text("No groups found.")),
		))
	}

	return h.Section(
		h.H2(ctx.Class(HeaderStyle), g.Text("Groups")),
		h.Table(ctx.Class(TableStyle), h.Aria("label", "Groups"),
			h.THead(
				h.Tr(
					h.Th(h.Scope("col"), ctx.Class(TableHeadCellStyle), g.Text("Group")),
					h.Th(h.Scope("col"), ctx.Class(TableHeadCellStyle, TableCellDNStyle), g.Text("Distinguished Name")),
				),
			),
			h.TBody(g.Group(rows)),
		),
	)
}
