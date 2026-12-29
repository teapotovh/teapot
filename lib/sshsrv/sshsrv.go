// Package sshsrv provides an SSH server.
package sshsrv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/teapotovh/teapot/lib/fs"
	fsutil "github.com/teapotovh/teapot/lib/fs/util"
	"github.com/teapotovh/teapot/lib/run"
)

const (
	// SubsystemSFTP is the subsystem name for SFTP.
	SubsystemSFTP = "sftp"

	serverVersion          = "SSH-2.0-teapot"
	channelTypeSession     = "session"
	requestTypeSubsystem   = "subsystem"
	requestTypeKeepAlive   = "keepalive@openssh.com"
	unknownChannelTypeText = "unsupported channel type"
)

// ErrMissingHostKey reports that the host key path is empty.
var ErrMissingHostKey = errors.New("missing SSH host key path")

// ErrUnknownKey reports that a public key does not belong to the user.
var ErrUnknownKey = errors.New("unknown SSH public key")

// SSHSrvConfig is the configuration for an SSH server.
type SSHSrvConfig struct {
	// Address is the address on which the server listens.
	Address string
	// HostKeyPath is the path to the SSH host private key.
	HostKeyPath string
	// ShutdownDelay is the allowed wait time for open connections to close.
	ShutdownDelay time.Duration
}

// Authenticator provides the SSH public keys of users.
type Authenticator interface {
	// PublicKeys returns the public keys of the user.
	PublicKeys(ctx context.Context, username string) ([]ssh.PublicKey, error)
}

// Subsystem serves a named SSH subsystem.
type Subsystem interface {
	// Serve serves the subsystem for the given user on the given channel.
	Serve(ctx context.Context, username string, channel ssh.Channel) error
}

type unit struct{}

// SSHSrv is an SSH server.
type SSHSrv struct {
	logger *slog.Logger

	ctx      context.Context
	config   *ssh.ServerConfig
	auth     Authenticator
	address  string
	delay    time.Duration
	metrics  metrics
	running  atomic.Bool
	wg       sync.WaitGroup
	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]unit
	services map[string]Subsystem
}

// NewSSHSrv loads the host key and returns a new SSH server.
func NewSSHSrv(fs fs.Read, config SSHSrvConfig, auth Authenticator, logger *slog.Logger) (*SSHSrv, error) {
	if config.HostKeyPath == "" {
		return nil, ErrMissingHostKey
	}

	key, err := fsutil.ReadFile(fs, config.HostKeyPath)
	if err != nil {
		return nil, fmt.Errorf("error while reading SSH host key: %w", err)
	}

	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("error while parsing SSH host key: %w", err)
	}

	inner := &ssh.ServerConfig{
		ServerVersion: serverVersion,
	}
	inner.AddHostKey(signer)

	srv := SSHSrv{
		logger: logger,

		config:   inner,
		auth:     auth,
		address:  config.Address,
		delay:    config.ShutdownDelay,
		conns:    map[net.Conn]unit{},
		services: map[string]Subsystem{},
	}

	inner.PublicKeyCallback = srv.authorizeKey
	srv.metrics.initMetrics()

	return &srv, nil
}

// Register registers a subsystem with the server. Call it before Run.
func (s *SSHSrv) Register(name string, subsystem Subsystem) {
	if _, ok := s.services[name]; ok {
		s.logger.Warn("overwriting SSH subsystem", "name", name)
	}

	s.services[name] = subsystem

	s.logger.Info("registering SSH subsystem", "name", name)
}

// Run implements run.Runnable.
func (s *SSHSrv) Run(step run.Step) (err error) {
	ctx := step.Context()
	s.ctx = ctx

	cfg := net.ListenConfig{}

	s.mu.Lock()
	s.listener, err = cfg.Listen(ctx, "tcp", s.address)
	s.mu.Unlock()

	if err != nil {
		return fmt.Errorf("error while listening on tcp socket %q: %w", s.address, err)
	}

	s.running.Store(true)

	defer func() {
		s.running.Store(false)

		if listErr := s.listener.Close(); listErr != nil && !errors.Is(listErr, net.ErrClosed) && err == nil {
			err = fmt.Errorf("error while closing SSH listener: %w", listErr)
		}
	}()

	step.Notify()

	// Unblock Accept when the context is canceled.
	stop := context.AfterFunc(ctx, func() {
		if listErr := s.listener.Close(); listErr != nil && !errors.Is(listErr, net.ErrClosed) {
			s.logger.DebugContext(ctx, "error while closing SSH listener during shutdown", "err", listErr)
		}
	})
	defer stop()

	for {
		conn, acceptErr := s.listener.Accept()
		if acceptErr != nil {
			if ctx.Err() != nil {
				break
			}

			var opErr *net.OpError
			if ok := errors.As(acceptErr, &opErr); ok && opErr.Timeout() { // type assertion to detect a network timeout
				continue
			}

			s.logger.WarnContext(ctx, "error while accepting incoming connection", "err", acceptErr)

			continue
		}

		s.wg.Add(1)

		go s.handleConn(ctx, conn)
	}

	s.logger.DebugContext(ctx, "gracefully closing SSH connections")

	if s.waitConnections(s.delay) {
		return nil
	}

	s.logger.Warn("graceful shutdown timed out, closing SSH connections")

	s.closeConnections()
	s.wg.Wait()

	return nil
}

func (s *SSHSrv) authorizeKey(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	start := time.Now()

	err := s.authorize(meta.User(), key)
	s.metrics.observeAuth(start, err)

	if err != nil {
		return nil, fmt.Errorf("public key rejected: %w", err)
	}

	return &ssh.Permissions{}, nil
}

func (s *SSHSrv) authorize(username string, key ssh.PublicKey) error {
	keys, err := s.auth.PublicKeys(s.ctx, username)
	if err != nil {
		return fmt.Errorf("error while fetching the public keys of user %q: %w", username, err)
	}

	for _, candidate := range keys {
		if bytes.Equal(candidate.Marshal(), key.Marshal()) {
			return nil
		}
	}

	return ErrUnknownKey
}

func (s *SSHSrv) handleConn(ctx context.Context, conn net.Conn) {
	defer s.wg.Done()

	s.mu.Lock()
	s.conns[conn] = unit{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
	}()

	sshConn, channels, requests, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		s.metrics.incConnections(err)
		s.logger.WarnContext(ctx, "error while establishing SSH connection", "err", err, "remote", conn.RemoteAddr())

		if closeErr := conn.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			s.logger.DebugContext(ctx, "error while closing SSH connection", "err", closeErr)
		}

		return
	}

	s.metrics.incConnections(nil)

	s.metrics.incActive()
	defer s.metrics.decActive()

	defer func() {
		if closeErr := sshConn.Close(); closeErr != nil {
			s.logger.DebugContext(ctx, "error while closing SSH connection", "err", closeErr)
		}
	}()

	go s.handleGlobalRequests(ctx, requests)

	for newChannel := range channels {
		if newChannel.ChannelType() != channelTypeSession {
			if err := newChannel.Reject(ssh.UnknownChannelType, unknownChannelTypeText); err != nil {
				s.logger.DebugContext(ctx, "error while rejecting SSH channel", "err", err)
			}

			continue
		}

		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			s.logger.WarnContext(ctx, "error while accepting SSH channel", "err", err)

			continue
		}

		go s.handleSession(ctx, sshConn.User(), channel, channelRequests)
	}
}

func (s *SSHSrv) handleGlobalRequests(ctx context.Context, requests <-chan *ssh.Request) {
	for request := range requests {
		keepAlive := request.Type == requestTypeKeepAlive

		if err := request.Reply(keepAlive, nil); err != nil {
			s.logger.DebugContext(ctx, "error while replying to SSH request", "type", request.Type, "err", err)
		}
	}
}

func (s *SSHSrv) handleSession(
	ctx context.Context,
	username string,
	channel ssh.Channel,
	requests <-chan *ssh.Request,
) {
	defer func() {
		if err := channel.Close(); err != nil {
			s.logger.DebugContext(ctx, "error while closing SSH channel", "err", err)
		}
	}()

	for request := range requests {
		if request.Type != requestTypeSubsystem {
			if err := request.Reply(false, nil); err != nil {
				s.logger.DebugContext(ctx, "error while rejecting SSH request", "type", request.Type, "err", err)
			}

			continue
		}

		var payload struct{ Name string }

		if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
			s.logger.WarnContext(ctx, "error while parsing SSH subsystem request", "err", err)

			if replyErr := request.Reply(false, nil); replyErr != nil {
				s.logger.DebugContext(ctx, "error while rejecting SSH request", "err", replyErr)
			}

			return
		}

		subsystem := s.services[payload.Name]

		if subsystem == nil {
			if err := request.Reply(false, nil); err != nil {
				s.logger.DebugContext(ctx, "error while rejecting SSH request", "name", payload.Name, "err", err)
			}

			continue
		}

		if err := request.Reply(true, nil); err != nil {
			s.logger.DebugContext(ctx, "error while accepting SSH subsystem", "name", payload.Name, "err", err)

			return
		}

		if err := subsystem.Serve(ctx, username, channel); err != nil {
			s.logger.WarnContext(ctx, "error while serving SSH subsystem", "name", payload.Name, "err", err)
		}

		return
	}
}

func (s *SSHSrv) waitConnections(timeout time.Duration) bool {
	done := make(chan struct{})

	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (s *SSHSrv) closeConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for conn := range s.conns {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			s.logger.Debug("error while closing SSH connection", "err", err)
		}
	}
}
