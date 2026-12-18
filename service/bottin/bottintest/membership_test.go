package bottintest

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMembership asserts group membership as defined by RFC 4511 section 4.6
// and RFC 4519 section 3.5. The group member list is the source of truth, and
// the memberOf attribute is its reverse.
//
//nolint:paralleltest
func TestMembership(t *testing.T) {
	t.Parallel()

	server := newTestServer(t)
	conn := server.dialRoot(t)

	t.Run("add group with members", func(t *testing.T) {
		first := addUser(t, conn, "member-add-first")
		second := addUser(t, conn, "member-add-second")
		group := addGroup(t, conn, "group-add", first, second)

		assertMembers(t, conn, group, first, second)
		assertMemberOf(t, conn, first, group)
		assertMemberOf(t, conn, second, group)
	})

	t.Run("add existing member", func(t *testing.T) {
		member := addUser(t, conn, "member-add-existing")
		group := addGroup(t, conn, "group-add-existing", member)

		request := ldap.NewModifyRequest(group, nil)
		request.Add(attrMember, []string{strings.ToUpper(member)})
		require.NoError(t, conn.Modify(request))

		assertMembers(t, conn, group, member)
		assertMemberOf(t, conn, member, group)
	})

	t.Run("add member", func(t *testing.T) {
		first := addUser(t, conn, "member-add-first-new")
		second := addUser(t, conn, "member-add-second-new")
		group := addGroup(t, conn, "group-add-new", first)

		request := ldap.NewModifyRequest(group, nil)
		request.Add(attrMember, []string{second})
		require.NoError(t, conn.Modify(request))

		assertMembers(t, conn, group, first, second)
		assertMemberOf(t, conn, second, group)
	})

	t.Run("delete member", func(t *testing.T) {
		first := addUser(t, conn, "member-delete-first")
		second := addUser(t, conn, "member-delete-second")
		group := addGroup(t, conn, "group-delete", first, second)

		request := ldap.NewModifyRequest(group, nil)
		request.Delete(attrMember, []string{strings.ToUpper(first)})
		require.NoError(t, conn.Modify(request))

		assertMembers(t, conn, group, second)
		assertMemberOf(t, conn, first)
		assertMemberOf(t, conn, second, group)
	})

	t.Run("delete all members", func(t *testing.T) {
		first := addUser(t, conn, "member-delete-all-first")
		second := addUser(t, conn, "member-delete-all-second")
		group := addGroup(t, conn, "group-delete-all", first, second)

		request := ldap.NewModifyRequest(group, nil)
		request.Delete(attrMember, nil)
		require.NoError(t, conn.Modify(request))

		assertMembers(t, conn, group)
		assertMemberOf(t, conn, first)
		assertMemberOf(t, conn, second)
	})

	t.Run("replace member", func(t *testing.T) {
		first := addUser(t, conn, "member-replace-first")
		second := addUser(t, conn, "member-replace-second")
		third := addUser(t, conn, "member-replace-third")
		group := addGroup(t, conn, "group-replace", first, second)

		request := ldap.NewModifyRequest(group, nil)
		request.Replace(attrMember, []string{second, third})
		require.NoError(t, conn.Modify(request))

		assertMembers(t, conn, group, second, third)
		assertMemberOf(t, conn, first)
		assertMemberOf(t, conn, second, group)
		assertMemberOf(t, conn, third, group)
	})

	t.Run("delete member entry", func(t *testing.T) {
		first := addUser(t, conn, "member-entry-delete-first")
		second := addUser(t, conn, "member-entry-delete-second")
		group := addGroup(t, conn, "group-entry-delete", first, second)

		require.NoError(t, conn.Del(ldap.NewDelRequest(first, nil)))

		assertMembers(t, conn, group, second)
		assertMemberOf(t, conn, second, group)
	})

	t.Run("delete group entry", func(t *testing.T) {
		first := addUser(t, conn, "group-entry-delete-first")
		group := addGroup(t, conn, "group-delete-entry", first)

		require.NoError(t, conn.Del(ldap.NewDelRequest(group, nil)))

		assertMemberOf(t, conn, first)
	})

	t.Run("nested group", func(t *testing.T) {
		member := addUser(t, conn, "member-nested")
		child := addGroup(t, conn, "group-nested-child", member)
		parent := addGroup(t, conn, "group-nested-parent", child)

		assertMemberOf(t, conn, member, child)
		assertMemberOf(t, conn, child, parent)

		require.NoError(t, conn.Del(ldap.NewDelRequest(child, nil)))

		assertMembers(t, conn, parent)
		assertMemberOf(t, conn, member)
	})

	t.Run("rename member and group", func(t *testing.T) {
		member := addUser(t, conn, "member-rename")
		group := addGroup(t, conn, "group-rename", member)
		renamedGroup := "cn=group-rename-new," + groupsDN
		renamedMember := "uid=member-rename-new," + peopleDN

		require.NoError(t, conn.ModifyDN(ldap.NewModifyDNRequest(group, "cn=group-rename-new", true, "")))
		assertMemberOf(t, conn, member, renamedGroup)

		require.NoError(t, conn.ModifyDN(ldap.NewModifyDNRequest(member, "uid=member-rename-new", true, "")))
		assertMembers(t, conn, renamedGroup, renamedMember)
		assertMemberOf(t, conn, renamedMember, renamedGroup)
	})

	t.Run("move member entry", func(t *testing.T) {
		member := addUser(t, conn, "member-move")
		group := addGroup(t, conn, "group-move", member)
		movedMember := "uid=member-move," + baseDN

		require.NoError(t, conn.ModifyDN(ldap.NewModifyDNRequest(member, "uid=member-move", true, baseDN)))

		assertMembers(t, conn, group, movedMember)
		assertMemberOf(t, conn, movedMember, group)
	})
}

func addUser(t *testing.T, conn *ldap.Conn, uid string) string {
	t.Helper()

	dn := "uid=" + uid + "," + peopleDN
	require.NoError(t, conn.Add(newUserAddRequest(dn, uid, uid)))

	return dn
}

func addGroup(t *testing.T, conn *ldap.Conn, cn string, members ...string) string {
	t.Helper()

	dn := "cn=" + cn + "," + groupsDN
	require.NoError(t, conn.Add(groupAddRequest(dn, cn, members...)))

	return dn
}

func assertMembers(t *testing.T, conn *ldap.Conn, groupDN string, want ...string) {
	t.Helper()

	result := search(t, conn, groupDN, ldap.ScopeBaseObject, "(objectClass=*)", []string{attrMember})
	require.Len(t, result.Entries, 1)

	got := result.Entries[0].GetEqualFoldAttributeValues(attrMember)
	assert.Equal(t, normalizeDNValues(want), normalizeDNValues(got))
}

func assertMemberOf(t *testing.T, conn *ldap.Conn, entryDN string, want ...string) {
	t.Helper()

	result := search(t, conn, entryDN, ldap.ScopeBaseObject, "(objectClass=*)", []string{"memberOf"})
	require.Len(t, result.Entries, 1)

	got := result.Entries[0].GetEqualFoldAttributeValues("memberOf")
	assert.Equal(t, normalizeDNValues(want), normalizeDNValues(got))
}

func normalizeDNValues(values []string) []string {
	normalized := make([]string, 0, len(values))

	for _, value := range values {
		normalized = append(normalized, strings.ToLower(strings.TrimSpace(value)))
	}

	slices.Sort(normalized)

	return normalized
}
