package kontakte

import (
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/webauth"
)

// ViewSkeleton returns the production page skeleton.
func ViewSkeleton(auth *webauth.Auth, path string, body ui.Component) ui.Component {
	return skeleton{
		auth: auth,
		path: path,
		body: body,
	}
}

// ViewRecover returns the production password recovery view.
func ViewRecover() ui.Component {
	return recoverForm{}
}

// ViewUsers returns the production users list view.
func ViewUsers(items []ldap.User) ui.Component {
	return users{users: items}
}

// ViewUser returns the production user view.
func ViewUser(
	usr *ldap.User,
	groups []ldap.Group,
	accesses []ldap.Access,
	editable bool,
	admin bool,
) ui.Component {
	return user{
		user:     usr,
		groups:   groups,
		accesses: accesses,
		editable: editable,
		admin:    admin,
	}
}
