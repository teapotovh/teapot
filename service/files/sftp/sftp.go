// Package sftp provides SFTP access to the files store.
package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	sftplib "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/teapotovh/teapot/lib/sshsrv"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/files"
)

// SFTP serves the files of a user over SFTP.
type SFTP struct {
	logger *slog.Logger

	files   *files.Files
	metrics metrics
}

// NewSFTP returns a new SFTP service.
func NewSFTP(filesService *files.Files, logger *slog.Logger) *SFTP {
	s := SFTP{
		logger: logger,

		files: filesService,
	}

	s.metrics.initMetrics()

	return &s
}

// PublicKeys implements sshsrv.Authenticator.
func (s *SFTP) PublicKeys(ctx context.Context, username string) ([]ssh.PublicKey, error) {
	client, err := s.files.LDAPFactory().NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while creating ldap client: %w", err)
	}
	defer client.Close()

	user, err := client.User(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("error while looking up user %q: %w", username, err)
	}

	return user.SSHPublicKeys, nil
}

// Serve implements sshsrv.Subsystem.
func (s *SFTP) Serve(ctx context.Context, username string, channel ssh.Channel) error {
	ctx = wideevent.WithLogger(ctx, s.logger.With("username", username))

	session, err := s.files.Session(ctx, username)
	if err != nil {
		return fmt.Errorf("error while creating session for user %q: %w", username, err)
	}

	handler := &handler{
		ctx:     ctx,
		fs:      session.FS(),
		metrics: &s.metrics,
	}

	server := sftplib.NewRequestServer(channel, sftplib.Handlers{
		FileGet:  handler,
		FilePut:  handler,
		FileCmd:  handler,
		FileList: handler,
	})

	defer func() {
		if closeErr := server.Close(); closeErr != nil {
			s.logger.DebugContext(ctx, "error while closing SFTP server", "err", closeErr)
		}
	}()

	if err := server.Serve(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("error while serving SFTP session: %w", err)
	}

	return nil
}

// Ensure SFTP implements the SSH server interfaces.
var (
	_ sshsrv.Authenticator = (*SFTP)(nil)
	_ sshsrv.Subsystem     = (*SFTP)(nil)
)
