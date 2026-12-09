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
	recoveryContainerID = "recovery"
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

				return recoveryResult{
					heading: "Check your email",
					message: "If the account exists, we sent a recovery email with the next steps.",
				}, nil
			}

			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while fetching user %q for password recovery: %w", username, err),
				nil,
			)
		}

		if usr.RecoveryMail == "" {
			k.logger.WarnContext(r.Context(), "user has no recovery mail address", "username", username)

			return recoveryResult{
				heading: "Check your email",
				message: "If the account exists, we sent a recovery email with the next steps.",
			}, nil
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
				"error while adding password recovery email to the queue",
				"username",
				username,
				"err",
				err,
			)
		}

		return recoveryResult{
			heading: "Check your email",
			message: "If the account exists, we sent a recovery email with the next steps.",
		}, nil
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

		return recoveryResult{
			heading: "Password updated",
			message: "Your password has been changed. You can now log in.",
		}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

var RecoveryBoxStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: column;
	gap: var(--size-3);
	max-width: var(--size-15);
	margin: 0 auto;
	padding: var(--size-5) var(--size-3);
`)

var RecoveryHeadingStyle = ui.MustParseStyle(`
	margin: 0;
	font-size: var(--font-size-5);
	font-weight: var(--font-weight-4);
`)

var RecoveryTextStyle = ui.MustParseStyle(`
	margin: 0;
	color: var(--theme-muted-0);
`)

var RecoveryErrorStyle = ui.MustParseStyle(`
	grid-column: 1 / -1;
	min-height: var(--size-4);
`)

var RecoveryResultStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: column;
	gap: var(--size-3);
`)

type recoveryResult struct {
	heading string
	message string
}

func (r recoveryResult) Render(ctx ui.Context) g.Node {
	return h.Div(ctx.Class(RecoveryBoxStyle),
		h.H2(ctx.Class(RecoveryHeadingStyle), g.Text(r.heading)),
		h.Div(ctx.Class(RecoveryResultStyle),
			components.SuccessNotification(ctx, h.Span(g.Text(r.message))),
			h.Div(
				h.A(
					ctx.Class(components.ButtonSecondaryStyle),
					hx.Boost("true"),
					h.Href(PathLogin),
					g.Text("Go to login"),
				),
			),
		),
	)
}

type recoverForm struct {
	err error
}

func (r recoverForm) Render(ctx ui.Context) g.Node {
	return h.Div(h.ID(recoveryContainerID), ctx.Class(RecoveryBoxStyle),
		h.H2(ctx.Class(RecoveryHeadingStyle), g.Text("Recover password")),
		h.P(ctx.Class(RecoveryTextStyle), g.Text("Enter your username to receive a recovery email.")),
		h.Form(
			ctx.Class(FormStyle),
			hx.Ext("response-targets"),
			hx.Post(PathRecover),
			hx.Target("#"+recoveryContainerID),
			hx.Swap("outerHTML"),
			g.Attr("hx-target-error", "#error-container"),

			components.Input(ctx, usernameID, "text", "Username"),

			h.Div(ctx.Class(FormButtonGroupStyle),
				components.Button(ctx, h.Type("submit"), g.Text("Send recovery email")),
			),

			h.Div(h.ID("error-container"), ctx.Class(RecoveryErrorStyle),
				g.If(r.err != nil, components.ErrorNotification(ctx, r.err)),
			),
		),
	)
}

type recoverPasswd struct {
	username string
	token    string
}

func (r recoverPasswd) Render(ctx ui.Context) g.Node {
	return h.Div(h.ID(recoveryContainerID), ctx.Class(RecoveryBoxStyle),
		h.H2(ctx.Class(RecoveryHeadingStyle), g.Text("Choose a new password")),
		h.P(ctx.Class(RecoveryTextStyle), g.Text("Set a new password for the user "+r.username+".")),
		h.Form(
			ctx.Class(FormStyle),
			hx.Ext("response-targets"),
			hx.Post(PathRecover),
			hx.Target("#"+recoveryContainerID),
			hx.Swap("outerHTML"),
			g.Attr("hx-target-error", "#error-container"),

			h.Input(h.Type("hidden"), h.Name(recoveryTokenID), h.Value(r.token)),

			components.Input(ctx, passwordID, "password", "New password"),
			components.Input(ctx, repeatPasswordID, "password", "Repeat new password"),

			h.Div(ctx.Class(FormButtonGroupStyle),
				components.Button(ctx, h.Type("submit"), g.Text("Change password")),
			),

			h.Div(h.ID("error-container"), ctx.Class(RecoveryErrorStyle)),
		),
	)
}
