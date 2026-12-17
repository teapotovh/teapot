package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/teapotovh/teapot/lib/run"
)

func TestFSWriteRead(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1000)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := put(ctx, fs, "/a/f.txt", bytes.NewBufferString("hello")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	inode, err := fs.Stat(ctx, "/a/f.txt")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if inode.Size != 5 {
		t.Fatalf("Stat size = %d, want 5", inode.Size)
	}

	file, err := fs.Open(ctx, "/a/f.txt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if string(data) != "hello" {
		t.Fatalf("content = %q, want %q", data, "hello")
	}

	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := fs.Rename(ctx, "/a/f.txt", "/a/g.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if _, err := fs.Stat(ctx, "/a/f.txt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stat old path error = %v, want not found", err)
	}

	if _, err := fs.Stat(ctx, "/a/g.txt"); err != nil {
		t.Fatalf("Stat new path: %v", err)
	}

	page, err := fs.List(ctx, "/a", nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(page.Inodes) != 1 || page.Inodes[0].Name != "g.txt" {
		t.Fatalf("List = %+v, want one g.txt", page.Inodes)
	}

	if err := fs.Delete(ctx, "/a/g.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	page, err = fs.List(ctx, "/a", nil)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}

	if len(page.Inodes) != 0 {
		t.Fatalf("List after delete = %+v, want empty", page.Inodes)
	}
}

func TestFSRandomAccessWrite(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1000)

	writer, err := fs.Put(ctx, "/f.bin")
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	if _, err := writer.WriteAt([]byte("world"), 6); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}

	if _, err := writer.WriteAt([]byte("hello "), 0); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	file, err := fs.Open(ctx, "/f.bin")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if string(data) != "hello world" {
		t.Errorf("content = %q, want %q", data, "hello world")
	}

	inode, err := fs.Stat(ctx, "/f.bin")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if inode.Size != int64(len("hello world")) {
		t.Errorf("size = %d, want %d", inode.Size, len("hello world"))
	}

	written := writer.Inode()
	if written.NodeID != inode.NodeID || written.Size != inode.Size || written.Hash != inode.Hash {
		t.Errorf("writer inode = %+v, want %+v", written, inode)
	}
}

func TestFSQuota(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStoreWith(t, newMemDB(10), newMemBlob())
	fs := store.For(1009)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := put(ctx, fs, "/a/f", bytes.NewBufferString("123456")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := put(ctx, fs, "/a/g", bytes.NewBufferString("12345")); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("Put over quota error = %v, want %v", err, ErrQuotaExceeded)
	}

	if _, err := fs.Stat(ctx, "/a/g"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stat over quota = %v, want not found", err)
	}

	if err := put(ctx, fs, "/a/f", bytes.NewBufferString("1234567890")); err != nil {
		t.Fatalf("Put overwrite: %v", err)
	}

	if err := put(ctx, fs, "/a/g", bytes.NewBufferString("1")); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("Put over quota after overwrite error = %v, want %v", err, ErrQuotaExceeded)
	}

	if err := fs.Delete(ctx, "/a/f"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if err := put(ctx, fs, "/a/g", bytes.NewBufferString("1234567890")); err != nil {
		t.Fatalf("Put after delete: %v", err)
	}
}

func TestFSQuotaWrite(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStoreWith(t, newMemDB(10), newMemBlob())
	fs := store.For(1010)

	if err := put(ctx, fs, "/f", bytes.NewBufferString("123456")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	for path, want := range map[string]int64{"/f": 10, "/g": 4} {
		available, err := fs.Available(ctx, path)
		if err != nil {
			t.Fatalf("Available(%q): %v", path, err)
		}

		if available != want {
			t.Errorf("Available(%q) = %d, want %d", path, available, want)
		}
	}

	writer, err := fs.Put(ctx, "/g")
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	if _, err := writer.Write([]byte("1234")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if _, err := writer.Write([]byte("5")); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("Write over quota error = %v, want %v", err, ErrQuotaExceeded)
	}

	if _, err := writer.WriteAt([]byte("5"), 4); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("WriteAt over quota error = %v, want %v", err, ErrQuotaExceeded)
	}

	if err := writer.Abort(); err != nil {
		t.Fatalf("Abort: %v", err)
	}
}

func TestFSNameValidation(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1001)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	for _, path := range []string{"/a/b\x00c"} {
		if err := put(ctx, fs, path, bytes.NewBufferString("x")); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Put(%q) error = %v, want invalid path", path, err)
		}
	}

	for _, path := range []string{"/a/b\x01c"} {
		if err := put(ctx, fs, path, bytes.NewBufferString("x")); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("Put(%q) error = %v, want invalid name", path, err)
		}
	}

	for _, path := range []string{"/a/..", "/a/../b"} {
		if err := put(ctx, fs, path, bytes.NewBufferString("x")); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Put(%q) error = %v, want invalid path", path, err)
		}
	}
}

func TestFSDeleteNonEmptyDirectory(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1002)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := put(ctx, fs, "/a/f", bytes.NewBufferString("x")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := fs.Delete(ctx, "/a"); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("Delete error = %v, want ErrNotEmpty", err)
	}
}

func TestFSRenameCycle(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1003)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := fs.Mkdir(ctx, "/a/b"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := fs.Rename(ctx, "/a", "/a/b/a"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("Rename error = %v, want invalid path", err)
	}
}

func TestFSMkdirParents(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1008)

	if err := fs.Mkdir(ctx, "/a/b/c"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	for _, path := range []string{"/a", "/a/b", "/a/b/c"} {
		inode, err := fs.Stat(ctx, path)
		if err != nil {
			t.Fatalf("Stat(%q): %v", path, err)
		}

		if inode.Kind != KindDirectory {
			t.Fatalf("Stat(%q) kind = %v, want directory", path, inode.Kind)
		}
	}

	if err := fs.Mkdir(ctx, "/a/b/c"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("Mkdir existing error = %v, want already exists", err)
	}

	if err := put(ctx, fs, "/a/b/file", bytes.NewBufferString("x")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := fs.Mkdir(ctx, "/a/b/file/child"); !errors.Is(err, ErrNotDirectory) {
		t.Fatalf("Mkdir below file error = %v, want not directory", err)
	}
}

func TestFSDeepPath(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1004)

	path := ""
	for i := range 64 {
		path += fmt.Sprintf("/d%d", i)

		if err := fs.Mkdir(ctx, path); err != nil {
			t.Fatalf("Mkdir(%q): %v", path, err)
		}
	}

	if _, err := fs.Stat(ctx, path); err != nil {
		t.Fatalf("Stat(%q): %v", path, err)
	}
}

func TestFSListPagination(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1005)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	for i := range 300 {
		name := fmt.Sprintf("/a/f%03d", i)
		if err := put(ctx, fs, name, bytes.NewBufferString("x")); err != nil {
			t.Fatalf("Put(%q): %v", name, err)
		}
	}

	page, err := fs.List(ctx, "/a", nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(page.Inodes) != PageSize || page.Cursor == nil {
		t.Fatalf("first page = %d inodes, cursor %v; want %d and a cursor", len(page.Inodes), page.Cursor, PageSize)
	}

	page, err = fs.List(ctx, "/a", page.Cursor)
	if err != nil {
		t.Fatalf("List second page: %v", err)
	}

	if len(page.Inodes) != 300-PageSize || page.Cursor != nil {
		t.Fatalf("second page = %d inodes, cursor %v", len(page.Inodes), page.Cursor)
	}
}

func TestFSListRoot(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1006)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	page, err := fs.List(ctx, "/", nil)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(page.Inodes) != 1 || page.Inodes[0].Name != "a" {
		t.Fatalf("List = %+v, want one a", page.Inodes)
	}
}

func TestFSDuplicateChildNames(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1010)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := put(ctx, fs, "/a/f", bytes.NewBufferString("first")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	first, err := fs.Stat(ctx, "/a/f")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if err := put(ctx, fs, "/a/f", bytes.NewBufferString("second")); err != nil {
		t.Fatalf("Put overwrite: %v", err)
	}

	second, err := fs.Stat(ctx, "/a/f")
	if err != nil {
		t.Fatalf("Stat overwrite: %v", err)
	}

	if second.NodeID != first.NodeID {
		t.Fatalf("node id = %d, want %d", second.NodeID, first.NodeID)
	}

	if second.Size != 6 {
		t.Fatalf("size = %d, want 6", second.Size)
	}

	if err := put(ctx, fs, "/a", bytes.NewBufferString("x")); !errors.Is(err, ErrIsDirectory) {
		t.Fatalf("Put over directory error = %v, want %v", err, ErrIsDirectory)
	}
}

func TestFSConcurrentWrites(t *testing.T) {
	t.Parallel()

	store, ctx := newTestStore(t)
	fs := store.For(1011)

	const workers = 8

	errs := make(chan error, workers*2)

	for i := range workers {
		go func() {
			errs <- fs.Mkdir(ctx, fmt.Sprintf("/dir%d", i))

			errs <- put(ctx, fs, fmt.Sprintf("/dir%d/file", i), bytes.NewBufferString("x"))
		}()
	}

	for range workers * 2 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent write: %v", err)
		}
	}

	for i := range workers {
		if _, err := fs.Stat(ctx, fmt.Sprintf("/dir%d/file", i)); err != nil {
			t.Fatalf("Stat(%d): %v", i, err)
		}
	}

	errs = make(chan error, workers)

	for range workers {
		go func() { errs <- fs.Mkdir(ctx, "/same") }()
	}

	created := 0

	for range workers {
		err := <-errs
		if err == nil {
			created++
		} else if !errors.Is(err, ErrAlreadyExists) {
			t.Fatalf("Mkdir same path error = %v, want already exists", err)
		}
	}

	if created != 1 {
		t.Fatalf("successful Mkdir = %d, want 1", created)
	}
}

type readyService chan struct{}

func (s readyService) Run(step run.Step) error {
	select {
	case s <- struct{}{}:
	default:
	}

	step.Notify()

	<-step.Context().Done()

	return nil
}

func put(ctx context.Context, fs *FS, path string, r io.Reader) error {
	writer, err := fs.Put(ctx, path)
	if err != nil {
		return err
	}

	if _, err := io.Copy(writer, r); err != nil {
		return errors.Join(err, writer.Abort())
	}

	return writer.Close()
}

func newTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()

	return newTestStoreWith(t, newMemDB(0), newMemBlob())
}

func newTestStoreWith(
	t *testing.T,
	db *memDB,
	blob *memBlob,
) (*Store, context.Context) {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)

	store, err := NewStore(db, blob)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(readyService, 1)
	errs := make(chan error, 1)

	runner := run.NewRun(run.RunConfig{Timeout: 10 * time.Second}, logger)
	runner.Add("store", store, nil)
	runner.Add("ready", ready, nil)

	go func() {
		errs <- runner.Run(ctx)
	}()

	select {
	case <-ready:
	case err := <-errs:
		cancel()
		t.Fatalf("Run: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("store did not become ready")
	}

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-errs:
			if err != nil {
				t.Errorf("Run returned an error: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("store did not stop")
		}
	})

	return store, ctx
}
