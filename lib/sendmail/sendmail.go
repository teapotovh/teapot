package sendmail

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/wneessen/go-mail"
)

// SendMailConfig holds the configuration for sending plain text emails.
type SendMailConfig struct {
	// Address is the address of the SMTP server.
	Address string
	// From is the mail address used as sender.
	From string
	// Timeout is the timeout for SMTP operations.
	Timeout time.Duration
}

// Mailer sends plain text emails.
type Mailer interface {
	// Send sends a plain text email to the given recipient.
	Send(ctx context.Context, to, subject, body string) error
}

// SendMail sends plain text emails through an SMTP server.
type SendMail struct {
	client *mail.Client
	from   string
}

// Ensure SendMail implements Mailer.
var _ Mailer = (*SendMail)(nil)

// NewSendMail creates a SendMail from the given configuration.
func NewSendMail(config SendMailConfig) (*SendMail, error) {
	host, rawPort, err := net.SplitHostPort(config.Address)
	if err != nil {
		return nil, fmt.Errorf("error while parsing SMTP address %q: %w", config.Address, err)
	}

	port, err := strconv.Atoi(rawPort)
	if err != nil {
		return nil, fmt.Errorf("error while parsing SMTP port %q: %w", rawPort, err)
	}

	client, err := mail.NewClient(
		host,
		mail.WithPort(port),
		mail.WithTimeout(config.Timeout),
		mail.WithTLSPolicy(mail.NoTLS),
		mail.WithSMTPAuth(mail.SMTPAuthNoAuth),
	)
	if err != nil {
		return nil, fmt.Errorf("error while creating SMTP client: %w", err)
	}

	return &SendMail{
		client: client,
		from:   config.From,
	}, nil
}

// Send sends a plain text email to the given recipient.
func (m *SendMail) Send(ctx context.Context, to, subject, body string) error {
	msg := mail.NewMsg()

	if err := msg.From(m.from); err != nil {
		return fmt.Errorf("error while setting mail sender: %w", err)
	}

	if err := msg.To(to); err != nil {
		return fmt.Errorf("error while setting mail recipient: %w", err)
	}

	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextPlain, body, mail.WithPartEncoding(mail.NoEncoding))

	if err := m.client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("error while sending mail: %w", err)
	}

	return nil
}
