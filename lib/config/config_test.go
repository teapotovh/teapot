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
	Name    string
	Timeout time.Duration
	Prefix  netip.Prefix
	Count   int
	Enabled bool
	Ratio   float32
	Items   []string
	Section testSection
}

type testSection struct {
	Value int
}

type testSpec struct {
	Name    Value[string]        `toml:"name"`
	Timeout Value[time.Duration] `toml:"timeout"`
	Prefix  Value[netip.Prefix]  `toml:"prefix"`
	Count   Value[int]           `toml:"count"`
	Enabled Value[bool]          `toml:"enabled"`
	Ratio   Value[float32]       `toml:"ratio"`
	Items   Value[[]string]      `toml:"items"`
	Section testSectionSpec      `toml:"section"`
}

type testSectionSpec struct {
	Value Value[int] `toml:"value"`
}

// Resolve implements the config resolver interface.
func (s testSpec) Resolve() testConfig {
	return testConfig{
		Name:    s.Name.Or("default"),
		Timeout: s.Timeout.Or(time.Second),
		Prefix:  s.Prefix.Or(netip.MustParsePrefix("100.64.0.0/16")),
		Count:   s.Count.Or(0),
		Enabled: s.Enabled.Or(false),
		Ratio:   s.Ratio.Or(0),
		Items:   s.Items.Or(nil),
		Section: testSection{Value: s.Section.Value.Or(1)},
	}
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

	return Load[testConfig, testSpec](filesystem)
}

func TestValueWithDefault(t *testing.T) {
	t.Parallel()

	var unset Value[int]
	require.Equal(t, 5, unset.WithDefault(5).Or(0))

	setValue := 3
	set := Value[int]{value: &setValue}
	require.Equal(t, 3, set.WithDefault(5).Or(0))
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
	require.Equal(t, "custom", cfg.Name)
	require.Equal(t, time.Second, cfg.Timeout)
	require.Equal(t, netip.MustParsePrefix("100.64.1.0/24"), cfg.Prefix)
	require.Equal(t, 42, cfg.Count)
	require.True(t, cfg.Enabled)
	require.Equal(t, float32(0.5), cfg.Ratio)
	require.Equal(t, []string{"a", "b"}, cfg.Items)
	require.Equal(t, 42, cfg.Section.Value)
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
	require.Equal(t, "from-env", cfg.Name)
	require.Equal(t, 2*time.Minute, cfg.Timeout)
	require.Equal(t, netip.MustParsePrefix("100.64.2.0/24"), cfg.Prefix)
	require.Equal(t, 7, cfg.Count)
	require.True(t, cfg.Enabled)
	require.Equal(t, float32(0.25), cfg.Ratio)
	require.Equal(t, []string{"x", "y"}, cfg.Items)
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
	require.Equal(t, 42, cfg.Count)
	require.True(t, cfg.Enabled)
	require.Equal(t, float32(0.5), cfg.Ratio)
}

//nolint:paralleltest // Load uses the global flag set.
func TestLoadDefaults(t *testing.T) {
	filesystem := libfs.NewMemoryFS()
	writeConfig(t, filesystem, "name = \"custom\"\n")

	cfg, err := runLoad(t, filesystem, "--config", "/config.toml")
	require.NoError(t, err)
	require.Equal(t, "custom", cfg.Name)
	require.Equal(t, time.Second, cfg.Timeout)
	require.Equal(t, 1, cfg.Section.Value)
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
