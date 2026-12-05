package kontakte

import (
	"path/filepath"
)

const (
	App        = "Teapot Kontakte"
	AppShort   = "Kontakte"
	PageUsers  = "Users"
	PageGroups = "Groups"

	PathLogin  = "/login"
	PathLogout = "/logout"

	PathIndex   = "/"
	PathUsers   = "/users"
	PathGroups  = "/groups"
	PathRecover = "/recover"

	PathNewUser = "/users/new"
)

func PathUser(username string) string {
	return filepath.Join(PathUsers, username)
}

func PathPasswd(username string) string {
	return filepath.Join(PathUsers, username, "passwd")
}

func PathUserGroupMembership(username string) string {
	return filepath.Join(PathUsers, username, "groups")
}

func PathUserAccessMembership(username string) string {
	return filepath.Join(PathUsers, username, "accesses")
}

func PathUserGroupRemoval(username string) string {
	return filepath.Join(PathUsers, username, "groups", "remove")
}

func PathUserAccessRemoval(username string) string {
	return filepath.Join(PathUsers, username, "accesses", "remove")
}

func PathGroup(name string) string {
	return filepath.Join(PathGroups, name)
}
