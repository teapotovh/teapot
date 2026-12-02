package kontakte

import (
	"fmt"
	"net/http"
	"slices"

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

		groups, accesses, err := k.listMemberships(r.Context(), client)
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}

		group := r.URL.Query().Get(membershipGroupID)
		access := r.URL.Query().Get(membershipAccessID)

		component := users{
			users:    filterUsers(usrs, group, access),
			groups:   groups,
			accesses: accesses,
			group:    group,
			access:   access,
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
	users    []ldap.User
	groups   []ldap.Group
	accesses []ldap.Access
	group    string
	access   string
}

var UsersFilterStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: row;
	align-items: center;
	gap: var(--size-2);
	margin-bottom: var(--size-3);

	& select {
		flex: 1;
	}
`)

var UsersLineStyle = ui.MustParseStyle(`
	border: 1px solid var(--theme-wireframe-0);
  margin: 1em 0;
  padding: .5em;

  display: flex;
  flex-direction: row;
  justify-content: space-between;
  align-items: center;

  text-decoration: none;
`)

var UsersHeaderStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: row;
	justify-content: space-between;
	align-items: center;
`)

func (u users) Render(ctx ui.Context) g.Node {
	return h.Section(
		h.Div(ctx.Class(UsersHeaderStyle),
			h.H2(ctx.Class(HeaderStyle), g.Text("Users")),
			h.A(ctx.Class(components.ButtonStyle),
				hx.Boost("true"),
				h.Href(PathNewUser),
				g.Text("Add User"),
			),
		),
		h.Form(
			ctx.Class(UsersFilterStyle),
			h.Method("get"),
			h.Action(PathUsers),
			components.Select(
				ctx,
				h.ID(membershipGroupID),
				h.Name(membershipGroupID),
				g.Attr("aria-label", "Group"),
				h.Option(h.Value(""), g.If(u.group == "", h.Selected()), g.Text("All groups")),
				g.Map(u.groups, func(group ldap.Group) g.Node {
					return h.Option(
						h.Value(group.Groupname),
						g.If(u.group == group.Groupname, h.Selected()),
						g.Text(group.Groupname),
					)
				}),
			),
			components.Select(
				ctx,
				h.ID(membershipAccessID),
				h.Name(membershipAccessID),
				g.Attr("aria-label", "Access"),
				h.Option(h.Value(""), g.If(u.access == "", h.Selected()), g.Text("All accesses")),
				g.Map(u.accesses, func(access ldap.Access) g.Node {
					return h.Option(
						h.Value(access.Accessname),
						g.If(u.access == access.Accessname, h.Selected()),
						g.Text(access.Accessname),
					)
				}),
			),
			components.Button(ctx, h.Type("submit"), g.Text("Filter")),
		),
		g.Map(u.users, func(user ldap.User) g.Node {
			return h.Div(ctx.Class(UsersLineStyle),
				h.A(
					hx.Boost("true"),
					h.Href(PathUser(user.Username)),
					dn(ctx, user.Username, user.DN, user.Admin),
				),

				h.A(ctx.Class(components.ButtonStyle),
					hx.Boost("true"),
					h.Href(PathPasswd(user.Username)),
					g.Text("Change Password"),
				),
			)
		}),
	)
}

func filterUsers(users []ldap.User, group, access string) []ldap.User {
	filtered := make([]ldap.User, 0, len(users))

	for _, user := range users {
		if group != "" && !slices.ContainsFunc(user.Groups, func(dn string) bool {
			return nameFromDN(dn) == group
		}) {
			continue
		}

		if access != "" && !slices.ContainsFunc(user.Accesses, func(dn string) bool {
			return nameFromDN(dn) == access
		}) {
			continue
		}

		filtered = append(filtered, user)
	}

	return filtered
}
