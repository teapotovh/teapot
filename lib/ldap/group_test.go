package ldap

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/ldapsrv"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/service/bottin"
	"github.com/teapotovh/teapot/service/bottin/store"
)

const (
	testBaseDN     = "dc=teapot,dc=test"
	testUsersDN    = "ou=users," + testBaseDN
	testGroupsDN   = "ou=groups," + testBaseDN
	testAdminGroup = "cn=admin," + testGroupsDN
	testUserDN     = "cn=alice," + testUsersDN
	testUserGroup  = "cn=users," + testGroupsDN
	testAccessesDN = "ou=accesses," + testBaseDN
	testAccess     = "cn=mail," + testAccessesDN
	testRootPasswd = "root-secret"
)

type testStep struct {
	ctx    context.Context
	notify func()
}

// Context implements run.Step.
func (s testStep) Context() context.Context { return s.ctx }

// Notify implements run.Step.
func (s testStep) Notify() { s.notify() }

// Add implements run.Step.
func (testStep) Add(string, run.Runnable) {}

// Wait implements run.Step.
func (testStep) Wait() {}

func testEntry(t *testing.T, rawDN string, attributes map[string][]string) store.Entry {
	t.Helper()

	dn, err := store.ParseDN(rawDN)
	require.NoError(t, err)

	values := store.Attributes{}
	for key, value := range attributes {
		values[store.NewAttributeKey(key)] = store.AttributeValue(value)
	}

	return store.NewEntry(dn, values)
}

func newTestLDAPClient(t *testing.T) *Client {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)

	server, err := bottin.NewBottin(bottin.BottinConfig{
		Store:  store.StoreConfig{Type: "mem"},
		BaseDN: testBaseDN,
		Passwd: testRootPasswd,
		ACL:    []string{"*::bind read add modify delete compare:*:*"},
	}, logger)
	require.NoError(t, err)
	require.NoError(t, server.Run(testStep{ctx: context.Background(), notify: func() {}}))

	entries := []store.Entry{
		testEntry(t, testUsersDN, map[string][]string{
			"objectclass": {"top", "organizationalUnit"},
		}),
		testEntry(t, testGroupsDN, map[string][]string{
			"objectclass": {"top", "organizationalUnit"},
		}),
		testEntry(t, testAccessesDN, map[string][]string{
			"objectclass": {"top", "organizationalUnit"},
		}),
		testEntry(t, testUserDN, map[string][]string{
			"objectclass": {"top", "person", "organizationalPerson", "inetOrgPerson"},
			"cn":          {"alice"},
			"sn":          {"Anderson"},
			"uidnumber":   {"2000"},
			"gidnumber":   {"2000"},
			"memberof":    {testUserGroup, testAdminGroup, testAccess},
		}),
		testEntry(t, testUserGroup, map[string][]string{
			"objectclass": {"top", "posixGroup"},
			"cn":          {"users"},
			"gidnumber":   {"2000"},
			"member":      {testUserDN},
		}),
		testEntry(t, testAdminGroup, map[string][]string{
			"cn":     {"admin"},
			"member": {testUserDN},
		}),
		testEntry(t, testAccess, map[string][]string{
			"objectclass": {"top", "groupOfNames"},
			"cn":          {"mail"},
			"member":      {testUserDN},
		}),
	}

	ctx := context.Background()

	tx, err := server.Store().Begin(ctx)
	require.NoError(t, err)

	for _, entry := range entries {
		require.NoError(t, tx.Store(ctx, entry))
	}

	require.NoError(t, tx.Commit(ctx))

	ldapServer, err := ldapsrv.NewServer[bottin.State](ldapsrv.LDAPSrvConfig{
		Address:       "127.0.0.1:0",
		ShutdownDelay: time.Second,
	}, logger)
	require.NoError(t, err)

	ldapServer.Register(server)

	ctx, cancel := context.WithCancel(context.Background())

	ready := make(chan struct{})
	done := make(chan error, 1)

	var readyOnce sync.Once

	go func() {
		done <- ldapServer.Run(testStep{ctx: ctx, notify: func() {
			readyOnce.Do(func() {
				close(ready)
			})
		}})
	}()

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Logf("ldap server stopped with an error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("ldap server did not shut down within two seconds")
		}
	})

	select {
	case <-ready:
	case err := <-done:
		require.NoError(t, err, "ldap server stopped before becoming ready")
	case <-time.After(5 * time.Second):
		t.Fatal("ldap server did not become ready within five seconds")
	}

	factory, err := NewFactory(LDAPConfig{
		URL:            "ldap://" + ldapServer.Addr().String(),
		Timeout:        time.Second,
		MaxConnections: 1,
		Workers:        1,
		RootDN:         testBaseDN,
		RootPasswd:     testRootPasswd,
		UsersDN:        testUsersDN,
		UsersFilter:    "(&(objectClass=inetOrgPerson)(cn={{ .Username }}))",
		GroupsDN:       testGroupsDN,
		GroupsFilter:   "(&(|(objectClass=posixGroup)(objectClass=groupOfNames)(!(objectClass=*)))(cn={{ .Groupname }}))",
		AdminGroupDN:   testAdminGroup,
		AccessesDN:     testAccessesDN,
		AccessesFilter: "(&(objectClass=groupOfNames)(cn={{ .Accessname }}))",
	}, logger)
	require.NoError(t, err)

	poolCtx, stopPool := context.WithCancel(context.Background())

	poolDone := make(chan error, 1)
	go func() {
		poolDone <- factory.Run(testStep{ctx: poolCtx, notify: func() {}})
	}()

	t.Cleanup(func() {
		stopPool()

		select {
		case err := <-poolDone:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Logf("ldap pool stopped with an error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("ldap pool did not stop within two seconds")
		}
	})

	client, err := factory.NewClient(context.Background())
	require.NoError(t, err)

	t.Cleanup(client.Close)

	return client
}

func TestRemoveUserFromGroupWithDifferentObjectClass(t *testing.T) {
	t.Parallel()

	client := newTestLDAPClient(t)
	ctx := context.Background()

	group, err := client.Group(ctx, "admin")
	require.NoError(t, err)
	require.Equal(t, 0, group.GID)

	require.NoError(t, client.RemoveUserFromGroup(ctx, "alice", "admin"))

	user, err := client.User(ctx, "alice")
	require.NoError(t, err)
	require.NotContains(t, user.Groups, testAdminGroup)
	require.Contains(t, user.Groups, testUserGroup)
}

func TestGroupsIncludeNonPOSIXGroups(t *testing.T) {
	t.Parallel()

	client := newTestLDAPClient(t)
	ctx := context.Background()

	groups, err := client.Groups(ctx)
	require.NoError(t, err)

	groupnames := make([]string, 0, len(groups))
	for _, group := range groups {
		groupnames = append(groupnames, group.Groupname)
	}

	require.Contains(t, groupnames, "users")
	require.Contains(t, groupnames, "admin")
	require.NotContains(t, groupnames, "mail")

	accesses, err := client.Accesses(ctx)
	require.NoError(t, err)
	require.Len(t, accesses, 1)
	require.Equal(t, "mail", accesses[0].Accessname)
}

func TestRemoveUserFromPrimaryGroup(t *testing.T) {
	t.Parallel()

	client := newTestLDAPClient(t)
	ctx := context.Background()

	err := client.RemoveUserFromGroup(ctx, "alice", "users")
	require.ErrorIs(t, err, ErrRemovePrimaryGroup)
}

func TestRemoveUserFromUnknownGroup(t *testing.T) {
	t.Parallel()

	client := newTestLDAPClient(t)
	ctx := context.Background()

	err := client.RemoveUserFromGroup(ctx, "alice", "unknown")
	require.ErrorIs(t, err, ErrEntityNotFound)
}
