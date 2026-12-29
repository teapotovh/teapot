// Package config loads TOML configuration files.
package config

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/teapotovh/teapot/lib/fs"
)

var (
	// ErrMissingPath reports a missing config file path.
	ErrMissingPath = errors.New("missing config file path")
	// ErrUnknownKeys reports keys that do not match the config struct.
	ErrUnknownKeys = errors.New("unknown config keys")
)

// Resolver converts a decoded configuration into its runtime form.
type Resolver[T any] interface {
	// Resolve returns the runtime configuration.
	Resolve() T
}

// Load parses the config flag, decodes the TOML file into F, and resolves it into T.
func Load[T any, F Resolver[T]](filesystem fs.FS) (cfg T, err error) {
	var fileCfg F

	path := flag.String("config", "", "path to the TOML configuration file")

	flag.Parse()

	if *path == "" {
		return cfg, ErrMissingPath
	}

	file, err := filesystem.OpenFile(*path, 0, 0)
	if err != nil {
		return cfg, fmt.Errorf("error while reading config file %q: %w", *path, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	meta, err := toml.NewDecoder(file).Decode(&fileCfg)
	if err != nil {
		return cfg, fmt.Errorf("error while parsing config file %q: %w", *path, err)
	}

	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, key := range undecoded {
			keys[i] = key.String()
		}

		return cfg, fmt.Errorf("%w in %q: %s", ErrUnknownKeys, *path, strings.Join(keys, ", "))
	}

	return fileCfg.Resolve(), nil
}
