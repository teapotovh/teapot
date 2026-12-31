package kontakte

import (
	"net/url"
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

	PathOIDCPrefix            = "/oidc"
	PathOIDCAuthenticate      = PathOIDCPrefix + "/authenticate"
	PathOIDCAuthorize         = PathOIDCPrefix + "/authorize"
	PathOIDCAuthorizeCallback = PathOIDCAuthorize + "/callback"
	PathOIDCToken             = PathOIDCPrefix + "/oauth/token"
	PathOIDCUserInfo          = PathOIDCPrefix + "/userinfo"
	PathOIDCKeys              = PathOIDCPrefix + "/keys"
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

// OIDCAuthenticateURL returns the authentication URL for an OIDC request.
func OIDCAuthenticateURL(id string) string {
	return urlWithQuery(PathOIDCAuthenticate, url.Values{oidcIDParam: {id}})
}

// OIDCAuthorizeCallbackURL returns the callback URL for an OIDC request.
func OIDCAuthorizeCallbackURL(id string) string {
	return urlWithQuery(PathOIDCAuthorizeCallback, url.Values{oidcIDParam: {id}})
}

func urlWithQuery(path string, query url.Values) string {
	u := url.URL{Path: path, RawQuery: query.Encode()}
	return u.String()
}
