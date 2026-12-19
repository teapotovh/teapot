package search

import (
	flag "github.com/spf13/pflag"
)

// RetrieverFlagSet returns the flags for a retriever client config.
func RetrieverFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("retriever", flag.ExitOnError)

	address := fs.String("retriever-url", "127.0.0.1:8147", "gRPC address of the retriever service")

	return fs, func() Config {
		return Config{Address: *address}
	}
}

// IndexerFlagSet returns the flags for an indexer client config.
func IndexerFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("indexer", flag.ExitOnError)

	address := fs.String("indexer-url", "127.0.0.1:8147", "gRPC address of the indexer service")

	return fs, func() Config {
		return Config{Address: *address}
	}
}
