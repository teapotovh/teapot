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
		"homedirectory": {"/home/alice"},
		"uidnumber":     {"1000"},
		"gidnumber":     {"1000"},
		"sshpublickey":  raw,
	})

	client := &Client{logger: slog.New(slog.DiscardHandler)}

	user, err := client.mapUser(entry)
	require.NoError(t, err)
	require.Len(t, user.SSHPublicKeys, len(keys))

	for i := range keys {
		assert.Equal(t, keys[i].Marshal(), user.SSHPublicKeys[i].Marshal())
	}
}
