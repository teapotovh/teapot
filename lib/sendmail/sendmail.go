package sendmail

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	netmail "net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/wneessen/go-mail"
)

// ErrInvalidFrom is returned when the configured sender address is invalid.
var ErrInvalidFrom = errors.New("invalid sender address")

// SendMailConfig holds the configuration for sending plain text emails.
type SendMailConfig struct {
	// Address is the address of the SMTP server.
	Address string
	// From is the mail address used as sender, optionally with a display name.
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
	client     *mail.Client
	from       string
	fromName   string
	fromDomain string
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

	addr, err := netmail.ParseAddress(config.From)
	if err != nil {
		return nil, fmt.Errorf("error while parsing sender address %q: %w", config.From, err)
	}

	at := strings.LastIndex(addr.Address, "@")
	if at < 0 || at == len(addr.Address)-1 {
		return nil, fmt.Errorf("%w: %q: missing domain", ErrInvalidFrom, config.From)
	}

	domain := addr.Address[at+1:]

	client, err := mail.NewClient(
		host,
		mail.WithPort(port),
		mail.WithTimeout(config.Timeout),
		mail.WithTLSPolicy(mail.NoTLS),
		mail.WithSMTPAuth(mail.SMTPAuthNoAuth),
		mail.WithHELO(domain),
	)
	if err != nil {
		return nil, fmt.Errorf("error while creating SMTP client: %w", err)
	}

	return &SendMail{
		client:     client,
		from:       addr.Address,
		fromName:   addr.Name,
		fromDomain: domain,
	}, nil
}

// Send sends a plain text email to the given recipient.
func (m *SendMail) Send(ctx context.Context, to, subject, body string) error {
	msg := mail.NewMsg()

	if m.fromName != "" {
		if err := msg.FromFormat(m.fromName, m.from); err != nil {
			return fmt.Errorf("error while setting mail sender: %w", err)
		}
	} else if err := msg.From(m.from); err != nil {
		return fmt.Errorf("error while setting mail sender: %w", err)
	}

	if err := msg.To(to); err != nil {
		return fmt.Errorf("error while setting mail recipient: %w", err)
	}

	// Build a random RFC 4122 version 4 UUID for the Message-ID.
	var uuid [16]byte
	if _, err := rand.Read(uuid[:]); err != nil {
		return fmt.Errorf("error while generating message ID: %w", err)
	}

	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	msg.SetMessageIDWithValue(fmt.Sprintf(
		"%x-%x-%x-%x-%x@%s",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16], m.fromDomain,
	))

	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextPlain, body, mail.WithPartEncoding(mail.NoEncoding))

	if err := m.client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("error while sending mail: %w", err)
	}

	return nil
}
