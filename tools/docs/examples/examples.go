package examples

import "github.com/teapotovh/teapot/lib/ui"

// Example is a rendered user interface example for the docs.
type Example struct {
	Name      string
	Title     string
	URL       string
	Height    string
	Component ui.Component
	Highlight []string
}

// All returns every documentation example.
func All() []Example {
	return []Example{
		{
			Name:      "kontakte-login-recover",
			Title:     "Kontakte login",
			URL:       "user.teapot.ovh/login",
			Height:    "var(--size-15)",
			Component: loginPage(),
			Highlight: []string{`a[href="/recover"]`},
		},
		{
			Name:      "kontakte-login-admin",
			Title:     "Kontakte login",
			URL:       "user.teapot.ovh/login",
			Height:    "var(--size-15)",
			Component: loginPage(),
			Highlight: []string{`button[type="submit"]`},
		},
		{
			Name:      "kontakte-recover",
			Title:     "Kontakte password recovery",
			URL:       "user.teapot.ovh/recover",
			Height:    "var(--size-15)",
			Component: recoverPage(),
			Highlight: []string{`input[name="username"]`, `button[type="submit"]`},
		},
		{
			Name:      "kontakte-users",
			Title:     "Kontakte users",
			URL:       "user.teapot.ovh/users",
			Height:    "calc(var(--size-15) + var(--size-9))",
			Component: usersPage(),
			Highlight: []string{`a[href="/users/alice"]`},
		},
		{
			Name:      "kontakte-user-recovery",
			Title:     "Kontakte recovery email",
			URL:       "user.teapot.ovh/users/alice",
			Height:    "calc(var(--size-15) + var(--size-10) + var(--size-8))",
			Component: userPage(),
			Highlight: []string{`input[name="recoverymail"]`, `button[type="submit"]`},
		},
	}
}

// Find returns the example with the given name.
func Find(name string) (Example, bool) {
	for _, example := range All() {
		if example.Name == name {
			return example, true
		}
	}

	return Example{}, false
}
