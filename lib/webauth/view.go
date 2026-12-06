package webauth

import "github.com/teapotovh/teapot/lib/ui"

// ViewLogin returns the production login view.
func ViewLogin(loginPath, resetURL string) ui.Component {
	return login{
		path:     loginPath,
		resetURL: resetURL,
	}
}
