package kontakte

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	hxhttp "maragu.dev/gomponents-htmx/http"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/pagetitle"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"

	_ "embed"
)

//go:embed templates/recovery.txt
var recoveryMailTemplate string

const (
	recoveryMailSubject = "Password recovery for Teapot"
	recoveryTokenID     = "token"
)

// ErrRecoveryLinkInvalid means the password recovery link is invalid or expired.
var ErrRecoveryLinkInvalid = errors.New("the password recovery link is invalid or expired")

func recoveryURL(base, token string) (string, error) {
	link, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("error while parsing password recovery URL %q: %w", base, err)
	}

	query := link.Query()
	query.Set(recoveryTokenID, token)
	link.RawQuery = query.Encode()

	return link.String(), nil
}

type recoveryMailData struct {
	// Name is the name used to greet the user.
	Name string
	// Username is the name of the user that requested the recovery.
	Username string
	// URL is the password recovery link.
	URL string
}

func (k *Kontakte) RecoverPasswd(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	if token := r.FormValue(recoveryTokenID); token != "" {
		return k.ResetPasswd(w, r)
	}

	switch r.Method {
	case http.MethodGet:
		return webhandler.NewPage(
			pagetitle.Title("Recover your password", App),
			"Request a password recovery email",
			recoverForm{},
		), nil

	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		username := strings.TrimSpace(r.FormValue(usernameID))
		if !usernameRegexp.MatchString(username) {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("%w: %q", ErrInvalidUsername, username)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		usr, err := client.User(r.Context(), username)
		if err != nil {
			if errors.Is(err, ldap.ErrEntityNotFound) {
				k.logger.WarnContext(r.Context(), "password recovery for unknown user", "username", username)
				return recoveryMailSent{}, nil
			}

			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while fetching user %q for password recovery: %w", username, err),
				nil,
			)
		}

		if usr.RecoveryMail == "" {
			k.logger.WarnContext(r.Context(), "user has no recovery mail address", "username", username)
			return recoveryMailSent{}, nil
		}

		token, err := k.webAuth.NewRecoveryToken(username)
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}

		name := usr.Firstname
		if name == "" {
			name = usr.Username
		}

		link, err := recoveryURL(k.webAuth.ResetPasswordURL(), token)
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}

		body, err := k.recoveryMailTmpl.Render(recoveryMailData{
			Name:     name,
			Username: username,
			URL:      link,
		})
		if err != nil {
			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while rendering password recovery email: %w", err),
				nil,
			)
		}

		if err := k.mailer.Send(r.Context(), usr.RecoveryMail, recoveryMailSubject, body); err != nil {
			k.logger.ErrorContext(
				r.Context(),
				"error while sending password recovery email",
				"username",
				username,
				"err",
				err,
			)
		}

		return recoveryMailSent{}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) ResetPasswd(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	token := r.FormValue(recoveryTokenID)

	username, err := k.webAuth.ValidateRecoveryToken(token)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		if hxhttp.IsRequest(r.Header) && !hxhttp.IsBoosted(r.Header) {
			return dialogError{err: ErrRecoveryLinkInvalid}, nil
		}

		return webhandler.NewPage(
			pagetitle.Title("Recover your password", App),
			"Request a password recovery email",
			recoverForm{err: ErrRecoveryLinkInvalid},
		), nil
	}

	switch r.Method {
	case http.MethodGet:
		return webhandler.NewPage(
			pagetitle.Title("Choose a new password", App),
			"Choose a new password for your account",
			recoverPasswd{username: username, token: token},
		), nil

	case http.MethodPost:
		password := r.FormValue(passwordID)
		repeatPassword := r.FormValue(repeatPasswordID)

		if password == "" || repeatPassword == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid passwd request: %w", webauth.ErrMissingCredentials)}, nil
		}

		if password != repeatPassword {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid passwd request: %w", ErrMismatchedPasswords)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		if err := client.Passwd(r.Context(), username, password); err != nil {
			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while changing password for %q: %w", username, err),
				nil,
			)
		}

		return recoveryPasswdSuccess{}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

type recoveryMailSent struct{}

func (recoveryMailSent) Render(ctx ui.Context) g.Node {
	return components.SuccessNotification(ctx, h.Span(g.Text(
		"If the user exists, an email with password recovery instructions has been sent.",
	)))
}

type recoveryPasswdSuccess struct{}

func (recoveryPasswdSuccess) Render(ctx ui.Context) g.Node {
	return components.SuccessNotification(ctx, h.Span(
		g.Text("The password has been updated successfully. "),
		h.A(hx.Boost("true"), h.Href(PathLogin), g.Text("Go to login")),
	))
}

type recoverForm struct {
	err error
}

func (r recoverForm) Render(ctx ui.Context) g.Node {
	return g.Group{
		h.H2(ctx.Class(HeaderStyle), g.Text("Recover password")),
		g.If(r.err != nil, components.ErrorNotification(ctx, r.err)),
		h.P(
			g.Text(
				"Enter your username. If you have an account, we will send a recovery email to your recovery email address.",
			),
		),
		h.Form(
			ctx.Class(FormStyle),
			hx.Ext("response-targets"),
			hx.Post(PathRecover),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#error-container"),

			components.ValueInput(ctx, usernameID, "text", "Username", "", true),

			h.Div(ctx.Class(FormButtonGroupStyle),
				components.Button(ctx, h.Type("submit"), g.Text("Send recovery email")),
			),

			h.Div(h.ID("error-container"), h.Class("error")),
		),
	}
}

type recoverPasswd struct {
	username string
	token    string
}

func (r recoverPasswd) Render(ctx ui.Context) g.Node {
	return g.Group{
		h.H2(ctx.Class(HeaderStyle), g.Text("Choose a new password")),
		h.P(g.Text("Set a new password for the user " + r.username + ".")),
		h.Form(
			ctx.Class(PasswdFormStyle),
			hx.Ext("response-targets"),
			hx.Post(PathRecover),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#error-container"),

			h.Input(h.Type("hidden"), h.Name(recoveryTokenID), h.Value(r.token)),

			components.Input(ctx, passwordID, "password", "New password"),
			components.Input(ctx, repeatPasswordID, "password", "Repeat new password"),

			h.Div(ctx.Class(PasswdButtonsStyle),
				components.SecondaryButton(ctx, h.Type("submit"), g.Text("Change password")),
			),

			h.Div(ctx.Class(PasswdErrorStyle), h.ID("error-container")),
		),
	}
}
