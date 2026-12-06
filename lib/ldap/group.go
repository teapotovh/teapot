package ldap

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/go-ldap/ldap/v3"
	"go.opentelemetry.io/otel/attribute"

	"github.com/teapotovh/teapot/lib/observability"
)

var (
	// ErrGroupAlreadyExists means the LDAP directory already has a group with this name.
	ErrGroupAlreadyExists = errors.New("group already exists")
	// ErrRemovePrimaryGroup means a user cannot be removed from their primary group.
	ErrRemovePrimaryGroup = errors.New("cannot remove a user from their primary group")
)

// Group is an abstracted view over a group entry in LDAP.
type Group struct {
	DN        string
	Groupname string
	GID       int
	Memebers  []string
}

func (c *Client) findGroup(ctx context.Context, groupname string) (entry *ldap.Entry, err error) {
	filter, err := c.groupsFilter.Render(groupFilterTemplateValues{
		Groupname: groupname,
	})
	if err != nil {
		return nil, fmt.Errorf("error while rendering group filter template: %w", err)
	}

	return c.find(ctx, c.groupsDN, groupname, filter)
}

func (c *Client) mapGroup(entry *ldap.Entry) (*Group, error) {
	dn := entry.DN
	groupname := entry.GetAttributeValue("cn")
	rawUID := entry.GetAttributeValue("gidnumber")

	gid := 0

	if rawUID != "" {
		var err error

		gid, err = strconv.Atoi(rawUID)
		if err != nil {
			return nil, fmt.Errorf("error while parsing gid: %w", err)
		}
	}

	rawMemebers := entry.GetAttributeValues("member")
	members := filterDN(rawMemebers, c.usersDN)

	return &Group{
		DN:        dn,
		Groupname: groupname,
		GID:       gid,
		Memebers:  members,
	}, nil
}

func (c *Client) Group(ctx context.Context, groupname string) (group *Group, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.Group")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("groupname", groupname))

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	entry, err := c.findGroup(ctx, groupname)
	if err != nil {
		return nil, fmt.Errorf("error while looking up group: %w", err)
	}

	return c.mapGroup(entry)
}

func (c *Client) Groups(ctx context.Context) (groups []Group, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.Groups")
	defer func() { observability.SpanEnd(span, err) }()

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	filter, err := c.groupsFilter.Render(groupFilterTemplateValues{Groupname: "*"})
	if err != nil {
		return nil, fmt.Errorf("error while rendering group filter template: %w", err)
	}

	entries, err := c.list(ctx, c.groupsDN, filter)
	if err != nil {
		return nil, fmt.Errorf("error while listing all groups: %w", err)
	}

	for _, entry := range entries {
		group, err := c.mapGroup(entry)
		if err != nil {
			groupname := entry.GetAttributeValue("cn")
			return nil, fmt.Errorf("error while mapping group %q: %w", groupname, err)
		}

		groups = append(groups, *group)
	}

	return groups, nil
}

// CreateGroup adds a new group entry to LDAP.
func (c *Client) CreateGroup(ctx context.Context, group *Group) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.CreateGroup")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("groupname", group.Groupname))

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	dn := fmt.Sprintf("cn=%s,%s", group.Groupname, c.groupsDN)

	addRequest := ldap.NewAddRequest(dn, nil)
	addRequest.Attribute("objectClass", []string{"top", "posixGroup"})
	addRequest.Attribute("cn", []string{group.Groupname})
	addRequest.Attribute("gidNumber", []string{strconv.Itoa(group.GID)})

	if err := add(ctx, c.metrics, c.conn, addRequest); err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultEntryAlreadyExists) {
			return fmt.Errorf("%w: %q", ErrGroupAlreadyExists, group.Groupname)
		}

		return fmt.Errorf("error while adding group: %w", err)
	}

	return nil
}

// AddUserToGroup adds a user to a group.
func (c *Client) AddUserToGroup(ctx context.Context, username, groupname string) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.AddUserToGroup")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(
		attribute.String("username", username),
		attribute.String("groupname", groupname),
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

	group, err := c.findGroup(ctx, groupname)
	if err != nil {
		return fmt.Errorf("error while looking up group: %w", err)
	}

	modifyRequest := ldap.NewModifyRequest(group.DN, nil)
	modifyRequest.Add("member", []string{user.DN})

	if err := modify(ctx, c.metrics, c.conn, modifyRequest); err != nil {
		return fmt.Errorf("error while adding user %q to group %q: %w", username, groupname, err)
	}

	return nil
}

// RemoveUserFromGroup removes a user from a group.
func (c *Client) RemoveUserFromGroup(ctx context.Context, username, groupname string) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.RemoveUserFromGroup")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(
		attribute.String("username", username),
		attribute.String("groupname", groupname),
	)

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	user, err := c.User(ctx, username)
	if err != nil {
		return fmt.Errorf("error while looking up user: %w", err)
	}

	group, err := c.Group(ctx, groupname)
	if err != nil {
		return fmt.Errorf("error while looking up group: %w", err)
	}

	if user.GID == group.GID {
		return fmt.Errorf("user %q is in primary group %q: %w", username, groupname, ErrRemovePrimaryGroup)
	}

	modifyRequest := ldap.NewModifyRequest(group.DN, nil)
	modifyRequest.Delete("member", []string{user.DN})

	if err := modify(ctx, c.metrics, c.conn, modifyRequest); err != nil {
		return fmt.Errorf("error while removing user %q from group %q: %w", username, groupname, err)
	}

	return nil
}
