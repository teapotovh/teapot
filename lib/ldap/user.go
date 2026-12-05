package ldap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-ldap/ldap/v3"
	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/crypto/ssh"

	"github.com/teapotovh/teapot/lib/observability"
)

// ErrUserAlreadyExists means the LDAP directory already has a user with this name.
var ErrUserAlreadyExists = errors.New("user already exists")

const minPOSIXID = 2000

// User is an abstracted view over a user entry in LDAP.
type User struct {
	DN            string
	Username      string
	Firstname     string
	Lastname      string
	Mail          string
	RecoveryMail  string
	Home          string
	SSHPublicKeys []ssh.PublicKey
	Groups        []string
	Accesses      []string
	UID           int
	GID           int
	Admin         bool
}

func filterDN(dns []string, suffix string) (result []string) {
	for _, dn := range dns {
		if strings.HasSuffix(dn, suffix) {
			result = append(result, dn)
		}
	}

	return result
}

func nextUID(users []User) int {
	id := minPOSIXID - 1

	for _, user := range users {
		id = max(id, user.UID)
	}

	return id + 1
}

func nextGID(users []User, groups []Group) int {
	id := minPOSIXID - 1

	for _, user := range users {
		id = max(id, user.GID)
	}

	for _, group := range groups {
		id = max(id, group.GID)
	}

	return id + 1
}

func userAttributes(user User) map[string][]string {
	attributes := map[string][]string{
		"givenname":     {user.Firstname},
		"sn":            {user.Lastname},
		"mail":          {user.Mail},
		"recoverymail":  {user.RecoveryMail},
		"homedirectory": {user.Home},
		"uidnumber":     {strconv.Itoa(user.UID)},
		"gidnumber":     {strconv.Itoa(user.GID)},
	}

	if len(user.SSHPublicKeys) > 0 {
		keys := make([]string, 0, len(user.SSHPublicKeys))
		for _, key := range user.SSHPublicKeys {
			keys = append(keys, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
		}

		attributes["sshpublickey"] = keys
	}

	return attributes
}

func (c *Client) mapUser(entry *ldap.Entry) (*User, error) {
	dn := entry.DN
	username := entry.GetAttributeValue("cn")
	firstname := entry.GetAttributeValue("givenname")
	lastname := entry.GetAttributeValue("sn")
	mail := entry.GetAttributeValue("mail")
	recoveryMail := entry.GetAttributeValue("recoverymail")
	rawUID := entry.GetAttributeValue("uidnumber")

	uid, err := strconv.Atoi(rawUID)
	if err != nil {
		return nil, fmt.Errorf("error while parsing uid: %w", err)
	}

	rawGID := entry.GetAttributeValue("gidnumber")

	gid, err := strconv.Atoi(rawGID)
	if err != nil {
		return nil, fmt.Errorf("error while parsing gid: %w", err)
	}

	home := entry.GetAttributeValue("homedirectory")

	sshPublicKeys := []ssh.PublicKey{}

	for _, raw := range entry.GetEqualFoldAttributeValues("sshPublicKey") {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(raw))
		if err != nil {
			c.logger.Warn("error while parsing SSH public key", "username", username, "err", err)

			continue
		}

		sshPublicKeys = append(sshPublicKeys, key)
	}

	memberof := entry.GetAttributeValues("memberof")
	admin := slices.Contains(memberof, c.adminGroupDN)
	groups := filterDN(memberof, c.groupsDN)
	accesses := filterDN(memberof, c.accessesDN)

	return &User{
		DN:            dn,
		Username:      username,
		Firstname:     firstname,
		Lastname:      lastname,
		Mail:          mail,
		RecoveryMail:  recoveryMail,
		UID:           uid,
		GID:           gid,
		Home:          home,
		SSHPublicKeys: sshPublicKeys,

		Groups:   groups,
		Accesses: accesses,
		Admin:    admin,
	}, nil
}

func (c *Client) Users(ctx context.Context) (users []User, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.Users")
	defer func() { observability.SpanEnd(span, err) }()

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	filter, err := c.usersFilter.Render(userFilterTemplateValues{Username: "*"})
	if err != nil {
		return nil, fmt.Errorf("error while rendering user filter template: %w", err)
	}

	entries, err := c.list(ctx, c.usersDN, filter)
	if err != nil {
		return nil, fmt.Errorf("error while listing all users: %w", err)
	}

	for _, entry := range entries {
		user, err := c.mapUser(entry)
		if err != nil {
			username := entry.GetAttributeValue("cn")
			return nil, fmt.Errorf("error while mapping user %q: %w", username, err)
		}

		users = append(users, *user)
	}

	return users, nil
}

func (c *Client) findUser(ctx context.Context, username string) (entry *ldap.Entry, err error) {
	filter, err := c.usersFilter.Render(userFilterTemplateValues{
		Username: username,
	})
	if err != nil {
		return nil, fmt.Errorf("error while rendering user filter template: %w", err)
	}

	return c.find(ctx, c.usersDN, username, filter)
}

func (c *Client) User(ctx context.Context, username string) (user *User, err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.User")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("username", username))

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	entry, err := c.findUser(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("error while looking up user: %w", err)
	}

	return c.mapUser(entry)
}

// UpdateUser replaces the editable attributes of a user in LDAP.
func (c *Client) UpdateUser(ctx context.Context, user *User) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.UpdateUser")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("username", user.Username))

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	entry, err := c.findUser(ctx, user.Username)
	if err != nil {
		return fmt.Errorf("error while looking up user: %w", err)
	}

	modifyRequest := ldap.NewModifyRequest(entry.DN, nil)

	attributes := userAttributes(*user)
	for name, values := range attributes {
		modifyRequest.Replace(name, values)
	}

	if _, ok := attributes["sshpublickey"]; !ok {
		if len(entry.GetEqualFoldAttributeValues("sshPublicKey")) > 0 {
			modifyRequest.Delete("sshpublickey", nil)
		}
	}

	if err := modify(ctx, c.metrics, c.conn, modifyRequest); err != nil {
		return fmt.Errorf("error while modifying user: %w", err)
	}

	return nil
}

// CreateUser adds a new user entry to LDAP.
func (c *Client) CreateUser(ctx context.Context, user User) (err error) {
	ctx, span := observability.TracerFromContext(ctx).Start(ctx, "Client.CreateUser")
	defer func() { observability.SpanEnd(span, err) }()

	span.SetAttributes(attribute.String("username", user.Username))

	defer func() {
		if err != nil {
			c.errored = true
		}
	}()

	dn := fmt.Sprintf("cn=%s,%s", user.Username, c.usersDN)

	addRequest := ldap.NewAddRequest(dn, nil)
	addRequest.Attribute("objectClass", []string{
		"top", "person", "organizationalPerson", "inetOrgPerson", "posixAccount",
	})
	addRequest.Attribute("cn", []string{user.Username})
	addRequest.Attribute("uid", []string{user.Username})

	for name, values := range userAttributes(user) {
		if len(values) == 1 && values[0] == "" {
			continue
		}

		addRequest.Attribute(name, values)
	}

	if err := add(ctx, c.metrics, c.conn, addRequest); err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultEntryAlreadyExists) {
			return fmt.Errorf("%w: %q", ErrUserAlreadyExists, user.Username)
		}

		return fmt.Errorf("error while adding user: %w", err)
	}

	return nil
}

// NextUID returns the next free POSIX UID for a new user.
func (c *Client) NextUID(ctx context.Context) (int, error) {
	users, err := c.Users(ctx)
	if err != nil {
		return 0, fmt.Errorf("error while listing users: %w", err)
	}

	return nextUID(users), nil
}

// NextGID returns the next free POSIX GID for a new user or group.
func (c *Client) NextGID(ctx context.Context) (int, error) {
	users, err := c.Users(ctx)
	if err != nil {
		return 0, fmt.Errorf("error while listing users: %w", err)
	}

	groups, err := c.Groups(ctx)
	if err != nil {
		return 0, fmt.Errorf("error while listing groups: %w", err)
	}

	return nextGID(users, groups), nil
}
