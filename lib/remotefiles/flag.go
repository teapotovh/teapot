package remotefiles

import (
	flag "github.com/spf13/pflag"
)

// RemoteFilesFlagSet returns the flags for a remote files config.
func RemoteFilesFlagSet() (*flag.FlagSet, func() Config) {
	fs := flag.NewFlagSet("remotefiles", flag.ExitOnError)

	address := fs.String(
		"remotefiles-grpc-address",
		"127.0.0.1:8147",
		"gRPC address of the files service",
	)

	return fs, func() Config {
		return Config{Address: *address}
	}
}
