package kontakte

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/teapotovh/teapot/lib/ldap"
)

func TestFilterUsers(t *testing.T) {
	t.Parallel()

	users := []ldap.User{
		{
			Username: "anna",
			Groups:   []string{"cn=developers,ou=groups,dc=teapot,dc=ovh"},
			Accesses: []string{"cn=mail,ou=accesses,dc=teapot,dc=ovh"},
		},
		{
			Username: "bob",
			Groups:   []string{"cn=operators,ou=groups,dc=teapot,dc=ovh"},
			Accesses: []string{"cn=mail,ou=accesses,dc=teapot,dc=ovh"},
		},
		{
			Username: "carol",
			Groups:   []string{"cn=developers,ou=groups,dc=teapot,dc=ovh"},
			Accesses: []string{"cn=vpn,ou=accesses,dc=teapot,dc=ovh"},
		},
	}

	tests := []struct {
		name   string
		group  string
		access string
		want   []string
	}{
		{name: "no filter", want: []string{"anna", "bob", "carol"}},
		{name: "group filter", group: "developers", want: []string{"anna", "carol"}},
		{name: "access filter", access: "mail", want: []string{"anna", "bob"}},
		{name: "group and access filter", group: "developers", access: "vpn", want: []string{"carol"}},
		{name: "no match", group: "operators", access: "vpn", want: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			filtered := filterUsers(users, test.group, test.access)

			got := make([]string, 0, len(filtered))
			for _, user := range filtered {
				got = append(got, user.Username)
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("filterUsers returned %v, want %v", got, test.want)
			}
		})
	}
}

func TestUsersFilterForm(t *testing.T) {
	t.Parallel()

	component := users{
		users:    []ldap.User{{Username: "anna"}},
		groups:   []ldap.Group{{Groupname: "developers"}, {Groupname: "operators"}},
		accesses: []ldap.Access{{Accessname: "mail"}, {Accessname: "vpn"}},
		group:    "developers",
		access:   "vpn",
	}

	var buf bytes.Buffer

	if err := component.Render(testContext{}).Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}

	html := buf.String()

	for _, value := range []string{
		`method="get"`,
		`action="/users"`,
		`name="group"`,
		`name="access"`,
		`<option value="developers" selected>`,
		`<option value="operators"`,
		`<option value="mail"`,
		`<option value="vpn" selected>`,
	} {
		if !strings.Contains(html, value) {
			t.Errorf("filter form does not contain %s", value)
		}
	}
}
