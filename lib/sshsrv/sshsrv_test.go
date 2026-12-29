package sshsrv

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/run"
)

type fakeStep struct {
	ctx    context.Context
	notify chan struct{}
}

// Context implements run.Step.
func (s *fakeStep) Context() context.Context {
	return s.ctx
}

// Notify implements run.Step.
func (s *fakeStep) Notify() {
	s.notify <- struct{}{}
}

// Add implements run.Step.
func (s *fakeStep) Add(string, run.Runnable) {}

// Wait implements run.Step.
func (s *fakeStep) Wait() {}

type fakeAuthenticator struct {
	keys []ssh.PublicKey
}

// PublicKeys implements Authenticator.
func (a *fakeAuthenticator) PublicKeys(_ context.Context, _ string) ([]ssh.PublicKey, error) {
	return a.keys, nil
}

type fakeSubsystem struct {
	users chan string
}

// Serve implements Subsystem.
func (s *fakeSubsystem) Serve(_ context.Context, username string, channel ssh.Channel) error {
	s.users <- username

	_, err := channel.Write([]byte("hello"))

	return err
}

func TestSSHSrvSession(t *testing.T) {
	t.Parallel()

	signer := newSigner(t)

	srv := newTestSSHSrv(t, &fakeAuthenticator{keys: []ssh.PublicKey{signer.PublicKey()}})

	users := make(chan string, 1)
	srv.Register(SubsystemSFTP, &fakeSubsystem{users: users})

	cancel, done := startSSHSrv(t, srv)

	client := dialSSHSrv(t, srv, "alice", ssh.PublicKeys(signer))

	output := readSubsystem(t, client)

	if output != "hello" {
		t.Errorf("subsystem output = %q, want %q", output, "hello")
	}

	if username := <-users; username != "alice" {
		t.Errorf("subsystem user = %q, want %q", username, "alice")
	}

	if err := client.Close(); err != nil {
		t.Fatalf("close client: %v", err)
	}

	config := &ssh.ClientConfig{
		User:            "alice",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(newSigner(t))},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec
		Timeout:         time.Second,
	}

	otherClient, err := ssh.Dial("tcp", sshAddr(t, srv), config)
	if err == nil {
		if closeErr := otherClient.Close(); closeErr != nil {
			t.Errorf("close client: %v", closeErr)
		}

		t.Fatal("ssh.Dial succeeded with an unauthorized public key")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after the context was canceled")
	}
}

func TestSSHSrvUnknownSubsystem(t *testing.T) {
	t.Parallel()

	signer := newSigner(t)

	srv := newTestSSHSrv(t, &fakeAuthenticator{keys: []ssh.PublicKey{signer.PublicKey()}})

	cancel, _ := startSSHSrv(t, srv)
	defer cancel()

	client := dialSSHSrv(t, srv, "alice", ssh.PublicKeys(signer))

	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("close client: %v", err)
		}
	}()

	session, err := client.NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	defer func() {
		if err := session.Close(); err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("close session: %v", err)
		}
	}()

	if err := session.RequestSubsystem("unknown"); err == nil {
		t.Fatal("RequestSubsystem for an unknown subsystem succeeded")
	}
}

func TestNewSSHSrvMissingHostKey(t *testing.T) {
	t.Parallel()

	_, err := NewSSHSrv(fs.OS{}, SSHSrvConfig{}, &fakeAuthenticator{}, slog.New(slog.DiscardHandler))
	if !errors.Is(err, ErrMissingHostKey) {
		t.Fatalf("NewSSHSrv error = %v, want %v", err, ErrMissingHostKey)
	}
}

func newTestSSHSrv(t *testing.T, auth Authenticator) *SSHSrv {
	t.Helper()

	srv, err := NewSSHSrv(
		fs.OS{},
		SSHSrvConfig{
			Address:       "127.0.0.1:0",
			HostKeyPath:   writeHostKey(t),
			ShutdownDelay: time.Second,
		},
		auth,
		slog.New(slog.DiscardHandler),
	)
	if err != nil {
		t.Fatalf("NewSSHSrv: %v", err)
	}

	return srv
}

func startSSHSrv(t *testing.T, srv *SSHSrv) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	step := &fakeStep{ctx: ctx, notify: make(chan struct{}, 1)}
	done := make(chan error, 1)

	go func() {
		done <- srv.Run(step)
	}()

	select {
	case <-step.notify:
	case err := <-done:
		cancel()

		t.Fatalf("Run stopped before it started: %v", err)
	}

	return cancel, done
}

func sshAddr(t *testing.T, srv *SSHSrv) string {
	t.Helper()

	srv.mu.Lock()
	defer srv.mu.Unlock()

	if srv.listener == nil {
		t.Fatal("SSH server is not listening")
	}

	return srv.listener.Addr().String()
}

func dialSSHSrv(t *testing.T, srv *SSHSrv, username string, method ssh.AuthMethod) *ssh.Client {
	t.Helper()

	config := &ssh.ClientConfig{
		User:            username,
		Auth:            []ssh.AuthMethod{method},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec
		Timeout:         time.Second,
	}

	client, err := ssh.Dial("tcp", sshAddr(t, srv), config)
	if err != nil {
		t.Fatalf("ssh.Dial: %v", err)
	}

	return client
}

func readSubsystem(t *testing.T, client *ssh.Client) string {
	t.Helper()

	session, err := client.NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}

	if err := session.RequestSubsystem(SubsystemSFTP); err != nil {
		t.Fatalf("RequestSubsystem: %v", err)
	}

	output, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	if err := session.Close(); err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("close session: %v", err)
	}

	return string(output)
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	return signer
}

func writeHostKey(t *testing.T) string {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal host key: %v", err)
	}

	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	path := filepath.Join(t.TempDir(), "host_key")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write host key: %v", err)
	}

	return path
}
