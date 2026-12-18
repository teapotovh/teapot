package bottintest

import (
	"fmt"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/require"
)

func selfModifyPolicy() string {
	return fmt.Sprintf(`
p, 50, ANONYMOUS, "", bind, "*,%s", "*", allow
p, 50, ANONYMOUS, "", bind, "%s", "*", allow
p, 50, "*", "", modify, SELF, userpassword, allow
p, 30, "*", "", modify, SELF, uid, deny
p, 30, "*", "", modify, SELF, uidnumber, deny
p, 30, "*", "", modify, SELF, gidnumber, deny
p, 30, "*", "", modify, SELF, mail, deny
p, 30, "*", "", modify, SELF, objectclass, deny
p, 30, "*", "", modify, SELF, homedirectory, deny
p, 30, "*", "", modify, SELF, %s, deny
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
