package builder

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestCopyFile(t *testing.T) {
	t.Parallel()

	const content = "static content"

	src := fstest.MapFS{
		"assets/logo.svg": &fstest.MapFile{Data: []byte(content)},
	}

	dir := t.TempDir()
	if err := copyFile(src, "assets/logo.svg", dir); err != nil {
		t.Fatal(err)
	}

	actual, err := fs.ReadFile(os.DirFS(dir), "assets/logo.svg")
	if err != nil {
		t.Fatal(err)
	}

	if string(actual) != content {
		t.Fatalf("expected content %q, got %q", content, actual)
	}
}

func TestWriteFile(t *testing.T) {
	t.Parallel()

	const content = "generated content"

	dir := t.TempDir()
	if err := writeFile(filepath.Join(dir, "nested", "index.html"), []byte(content)); err != nil {
		t.Fatal(err)
	}

	actual, err := fs.ReadFile(os.DirFS(dir), "nested/index.html")
	if err != nil {
		t.Fatal(err)
	}

	if string(actual) != content {
		t.Fatalf("expected content %q, got %q", content, actual)
	}
}
