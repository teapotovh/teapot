package store

import (
	"time"

	flag "github.com/spf13/pflag"
)

// StoreFlagSet registers the store flags.
func StoreFlagSet() (*flag.FlagSet, func() StoreConfig) {
	fs := flag.NewFlagSet("search/store", flag.ExitOnError)

	timeout := fs.Duration("search-store-timeout", time.Minute, "timeout for store connection setup")
	typ := fs.String("search-store-type", "mem", "the type of store that backs the search service. Options: mem, psql")
	url := fs.String(
		"search-store-url",
		"",
		"the PostgreSQL connection string. Mandatory for the psql backend",
	)

	return fs, func() StoreConfig {
		return StoreConfig{
			Timeout: *timeout,
			Type:    *typ,
			URL:     *url,
		}
	}
}
