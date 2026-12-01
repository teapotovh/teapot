package ldap

import (
	"context"
	"fmt"

	"github.com/go-ldap/ldap/v3"
	"go.opentelemetry.io/otel/attribute"

	"github.com/teapotovh/teapot/lib/observability"
)

// Access is an abstracted view over an access entry in LDAP.
type Access struct {
	// DN is the distinguished name of the entry.
	DN string
	// Accessname is the name of the access.
	Accessname string
}

func (c *Client) findAccess(ctx context.Context, accessname string) (entry *ldap.Entry, err error) {
	filter, err := c.accessesFilter.Render(accessFilterTemplateValues{
		Accessname: accessname,
	})
	if err != nil {
		return nil, fmt.Errorf("error while rendering access filter template: %w", err)
	}

	return c.find(ctx, c.accessesDN, accessname, filter)
}

func (c *Client) mapAccess(entry *ldap.Entry) *Access {
	return &Access{
		DN:         entry.DN,
		Accessname: entry.GetAttributeValue("cn"),
	}
}

func (c *Client) Accesses(ctx context.Context) (accesses []*Access, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.Accesses")
	defer func() { observability.SpanEnd(span, err) }()

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	filter, err := c.accessesFilter.Render(accessFilterTemplateValues{Accessname: "*"})
	if err != nil {
		return nil, fmt.Errorf("error while rendering access filter template: %w", err)
	}

	entries, err := c.list(ctx, c.accessesDN, filter)
	if err != nil {
		return nil, fmt.Errorf("error while listing all accesses: %w", err)
	}

	for _, entry := range entries {
		accesses = append(accesses, c.mapAccess(entry))
	}

	return accesses, nil
}

// AddUserToAccess grants a user access to a software.
func (c *Client) AddUserToAccess(ctx context.Context, username, accessname string) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.AddUserToAccess")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(
		attribute.String("username", username),
		attribute.String("accessname", accessname),
	)

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	user, err := c.findUser(ctx, username)
	if err != nil {
		return fmt.Errorf("error while looking up user: %w", err)
	}

	access, err := c.findAccess(ctx, accessname)
	if err != nil {
		return fmt.Errorf("error while looking up access: %w", err)
	}

	modifyRequest := ldap.NewModifyRequest(access.DN, nil)
	modifyRequest.Add("member", []string{user.DN})

	if err := modify(ctx, c.metrics, c.conn, modifyRequest); err != nil {
		return fmt.Errorf("error while adding user %q to access %q: %w", username, accessname, err)
	}

	return nil
}

// RemoveUserFromAccess removes a user from an access.
func (c *Client) RemoveUserFromAccess(ctx context.Context, username, accessname string) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.RemoveUserFromAccess")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(
		attribute.String("username", username),
		attribute.String("accessname", accessname),
	)

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	user, err := c.findUser(ctx, username)
	if err != nil {
		return fmt.Errorf("error while looking up user: %w", err)
	}

	access, err := c.findAccess(ctx, accessname)
	if err != nil {
		return fmt.Errorf("error while looking up access: %w", err)
	}

	modifyRequest := ldap.NewModifyRequest(access.DN, nil)
	modifyRequest.Delete("member", []string{user.DN})

	if err := modify(ctx, c.metrics, c.conn, modifyRequest); err != nil {
		return fmt.Errorf("error while removing user %q from access %q: %w", username, accessname, err)
	}

	return nil
}
