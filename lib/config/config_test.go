package config

import (
	"flag"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	libfs "github.com/teapotovh/teapot/lib/fs"
)

type testConfig struct {
	Name    Value[string]        `toml:"name"`
	Timeout Value[time.Duration] `toml:"timeout"`
	Prefix  Value[netip.Prefix]  `toml:"prefix"`
	Count   Value[int]           `toml:"count"`
	Enabled Value[bool]          `toml:"enabled"`
	Ratio   Value[float32]       `toml:"ratio"`
	Items   Value[[]string]      `toml:"items"`
	Section testSection          `toml:"section"`
}

type testSection struct {
	Value Value[int] `toml:"value"`
}

func writeConfig(t *testing.T, filesystem libfs.FS, data string) {
	t.Helper()

	file, err := filesystem.OpenFile("/config.toml", os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)

	_, err = file.WriteAt([]byte(data), 0)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func runLoad(t *testing.T, filesystem libfs.FS, args ...string) (testConfig, error) {
	t.Helper()

	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	os.Args = append([]string{os.Args[0]}, args...)

	return Load[testConfig](filesystem)
}

func TestLoad(t *testing.T) {
	t.Setenv("TEST_TIMEOUT", "2m")
	t.Setenv("TEST_COUNT", "42")

	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, `
name = "custom"
timeout = "1s"
prefix = "100.64.1.0/24"
count = { env = "TEST_COUNT" }
enabled = true
ratio = 0.5
items = ["a", "b"]

[section]
value = { env = "TEST_COUNT" }
`)

	cfg, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.NoError(t, err)
	require.Equal(t, "custom", cfg.Name.Or(""))
	require.Equal(t, time.Second, cfg.Timeout.Or(0))
	require.Equal(t, netip.MustParsePrefix("100.64.1.0/24"), cfg.Prefix.Or(netip.Prefix{}))
	require.Equal(t, 42, cfg.Count.Or(0))
	require.True(t, cfg.Enabled.Or(false))
	require.Equal(t, float32(0.5), cfg.Ratio.Or(0))
	require.Equal(t, []string{"a", "b"}, cfg.Items.Or(nil))
	require.Equal(t, 42, cfg.Section.Value.Or(0))
}

func TestLoadEnvValues(t *testing.T) {
	t.Setenv("TEST_NAME", "from-env")
	t.Setenv("TEST_TIMEOUT", "2m")
	t.Setenv("TEST_PREFIX", "100.64.2.0/24")
	t.Setenv("TEST_COUNT", "7")
	t.Setenv("TEST_ENABLED", "true")
	t.Setenv("TEST_RATIO", "0.25")
	t.Setenv("TEST_ITEMS", "x, y")

	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, `
name = { env = "TEST_NAME" }
timeout = { env = "TEST_TIMEOUT" }
prefix = { env = "TEST_PREFIX" }
count = { env = "TEST_COUNT" }
enabled = { env = "TEST_ENABLED" }
ratio = { env = "TEST_RATIO" }
items = { env = "TEST_ITEMS" }
`)

	cfg, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.NoError(t, err)
	require.Equal(t, "from-env", cfg.Name.Or(""))
	require.Equal(t, 2*time.Minute, cfg.Timeout.Or(0))
	require.Equal(t, netip.MustParsePrefix("100.64.2.0/24"), cfg.Prefix.Or(netip.Prefix{}))
	require.Equal(t, 7, cfg.Count.Or(0))
	require.True(t, cfg.Enabled.Or(false))
	require.Equal(t, float32(0.25), cfg.Ratio.Or(0))
	require.Equal(t, []string{"x", "y"}, cfg.Items.Or(nil))
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadQuotedScalars(t *testing.T) {
	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, `
count = "42"
enabled = "true"
ratio = "0.5"
`)

	cfg, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.NoError(t, err)
	require.Equal(t, 42, cfg.Count.Or(0))
	require.True(t, cfg.Enabled.Or(false))
	require.Equal(t, float32(0.5), cfg.Ratio.Or(0))
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadDefaults(t *testing.T) {
	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, "name = \"custom\"\n")

	cfg, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.NoError(t, err)
	require.Equal(t, "custom", cfg.Name.Or("default"))
	require.Equal(t, time.Second, cfg.Timeout.Or(time.Second))
	require.Equal(t, 1, cfg.Section.Value.Or(1))
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadMissingPath(t *testing.T) {
	_, err := runLoad(t, libfs.NewMemoryFS())
	require.ErrorIs(t, err, ErrMissingPath)
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadUnknownKey(t *testing.T) {
	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, "unknown = true\n")

	_, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.ErrorIs(t, err, ErrUnknownKeys)
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadMissingEnv(t *testing.T) {
	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, "name = { env = \"MISSING_TEST_VAR\" }\n")

	_, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.ErrorContains(t, err, "environment variable is not set")
}

func TestLoadInvalidEnvValue(t *testing.T) {
	t.Setenv("TEST_COUNT", "not-a-number")

	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, "count = { env = \"TEST_COUNT\" }\n")

	_, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.ErrorContains(t, err, "invalid config value")
}
