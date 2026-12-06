package ldap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-ldap/ldap/v3"
	"go.opentelemetry.io/otel/attribute"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/tmplstring"
)

var (
	ErrEntityNotFound     = errors.New("entity not found")
	ErrTooManyMatches     = errors.New("too many matches for user search")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrClientCreation     = errors.New("error while creating LDAP client")
)

type userFilterTemplateValues struct {
	Username string
}

type groupFilterTemplateValues struct {
	Groupname string
}

type accessFilterTemplateValues struct {
	Accessname string
}

// Client holds a connection to an LDAP server and can be used to perform
// high-level user-management instructions on that server.
type Client struct {
	logger *slog.Logger

	ctx     context.Context
	conn    *ldap.Conn
	errored bool
	metrics *metrics

	usersDN        string
	usersFilter    *tmplstring.TMPL[userFilterTemplateValues]
	groupsDN       string
	groupsFilter   *tmplstring.TMPL[groupFilterTemplateValues]
	adminGroupDN   string
	accessesDN     string
	accessesFilter *tmplstring.TMPL[accessFilterTemplateValues]
}

func (c *Client) Authenticate(ctx context.Context, username string, password string) (user *User, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.Authenticate")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("username", username))

	entry, err := c.findUser(ctx, username)
	if err != nil {
		if errors.Is(err, ErrEntityNotFound) {
			return nil, ErrInvalidCredentials
		}

		c.errored = true

		return nil, fmt.Errorf("error while looking up user for bind: %w", err)
	}

	if err := bind(ctx, c.metrics, c.conn, entry.DN, password); err != nil {
		// NOTE: we don't consider a bind error an error on the connection, so we don't set errored here.
		return nil, fmt.Errorf("error while binding as %q: %w, likely %w", entry.DN, err, ErrInvalidCredentials)
	}

	return c.mapUser(entry)
}

func (c *Client) Close() {
	c.metrics.decActive()

	status := metricsStatusSuccess
	if c.errored {
		status = metricsStatusError
	}

	c.metrics.incTotal(status)

	if err := c.conn.Close(); err != nil {
		c.logger.ErrorContext(c.ctx, "error while closing LDAP client", "err", err)
	}
}
