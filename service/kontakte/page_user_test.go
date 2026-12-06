package kontakte

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	g "maragu.dev/gomponents"

	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/ui"
)

type testContext struct{}

// Class implements ui.Context.
func (testContext) Class(_ ...*ui.Style) g.Node {
	return nil
}

func TestParseSSHPublicKeys(t *testing.T) {
	t.Parallel()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	publicKey, err := ssh.NewPublicKey(privateKey.Public())
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}

	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(publicKey)))

	keys, err := parseSSHPublicKeys([]string{key + " alice@one", key + " alice@two"})
	if err != nil {
		t.Fatalf("parseSSHPublicKeys: %v", err)
	}

	if len(keys) != 1 {
		t.Fatalf("parseSSHPublicKeys returned %d keys, want 1", len(keys))
	}

	if string(keys[0].Marshal()) != string(publicKey.Marshal()) {
		t.Errorf("parsed key does not match the input key")
	}
}

func TestParseSSHPublicKeysInvalid(t *testing.T) {
	t.Parallel()

	_, err := parseSSHPublicKeys([]string{"not a key"})
	if !errors.Is(err, ErrInvalidSSHPublicKey) {
		t.Fatalf("parseSSHPublicKeys error = %v, want %v", err, ErrInvalidSSHPublicKey)
	}
}

func TestUserMembershipForm(t *testing.T) {
	t.Parallel()

	component := user{
		user: &ldap.User{
			Username: "alice",
			GID:      2000,
			Groups: []string{
				"cn=users,ou=groups,dc=teapot,dc=ovh",
				"cn=developers,ou=groups,dc=teapot,dc=ovh",
			},
			Accesses: []string{"cn=mail,ou=accesses,dc=teapot,dc=ovh"},
		},
		groups: []ldap.Group{
			{Groupname: "users", GID: 2000},
			{Groupname: "developers", GID: 2001},
		},
		accesses: []ldap.Access{
			{Accessname: "mail"},
		},
		admin: true,
	}

	var buf bytes.Buffer

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	html := buf.String()

	for _, value := range []string{
		`id="user-view"`,
		`id="user-notice"`,
		`hx-target="#user-view"`,
		`hx-swap="outerHTML"`,
		`hx-post="/users/alice"`,
		`hx-post="/users/alice/groups"`,
		`hx-post="/users/alice/accesses"`,
		`hx-post="/users/alice/groups/remove"`,
		`hx-post="/users/alice/accesses/remove"`,
		`value="developers"`,
		`value="mail"`,
		`name="group" value="users"`,
		`name="group" value="developers"`,
		`name="access" value="mail"`,
		`>Remove<`,
	} {
		if !strings.Contains(html, value) {
			t.Errorf("membership forms do not contain %s", value)
		}
	}

	primary := strings.Index(html, `name="group" value="users"`)
	if primary < 0 {
		t.Fatal("primary group removal form not found")
	}

	primaryEnd := strings.Index(html[primary:], "</form>")
	if primaryEnd < 0 {
		t.Fatal("primary group removal form is not terminated")
	}

	if !strings.Contains(html[primary:primary+primaryEnd], "disabled") {
		t.Error("primary group removal button is not disabled")
	}

	secondary := strings.Index(html, `name="group" value="developers"`)
	if secondary < 0 {
		t.Fatal("secondary group removal form not found")
	}

	secondaryEnd := strings.Index(html[secondary:], "</form>")
	if secondaryEnd < 0 {
		t.Fatal("secondary group removal form is not terminated")
	}

	if strings.Contains(html[secondary:secondary+secondaryEnd], "disabled") {
		t.Error("secondary group removal button is disabled")
	}

	component.admin = false

	buf.Reset()

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if strings.Contains(buf.String(), "Add group") ||
		strings.Contains(buf.String(), "Add access") ||
		strings.Contains(buf.String(), "Remove") {
		t.Error("non-admin user can see the membership forms")
	}
}

func TestUserMembershipFormExcludesMemberships(t *testing.T) {
	t.Parallel()

	component := user{
		user: &ldap.User{
			Username: "alice",
			Groups:   []string{"cn=developers,ou=groups,dc=teapot,dc=ovh"},
			Accesses: []string{"cn=mail,ou=accesses,dc=teapot,dc=ovh"},
		},
		groups: []ldap.Group{
			{DN: "cn=developers,ou=groups,dc=teapot,dc=ovh", Groupname: "developers"},
			{DN: "cn=operators,ou=groups,dc=teapot,dc=ovh", Groupname: "operators"},
		},
		accesses: []ldap.Access{
			{DN: "cn=mail,ou=accesses,dc=teapot,dc=ovh", Accessname: "mail"},
			{DN: "cn=vpn,ou=accesses,dc=teapot,dc=ovh", Accessname: "vpn"},
		},
		admin: true,
	}

	var buf bytes.Buffer

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	html := buf.String()

	for _, value := range []string{`<option value="operators"`, `<option value="vpn"`} {
		if !strings.Contains(html, value) {
			t.Errorf("membership forms do not contain %s", value)
		}
	}

	for _, value := range []string{`<option value="developers"`, `<option value="mail"`} {
		if strings.Contains(html, value) {
			t.Errorf("membership forms contain existing membership %s", value)
		}
	}
}

func TestUserNotice(t *testing.T) {
	t.Parallel()

	component := user{
		user:   &ldap.User{Username: "alice", Firstname: "Alicia"},
		notice: "The user has been updated successfully.",
	}

	var buf bytes.Buffer

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	html := buf.String()

	for _, value := range []string{
		`id="user-notice"`,
		"The user has been updated successfully.",
		`>Dismiss<`,
		`value="Alicia"`,
	} {
		if !strings.Contains(html, value) {
			t.Errorf("user view does not contain %s", value)
		}
	}

	update := strings.Index(html, ">Update<")

	notice := strings.Index(html, "The user has been updated successfully.")
	if update < 0 || notice < update {
		t.Error("the notice is not below the update button")
	}
}

func TestUserError(t *testing.T) {
	t.Parallel()

	component := userError{err: ErrInvalidSSHPublicKey}

	var buf bytes.Buffer

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	html := buf.String()

	for _, value := range []string{
		"Error: invalid SSH public key",
	} {
		if !strings.Contains(html, value) {
			t.Errorf("user error does not contain %s", value)
		}
	}
}

func TestUserMailInput(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		admin    bool
		disabled bool
	}{
		{name: "admin", admin: true, disabled: false},
		{name: "not admin", admin: false, disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			component := user{
				user:  &ldap.User{Username: "alice", Mail: "alice@example.com"},
				admin: tc.admin,
			}

			var buf bytes.Buffer

			if err := component.Render(testContext{}).Render(&buf); err != nil {
				t.Fatalf("Render: %v", err)
			}

			html := buf.String()

			start := strings.Index(html, `id="mail"`)
			if start < 0 {
				t.Fatal("mail input not found")
			}

			end := strings.Index(html[start:], ">")
			if end < 0 {
				t.Fatal("mail input is not terminated")
			}

			input := html[start : start+end]

			if got := strings.Contains(input, "disabled"); got != tc.disabled {
				t.Errorf("mail input disabled = %t, want %t", got, tc.disabled)
			}
		})
	}
}
