package kontakte

import (
	"github.com/teapotovh/teapot/lib/observability"
)

// ReadinessChecks delegates to the LDAP root-bind check.
func (k *Kontakte) ReadinessChecks() map[string]observability.Check {
	return k.ldapFactory.LivenessChecks()
}
