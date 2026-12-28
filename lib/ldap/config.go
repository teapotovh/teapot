package ldap

import (
	"time"

	"github.com/teapotovh/teapot/lib/config"
)

// LDAPSpec is the on-disk form of LDAPConfig.
type LDAPSpec struct {
	URL            config.Value[string]        `toml:"url"`
	Timeout        config.Value[time.Duration] `toml:"timeout"`
	MaxConnections config.Value[uint32]        `toml:"max_connections"`
	Workers        config.Value[uint32]        `toml:"workers"`

	RootDN     config.Value[string] `toml:"root_dn"`
	RootPasswd config.Value[string] `toml:"root_passwd"`

	UsersDN        config.Value[string] `toml:"users_dn"`
	UsersFilter    config.Value[string] `toml:"users_filter"`
	GroupsDN       config.Value[string] `toml:"groups_dn"`
	GroupsFilter   config.Value[string] `toml:"groups_filter"`
	AdminGroupDN   config.Value[string] `toml:"admin_group_dn"`
	AccessesDN     config.Value[string] `toml:"accesses_dn"`
	AccessesFilter config.Value[string] `toml:"accesses_filter"`
}

// Resolve returns the runtime LDAP configuration.
func (c LDAPSpec) Resolve() LDAPConfig {
	return LDAPConfig{
		URL:            c.URL.Or("ldap://localhost:389"),
		Timeout:        c.Timeout.Or(2 * time.Second),
		MaxConnections: c.MaxConnections.Or(4),
		Workers:        c.Workers.Or(2),

		RootDN:     c.RootDN.Or("dc=teapot,dc=ovh"),
		RootPasswd: c.RootPasswd.Or(""),

		UsersDN:        c.UsersDN.Or("ou=users,dc=teapot,dc=ovh"),
		UsersFilter:    c.UsersFilter.Or("(&(objectClass=inetOrgPerson)(cn={{ .Username }}))"),
		GroupsDN:       c.GroupsDN.Or("ou=groups,dc=teapot,dc=ovh"),
		GroupsFilter:   c.GroupsFilter.Or("(&(objectClass=posixGroup)(cn={{ .Groupname }}))"),
		AdminGroupDN:   c.AdminGroupDN.Or("cn=admin,ou=groups,dc=teapot,dc=ovh"),
		AccessesDN:     c.AccessesDN.Or("ou=accesses,dc=teapot,dc=ovh"),
		AccessesFilter: c.AccessesFilter.Or("(&(objectClass=groupOfNames)(cn={{ .Accessname }}))"),
	}
}

// Ensure LDAPSpec implements config.Resolver[LDAPConfig].
var _ config.Resolver[LDAPConfig] = LDAPSpec{}
