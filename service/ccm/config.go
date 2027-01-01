package ccm

import (
	"github.com/teapotovh/teapot/lib/config"
)

// CCMSpec is the on-disk form of CCMConfig.
type CCMSpec struct {
	Node config.Value[string] `toml:"node"`
}

// Resolve returns the runtime CCM configuration.
func (c CCMSpec) Resolve() CCMConfig {
	return CCMConfig{
		Node: c.Node.Or(""),
	}
}

// Ensure CCMSpec implements config.Resolver[CCMConfig].
var _ config.Resolver[CCMConfig] = CCMSpec{}
