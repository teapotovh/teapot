package bottin

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/service/bottin/store"
)

var (
	DefaultAddr   = "0.0.0.0:1389"
	DefaultBaseDN = "dc=teapot,dc=ovh"
)

func BottinFlagSet() (*flag.FlagSet, func() BottinConfig) {
	fs := flag.NewFlagSet("log", flag.ExitOnError)

	baseDN := fs.String("bottin-basedn", DefaultBaseDN, "the base DN of the LDAP server")
	passwd := fs.String("bottin-passwd", "", "the passwd for binding to the root object")
	policyFile := fs.String("bottin-policy-file", "", "the path to the Casbin policy file")

	storeFS, getStoreConfig := store.StoreFlagSet()
	fs.AddFlagSet(storeFS)

	return fs, func() BottinConfig {
		return BottinConfig{
			BaseDN:     *baseDN,
			Passwd:     *passwd,
			PolicyFile: *policyFile,

			Store: getStoreConfig(),
		}
	}
}
