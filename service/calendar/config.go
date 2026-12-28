package calendar

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/service/calendar/store"
)

// CalendarSpec is the on-disk form of CalendarConfig.
type CalendarSpec struct {
	HTTPLog httplog.HTTPLogSpec `toml:"http_log"`
	LDAP    ldap.LDAPSpec       `toml:"ldap"`
	Store   store.StoreSpec     `toml:"store"`
}

// Resolve returns the runtime calendar configuration.
func (c CalendarSpec) Resolve() CalendarConfig {
	return CalendarConfig{
		HTTPLog: c.HTTPLog.Resolve(),
		LDAP:    c.LDAP.Resolve(),
		Store:   c.Store.Resolve(),
	}
}

// Ensure CalendarSpec implements config.Resolver[CalendarConfig].
var _ config.Resolver[CalendarConfig] = CalendarSpec{}
