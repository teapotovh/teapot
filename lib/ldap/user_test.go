package ldap

import (
	"crypto/ed25519"
	"crypto/rand"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func TestMapUserSSHPublicKeys(t *testing.T) {
	t.Parallel()

	keys := []ssh.PublicKey{}
	raw := []string{}

	for range 2 {
		_, privateKey, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)

		key, err := ssh.NewPublicKey(privateKey.Public())
		require.NoError(t, err)

		keys = append(keys, key)
		raw = append(raw, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))))
	}

	entry := ldap.NewEntry("cn=alice,ou=users,dc=teapot,dc=ovh", map[string][]string{
		"cn":            {"alice"},
		"givenname":     {"Alice"},
		"sn":            {"Doe"},
		"mail":          {"alice@example.com"},
		"recoverymail":  {"alice-recovery@example.com"},
		"homedirectory": {"/home/alice"},
		"uidnumber":     {"1000"},
		"gidnumber":     {"1000"},
		"sshpublickey":  raw,
	})

	client := &Client{logger: slog.New(slog.DiscardHandler)}

	user, err := client.mapUser(entry)
	require.NoError(t, err)
	require.Equal(t, "alice-recovery@example.com", user.RecoveryMail)
	require.Len(t, user.SSHPublicKeys, len(keys))

	for i := range keys {
		assert.Equal(t, keys[i].Marshal(), user.SSHPublicKeys[i].Marshal())
	}
}

func TestNextUID(t *testing.T) {
	t.Parallel()

	users := []User{
		{UID: 2000, GID: 2000},
		{UID: 2002, GID: 2010},
	}

	assert.Equal(t, 2003, nextUID(users))
}

func TestNextUIDEmpty(t *testing.T) {
	t.Parallel()

	assert.Equal(t, minPOSIXID, nextUID(nil))
}

func TestNextGID(t *testing.T) {
	t.Parallel()

	users := []User{
		{UID: 2000, GID: 2000},
		{UID: 2002, GID: 2002},
	}
	groups := []Group{
		{GID: 2001},
		{GID: 2005},
	}

	assert.Equal(t, 2006, nextGID(users, groups))
}

func TestNextGIDEmpty(t *testing.T) {
	t.Parallel()

	assert.Equal(t, minPOSIXID, nextGID(nil, nil))
}
