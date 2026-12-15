package search

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/service/search/store"
)

// SearchFlagSet returns the flags for a search config.
func SearchFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("search", flag.ExitOnError)

	storeFS, getStoreConfig := store.StoreFlagSet()
	fs.AddFlagSet(storeFS)

	return fs, func() Config {
		return Config{
			Store: getStoreConfig(),
		}
	}
}
