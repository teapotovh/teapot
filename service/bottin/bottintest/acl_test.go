package bottintest

import (
	"fmt"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/require"
)

func selfModifyPolicy() string {
	return fmt.Sprintf(`
p, 50, anonymous, "", bind, "*,%s", "*", allow
p, 50, anonymous, "", bind, "%s", "*", allow
p, 50, "*", "", modify, self, userpassword, allow
p, 30, "*", "", modify, self, uid, deny
p, 30, "*", "", modify, self, uidnumber, deny
p, 30, "*", "", modify, self, gidnumber, deny
p, 30, "*", "", modify, self, mail, deny
p, 30, "*", "", modify, self, objectclass, deny
p, 30, "*", "", modify, self, homedirectory, deny
p, 30, "*", "", modify, self, %s, deny
`, peopleDN, baseDN, attrMember)
}

func TestSelfModifyProtectedAttributesDenied(t *testing.T) {
	t.Parallel()

	server := newTestServerWithPolicy(t, selfModifyPolicy())

	for _, attr := range []string{
		"uid",
		"uidnumber",
		"gidnumber",
		"mail",
		"objectclass",
		"homedirectory",
		attrMember,
	} {
		t.Run(attr, func(t *testing.T) {
			t.Parallel()

			conn := server.dialAlice(t)

			request := ldap.NewModifyRequest(aliceDN, nil)
			request.Replace(attr, []string{"changed"})

			requireLDAPError(t, conn.Modify(request), ldap.LDAPResultInsufficientAccessRights)
		})
	}

	t.Run("no changes", func(t *testing.T) {
		t.Parallel()

		conn := server.dialAlice(t)
		requireLDAPError(
			t,
			conn.Modify(ldap.NewModifyRequest(bobDN, nil)),
			ldap.LDAPResultInsufficientAccessRights,
		)
	})
}

func TestSelfModifyPasswordAllowed(t *testing.T) {
	t.Parallel()

	const newPassword = "alice-new-self-secret"

	server := newTestServerWithPolicy(t, selfModifyPolicy())

	conn := server.dialAlice(t)
	_, err := conn.PasswordModify(ldap.NewPasswordModifyRequest("", "", newPassword))
	require.NoError(t, err)

	verify := server.dial(t)
	require.NoError(t, verify.Bind(aliceDN, newPassword))
}

func TestGroupPolicy(t *testing.T) {
	t.Parallel()

	policy := fmt.Sprintf(`
p, 50, anonymous, "", bind, "*,%s", "*", allow
p, 50, "*", %q, modify, "*", "*", allow
`, peopleDN, "cn=admins,"+groupsDN)

	server := newTestServerWithPolicy(t, policy)

	conn := server.dialAlice(t)
	request := ldap.NewModifyRequest(bobDN, nil)
	request.Replace("mail", []string{"bob-new@example.com"})

	require.NoError(t, conn.Modify(request))
}
