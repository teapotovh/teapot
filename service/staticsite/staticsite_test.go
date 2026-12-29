package staticsite

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/httplog"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/s3cache"
)

func TestNewStaticSite(t *testing.T) {
	t.Parallel()

	site, err := NewStaticSite(fs.OS{}, testConfig(t), testLogger())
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

	if _, err := NewStaticSite(fs.OS{}, config, testLogger()); err == nil {
		t.Fatal("NewStaticSite error = nil, want an error")
	}
}

func TestStaticSiteConfigDefaults(t *testing.T) {
	t.Parallel()

	config := (Spec{}).Resolve()

	if config.Users.Interval != 5*time.Minute {
		t.Fatalf("Interval = %v, want %v", config.Users.Interval, 5*time.Minute)
	}

	if config.RemoteFiles.Address != "127.0.0.1:8147" {
		t.Fatalf("Address = %q, want %q", config.RemoteFiles.Address, "127.0.0.1:8147")
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()

	dir := t.TempDir()

	return Config{
		HTTPLog: httplog.HTTPLogConfig{Level: "info"},
		LDAP:    ldap.LDAPConfig{},
		Users: users.CacheConfig{
			Interval: time.Minute,
		},
		RemoteFiles: remotefiles.Config{
			Address: "localhost:8147",
		},
		S3: s3cache.Config{
			S3: s3.Config{
				URL:    "http://localhost:9000",
				Bucket: "test",
			},
			Path: dir,
		},
		WellKnown: testWellKnownConfig(),
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
}
