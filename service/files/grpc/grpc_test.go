package grpc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	grpcpkg "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/teapotovh/teapot/lib/run"
	filespb "github.com/teapotovh/teapot/proto/files"
	"github.com/teapotovh/teapot/service/files/store"
)

func TestServerStat(t *testing.T) {
	t.Parallel()

	client, st, ctx := newTestClient(t)
	fs := st.For(1)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := putFile(ctx, fs, "/a/f", strings.NewReader("hello")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	inode, err := client.Stat(ctx, &filespb.StatRequest{Uid: 1, Path: "/a/f"})
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if inode.GetName() != "f" || inode.GetFile().GetSize() != 5 {
		t.Fatalf("Stat = %#v, want file f with size 5", inode)
	}

	root, err := client.Stat(ctx, &filespb.StatRequest{Uid: 1, Path: "/"})
	if err != nil {
		t.Fatalf("Stat root: %v", err)
	}

	if root.GetDirectory() == nil {
		t.Fatalf("Stat root = %#v, want a directory", root)
	}
}

func TestServerList(t *testing.T) {
	t.Parallel()

	client, st, ctx := newTestClient(t)
	fs := st.For(2)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	for _, name := range []string{"b", "a"} {
		if err := putFile(ctx, fs, "/a/"+name, strings.NewReader("x")); err != nil {
			t.Fatalf("Put(%q): %v", name, err)
		}
	}

	page, err := client.List(ctx, &filespb.ListRequest{Uid: 2, Path: "/a"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(page.GetInodes()) != 2 || page.GetInodes()[0].GetName() != "a" ||
		page.GetInodes()[1].GetName() != "b" || page.GetCursor() != "" {
		t.Fatalf("List = %#v, want [a b] without a cursor", page)
	}
}

func TestServerErrorMapping(t *testing.T) {
	t.Parallel()

	client, st, ctx := newTestClient(t)
	fs := st.For(3)

	if err := fs.Mkdir(ctx, "/a"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := putFile(ctx, fs, "/a/f", strings.NewReader("x")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	_, err := client.Stat(ctx, &filespb.StatRequest{Uid: 3, Path: "/missing"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("Stat missing code = %v, want %v", status.Code(err), codes.NotFound)
	}

	_, err = client.List(ctx, &filespb.ListRequest{Uid: 3, Path: "/a/f"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("List file code = %v, want %v", status.Code(err), codes.FailedPrecondition)
	}

	_, err = client.Stat(ctx, &filespb.StatRequest{Uid: 3, Path: "relative"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("Stat relative code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func newMemoryStore(t *testing.T) (*store.Store, context.Context) {
	t.Helper()

	st, err := store.NewMem()
	if err != nil {
		t.Fatalf("NewMem: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	ready := make(readyService, 1)

	runner := run.NewRun(run.RunConfig{Timeout: 5 * time.Second}, slog.New(slog.DiscardHandler))
	runner.Add("store", st, nil)
	runner.Add("ready", ready, nil)

	go func() {
		done <- runner.Run(ctx)
	}()

	select {
	case <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("store Run: %v", err)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("store did not start")
	}

	t.Cleanup(func() {
		cancel()

		if err := <-done; err != nil {
			t.Errorf("store Run: %v", err)
		}
	})

	return st, ctx
}

func newTestClient(t *testing.T) (filespb.FilesClient, *store.Store, context.Context) {
	t.Helper()

	st, ctx := newMemoryStore(t)

	listener := bufconn.Listen(1 << 20)
	server := grpcpkg.NewServer(grpcpkg.ForceServerCodec(vtcodec.Codec{}))
	filespb.RegisterFilesServer(server, NewServer(filesStore{st}))

	go func() {
		if err := server.Serve(listener); err != nil {
			t.Logf("gRPC server stopped: %v", err)
		}
	}()

	conn, err := grpcpkg.NewClient(
		"passthrough:///bufconn",
		grpcpkg.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpcpkg.WithTransportCredentials(insecure.NewCredentials()),
		grpcpkg.WithDefaultCallOptions(grpcpkg.ForceCodec(vtcodec.Codec{})),
	)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()

		server.Stop()

		_ = listener.Close()
	})

	return filespb.NewFilesClient(conn), st, ctx
}

type filesStore struct {
	st *store.Store
}

// Store implements Files.
func (f filesStore) Store() *store.Store {
	return f.st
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

func putFile(ctx context.Context, fs *store.FS, path string, r io.Reader) error {
	writer, err := fs.Put(ctx, path)
	if err != nil {
		return err
	}

	if _, err := io.Copy(writer, r); err != nil {
		return errors.Join(err, writer.Abort())
	}

	return writer.Close()
}
