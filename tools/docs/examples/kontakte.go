package examples

import (
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/service/kontakte"
)

func loginPage() ui.Component {
	return kontakte.ViewSkeleton(
		nil,
		kontakte.PathLogin,
		webauth.ViewLogin(kontakte.PathLogin, kontakte.PathRecover),
	)
}

func recoverPage() ui.Component {
	return kontakte.ViewSkeleton(nil, kontakte.PathRecover, kontakte.ViewRecover())
}

func usersPage() ui.Component {
	return kontakte.ViewSkeleton(
		adminAuth(),
		kontakte.PathUsers,
		kontakte.ViewUsers([]ldap.User{
			{
				DN:       "uid=alice,ou=people,dc=teapot,dc=ovh",
				Username: "alice",
				Admin:    true,
			},
			{
				DN:       "uid=bob,ou=people,dc=teapot,dc=ovh",
				Username: "bob",
			},
		}),
	)
}

func userPage() ui.Component {
	return kontakte.ViewSkeleton(
		adminAuth(),
		kontakte.PathUser("alice"),
		kontakte.ViewUser(
			&ldap.User{
				DN:           "uid=alice,ou=people,dc=teapot,dc=ovh",
				Username:     "alice",
				Firstname:    "Alice",
				Lastname:     "Example",
				Mail:         "alice@teapot.ovh",
				RecoveryMail: "alice@gmail.com",
				Home:         "/home/alice",
				UID:          1000,
				GID:          1000,
				Admin:        true,
			},
			nil,
			nil,
			true,
			true,
		),
	)
}

func adminAuth() *webauth.Auth {
	return &webauth.Auth{
		Username: "admin",
		Admin:    true,
	}
}
