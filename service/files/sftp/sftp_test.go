package sftp

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"

	sftplib "github.com/pkg/sftp"

	"github.com/teapotovh/teapot/service/files/store"
)

func TestSFTPHandler(t *testing.T) {
	t.Parallel()

	storage, err := store.NewMem()
	if err != nil {
		t.Fatalf("NewMem: %v", err)
	}

	handler := &handler{
		ctx:     context.Background(),
		fs:      storage.For(1),
		metrics: &metrics{},
	}
	handler.metrics.initMetrics()

	clientConn, serverConn := net.Pipe()

	server := sftplib.NewRequestServer(serverConn, sftplib.Handlers{
		FileGet:  handler,
		FilePut:  handler,
		FileCmd:  handler,
		FileList: handler,
	})

	serveErr := make(chan error, 1)

	go func() {
		serveErr <- server.Serve()
	}()

	client, err := sftplib.NewClientPipe(clientConn, clientConn)
	if err != nil {
		t.Fatalf("NewClientPipe: %v", err)
	}

	if err := client.Mkdir("/dir"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	file, err := client.Create("/dir/file.txt")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := file.Write([]byte("hello world")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	read, err := client.Open("/dir/file.txt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	data, err := io.ReadAll(read)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if err := read.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if string(data) != "hello world" {
		t.Errorf("file content = %q, want %q", data, "hello world")
	}

	info, err := client.Stat("/dir/file.txt")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	if info.Size() != int64(len("hello world")) {
		t.Errorf("file size = %d, want %d", info.Size(), len("hello world"))
	}

	entries, err := client.ReadDir("/dir")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	if len(entries) != 1 || entries[0].Name() != "file.txt" {
		t.Errorf("ReadDir = %v, want one entry named %q", entries, "file.txt")
	}

	file, err = client.Create("/dir/other.txt")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := file.Write([]byte("other")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := client.Rename("/dir/other.txt", "/dir/file.txt"); err != nil {
		t.Fatalf("Rename over an existing file: %v", err)
	}

	read, err = client.Open("/dir/file.txt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	data, err = io.ReadAll(read)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if err := read.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if string(data) != "other" {
		t.Errorf("renamed file content = %q, want %q", data, "other")
	}

	if err := client.Remove("/dir/file.txt"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if _, err := client.Stat("/dir/file.txt"); err == nil {
		t.Error("Stat succeeded for a removed file")
	}

	if err := client.RemoveDirectory("/dir"); err != nil {
		t.Fatalf("RemoveDirectory: %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("close client: %v", err)
	}

	if err := <-serveErr; err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("Serve: %v", err)
	}
}
