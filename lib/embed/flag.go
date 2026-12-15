package embed

import (
	flag "github.com/spf13/pflag"
)

// EmbedFlagSet returns the flags for an embed client config.
func EmbedFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("embed", flag.ExitOnError)

	address := fs.String("embed-url", "127.0.0.1:8147", "gRPC address of the embed service")

	return fs, func() Config {
		return Config{Address: *address}
	}
}
