package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

func TestWriteVersions(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	digests := map[string]string{
		"ghcr.io/teapotovh/netd":      "sha256:b44bf58881d723504fa632c25aa27bb3eb6b6d28cbc02e9dfe08d8766c8f6367",
		"ghcr.io/teapotovh/kontakted": "sha256:11d0a5df9df9e64f8e0d5e6a5f3a7e8f3c9d3e3d5f9b2a4e2f7c9a1b3d5e7f9a",
	}

	if err := writeVersions(root, digests); err != nil {
		t.Fatal(err)
	}

	var component kustomization
	if err := yaml.Unmarshal([]byte(readFile(t, root+"/"+versionsFile)), &component); err != nil {
		t.Fatal(err)
	}

	if component.Kind != componentKind {
		t.Errorf("expected component, got %s", component.Kind)
	}

	if len(component.Images) != len(digests) {
		t.Fatalf("expected %d images, got %d", len(digests), len(component.Images))
	}

	for i, image := range component.Images {
		var name string

		switch i {
		case 0:
			name = "ghcr.io/teapotovh/kontakted"
		case 1:
			name = "ghcr.io/teapotovh/netd"
		}

		if image.Name != name {
			t.Errorf("expected %s, got %s", name, image.Name)
		}

		if image.Digest != digests[name] {
			t.Errorf("expected digest %s, got %s", digests[name], image.Digest)
		}
	}
}

func TestParseDigests(t *testing.T) {
	t.Parallel()

	const digest = "sha256:b44bf58881d723504fa632c25aa27bb3eb6b6d28cbc02e9dfe08d8766c8f6367"

	digests, err := parseDigests([]byte(`{"ghcr.io/teapotovh/netd":"` + digest + `"}`))
	if err != nil {
		t.Fatal(err)
	}

	if digests["ghcr.io/teapotovh/netd"] != digest {
		t.Errorf("expected %s, got %s", digest, digests["ghcr.io/teapotovh/netd"])
	}

	if _, err := parseDigests([]byte(`{}`)); !errors.Is(err, ErrNoDigests) {
		t.Errorf("expected %v, got %v", ErrNoDigests, err)
	}

	if _, err := parseDigests([]byte(`{"ghcr.io/teapotovh/netd":"bad"}`)); !errors.Is(err, ErrBadDigest) {
		t.Errorf("expected %v, got %v", ErrBadDigest, err)
	}
}

func TestWriteGitRepository(t *testing.T) {
	t.Parallel()

	*tag = "v0.0.0-test"

	root := t.TempDir()

	if err := writeGitRepository(root, "github.com/teapotovh/teapot"); err != nil {
		t.Fatal(err)
	}

	data := readFile(t, root+"/"+gitRepositoryFile)

	for _, want := range []string{
		"url: https://github.com/teapotovh/teapot",
		"branch: release/v0.0.0-test",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("missing %q:\n%s", want, data)
		}
	}

	if strings.Contains(data, "{{") {
		t.Errorf("unevaluated template:\n%s", data)
	}
}

func readFile(t *testing.T, file string) string {
	t.Helper()

	data, err := os.ReadFile(file) //nolint:gosec
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}
