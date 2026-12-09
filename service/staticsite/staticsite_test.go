package staticsite

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3cache"
)

func TestNewStaticSite(t *testing.T) {
	t.Parallel()

	site, err := NewStaticSite(testConfig(t), testLogger())
	if err != nil {
		t.Fatalf("NewStaticSite: %v", err)
	}

	if _, ok := site.users.UID("alice"); ok {
		t.Fatal("UID(alice) is cached, want an empty cache")
	}

	if len(site.ReadinessChecks()) == 0 {
		t.Fatal("ReadinessChecks() is empty")
	}

	if len(site.LivenessChecks()) == 0 {
		t.Fatal("LivenessChecks() is empty")
	}
}

func TestNewStaticSiteInvalidInterval(t *testing.T) {
	t.Parallel()

	config := testConfig(t)
	config.Users.Interval = 0

	if _, err := NewStaticSite(config, testLogger()); err == nil {
		t.Fatal("NewStaticSite error = nil, want an error")
	}
}

func TestStaticSiteFlagSetDefaults(t *testing.T) {
	t.Parallel()

	_, getConfig := StaticSiteFlagSet()

	config := getConfig()

	if config.Users.Interval != 5*time.Minute {
		t.Fatalf("Interval = %v, want %v", config.Users.Interval, 5*time.Minute)
	}

	if config.RemoteFiles.Address != "127.0.0.1:8147" {
		t.Fatalf("Address = %q, want %q", config.RemoteFiles.Address, "127.0.0.1:8147")
	}

	if config.WellKnown.CalendarURL != "https://calendar.teapot.ovh" {
		t.Fatalf("CalendarURL = %q, want %q", config.WellKnown.CalendarURL, "https://calendar.teapot.ovh")
	}

	if config.WellKnown.WebDavURL != "https://files.teapot.ovh/dav" {
		t.Fatalf("WebDavURL = %q, want %q", config.WellKnown.WebDavURL, "https://files.teapot.ovh/dav")
	}

	if config.WellKnown.DocsURL != "https://docs.teapot.ovh/" {
		t.Fatalf("DocsURL = %q, want %q", config.WellKnown.DocsURL, "https://docs.teapot.ovh/")
	}
}

func testWellKnownConfig() WellKnownConfig {
	return WellKnownConfig{
		CalendarURL: "https://calendar.teapot.ovh",
		WebDavURL:   "https://files.teapot.ovh/dav",
		DocsURL:     "https://docs.teapot.ovh/",
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()

	dir := t.TempDir()

	return Config{
		HTTPLog: httplog.HTTPLogConfig{Level: "info"},
		LDAP:    ldap.LDAPConfig{},
		Users: UserCacheConfig{
			Interval: time.Minute,
		},
		RemoteFiles: remotefiles.Config{
			Address: "localhost:8147",
		},
		S3: S3Config{
			URL: "http://localhost:9000",
			Cache: s3cache.S3CacheConfig{
				Bucket: "test",
				Path:   dir,
			},
		},
		WellKnown: testWellKnownConfig(),
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
}
