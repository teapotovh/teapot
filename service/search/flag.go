package search

import (
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/service/search/store"
)

// SearchFlagSet returns the flags for a search config.
func SearchFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("search", flag.ExitOnError)

	storeFS, getStoreConfig := store.StoreFlagSet()
	fs.AddFlagSet(storeFS)

	embedFS, getEmbedConfig := embed.EmbedFlagSet()
	fs.AddFlagSet(embedFS)

	return fs, func() Config {
		return Config{
			Store: getStoreConfig(),
			Embed: getEmbedConfig(),
		}
	}
}
