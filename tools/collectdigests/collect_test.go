package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCollect(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	writeTestFile(t, root, "cmd/netd/push.json", `{
  "operations": [
    {
      "command": "push",
      "root": {
        "mediaType": "application/vnd.oci.image.manifest.v1+json",
        "digest": "sha256:fa89522d3f98e20e723a41de3ab21971295fe0a4187e68fb7689e64dc263300b",
        "size": 2633
      }
    }
  ]
}`)

	writeTestFile(t, root, "images/postfix/push.json", `{
  "operations": [
    {
      "root": {
        "digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111"
      }
    }
  ]
}`)

	got, err := collect(root, []manifestFile{
		{image: "ghcr.io/teapotovh/netd", path: "cmd/netd/push.json"},
		{image: "ghcr.io/teapotovh/postfix", path: "images/postfix/push.json"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"ghcr.io/teapotovh/netd":    "sha256:fa89522d3f98e20e723a41de3ab21971295fe0a4187e68fb7689e64dc263300b",
		"ghcr.io/teapotovh/postfix": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
	}

	if len(got) != len(want) {
		t.Fatalf("expected %d digests, got %d", len(want), len(got))
	}

	for image, digest := range want {
		if got[image] != digest {
			t.Errorf("expected %s for %s, got %s", digest, image, got[image])
		}
	}
}

func TestImageName(t *testing.T) {
	t.Parallel()

	image, ok := imageName(queryRule{
		Name: "//cmd/netd:push",
		Attrs: []queryAttr{
			{Name: "registry", Value: "ghcr.io"},
			{Name: "repository", Value: "teapotovh/netd"},
		},
	})
	if !ok {
		t.Fatal("expected image name")
	}

	if image != "ghcr.io/teapotovh/netd" {
		t.Errorf("expected ghcr.io/teapotovh/netd, got %s", image)
	}
}

func TestCollectRejectsEmptyOperations(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestFile(t, root, "push.json", `{"operations":[]}`)

	_, err := collect(root, []manifestFile{{image: "ghcr.io/teapotovh/netd", path: "push.json"}})
	if !errors.Is(err, ErrNoOperations) {
		t.Errorf("expected %v, got %v", ErrNoOperations, err)
	}
}

func TestCollectRejectsEmptyDigest(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeTestFile(t, root, "push.json", `{"operations":[{"root":{}}]}`)

	_, err := collect(root, []manifestFile{{image: "ghcr.io/teapotovh/netd", path: "push.json"}})
	if !errors.Is(err, ErrNoDigest) {
		t.Errorf("expected %v, got %v", ErrNoDigest, err)
	}
}

func writeTestFile(t *testing.T, root, name, content string) {
	t.Helper()

	path := filepath.Join(root, name)

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
