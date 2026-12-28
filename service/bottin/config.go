package bottin

import (
	"github.com/teapotovh/teapot/lib/config"
	"github.com/teapotovh/teapot/service/bottin/store"
)

// BottinSpec is the on-disk form of BottinConfig.
type BottinSpec struct {
	Store      store.StoreSpec      `toml:"store"`
	BaseDN     config.Value[string] `toml:"base_dn"`
	Passwd     config.Value[string] `toml:"passwd"`
	PolicyFile config.Value[string] `toml:"policy_file"`
}

// Resolve returns the runtime bottin configuration.
func (c BottinSpec) Resolve() BottinConfig {
	return BottinConfig{
		Store:      c.Store.Resolve(),
		BaseDN:     c.BaseDN.Or(DefaultBaseDN),
		Passwd:     c.Passwd.Or(""),
		PolicyFile: c.PolicyFile.Or(""),
	}
}

// Ensure BottinSpec implements config.Resolver[BottinConfig].
var _ config.Resolver[BottinConfig] = BottinSpec{}
