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

func userPage() ui.Component {
	return kontakte.ViewSkeleton(
		userAuth(),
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
			},
			nil,
			nil,
			true,
			false,
		),
	)
}

func passwdPage() ui.Component {
	return kontakte.ViewSkeleton(
		userAuth(),
		kontakte.PathPasswd("alice"),
		kontakte.ViewPasswd("alice", false),
	)
}

func userAuth() *webauth.Auth {
	return &webauth.Auth{
		Username: "alice",
	}
}
