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
			Name:      "kontakte-login",
			Title:     "Kontakte login",
			URL:       "user.teapot.ovh/login",
			Height:    "var(--size-15)",
			Component: loginPage(),
			Highlight: []string{`button[type="submit"]`},
		},
		{
			Name:      "kontakte-login-recover",
			Title:     "Kontakte login",
			URL:       "user.teapot.ovh/login",
			Height:    "var(--size-15)",
			Component: loginPage(),
			Highlight: []string{`a[href="/recover"]`},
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
			Name:      "kontakte-user-details",
			Title:     "Kontakte user details",
			URL:       "user.teapot.ovh/users/alice",
			Height:    "calc(var(--size-15) * 2)",
			Component: userPage(),
			Highlight: []string{
				`input[name="firstname"]`,
				`input[name="lastname"]`,
				`input[name="recoverymail"]`,
				`button[type="submit"]`,
			},
		},
		{
			Name:      "kontakte-password",
			Title:     "Kontakte password",
			URL:       "user.teapot.ovh/users/alice/passwd",
			Height:    "var(--size-15)",
			Component: passwdPage(),
			Highlight: []string{
				`input[name="password"]`,
				`input[name="repeat-password"]`,
				`button[type="submit"]`,
			},
		},
		{
			Name:      "files-browse",
			Title:     "Files browse",
			URL:       "files.teapot.ovh/browse/",
			Height:    "var(--size-13)",
			Component: filesBrowsePage(),
		},
		{
			Name:      "files-upload",
			Title:     "Files upload",
			URL:       "files.teapot.ovh/browse/",
			Height:    "var(--size-13)",
			Component: filesBrowsePage(),
			Highlight: []string{`[hx-get="/internal/browse/dialog/upload"]`},
		},
		{
			Name:      "files-new-folder",
			Title:     "Files new folder",
			URL:       "files.teapot.ovh/browse/",
			Height:    "var(--size-13)",
			Component: filesBrowsePage(),
			Highlight: []string{`[hx-get="/internal/browse/dialog/newfolder"]`},
		},
		{
			Name:      "files-download",
			Title:     "Files download",
			URL:       "files.teapot.ovh/browse/",
			Height:    "var(--size-13)",
			Component: filesBrowsePage(),
			Highlight: []string{
				`input[value="notes.txt"]`,
				`[data-selection-action="download"]`,
			},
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
