package kontakte

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/pagetitle"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

// ErrInvalidUsername means the username has characters that are not allowed.
var ErrInvalidUsername = errors.New("invalid username")

const (
	usernameID = "username"
	homePrefix = "/home/"
)

var usernameRegexp = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

var NewUserPasswdStyle = ui.MustParseStyle(`
	margin-top: var(--size-7) !important;
`)

func (k *Kontakte) NewUser(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodGet:
		return webhandler.NewPage(
			pagetitle.Title("Add a user", App),
			"Add a new user to the LDAP directory",
			newUser{},
		), nil

	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		username := strings.TrimSpace(r.FormValue(usernameID))
		firstname := strings.TrimSpace(r.FormValue(firstNameID))
		lastname := strings.TrimSpace(r.FormValue(lastNameID))
		mail := strings.TrimSpace(r.FormValue(mailID))
		recoveryMail := strings.TrimSpace(r.FormValue(recoveryMailID))
		password := r.FormValue(passwordID)
		repeatPassword := r.FormValue(repeatPasswordID)

		if !usernameRegexp.MatchString(username) {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("%w: %q", ErrInvalidUsername, username)}, nil
		}

		if firstname == "" || lastname == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{
				err: fmt.Errorf("first name and last name are required: %w", webhandler.ErrBadRequest),
			}, nil
		}

		if password == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{
				err: fmt.Errorf("invalid passwd: %w", webauth.ErrMissingCredentials),
			}, nil
		}

		if password != repeatPassword {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid passwd: %w", ErrMismatchedPasswords)}, nil
		}

		sshPublicKeys, err := parseSSHPublicKeys(r.Form[sshPublicKeyID])
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: err}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		usr := &ldap.User{
			Username:      username,
			Firstname:     firstname,
			Lastname:      lastname,
			Mail:          mail,
			RecoveryMail:  recoveryMail,
			Home:          homePrefix + username,
			SSHPublicKeys: sshPublicKeys,
		}

		if err := k.createUser(r.Context(), client, usr, password); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: err}, nil
		}

		w.WriteHeader(http.StatusOK)

		return dialogSuccess{
			username: username,
			message:  "The user has been created successfully.",
		}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) createUser(
	ctx context.Context,
	client *ldap.Client,
	usr *ldap.User,
	password string,
) error {
	uid, err := client.NextUID(ctx)
	if err != nil {
		return fmt.Errorf("error while getting next UID: %w", err)
	}

	gid, err := client.NextGID(ctx)
	if err != nil {
		return fmt.Errorf("error while getting next GID: %w", err)
	}

	usr.UID = uid
	usr.GID = gid

	group := &ldap.Group{Groupname: usr.Username, GID: gid}

	if err := client.CreateGroup(ctx, group); err != nil {
		return fmt.Errorf("error while creating group: %w", err)
	}

	if err := client.CreateUser(ctx, *usr); err != nil {
		return fmt.Errorf("error while creating user: %w", err)
	}

	if err := client.Passwd(ctx, usr.Username, password); err != nil {
		return fmt.Errorf("error while setting the password of user %q: %w", usr.Username, err)
	}

	if err := client.AddUserToGroup(ctx, usr.Username, usr.Username); err != nil {
		return fmt.Errorf("error while adding user to group: %w", err)
	}

	return nil
}

type newUser struct{}

func (newUser) Render(ctx ui.Context) g.Node {
	return g.Group{
		h.H2(ctx.Class(HeaderStyle), g.Text("Add user")),
		h.Form(
			ctx.Class(UserFormStyle),
			hx.Ext("response-targets"),
			hx.Post(PathNewUser),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#error-container"),

			components.ValueInput(ctx, usernameID, "text", "Username", "", true),
			components.ValueInput(ctx, firstNameID, "text", "First Name", "", true),
			components.ValueInput(ctx, lastNameID, "text", "Last Name", "", true),
			components.ValueInput(ctx, mailID, "text", "Mail", "", true),
			components.ValueInput(ctx, recoveryMailID, "text", "Recovery Mail", "", true),
			components.ValueInput(ctx, sshPublicKeyID, "text", "SSH Public Key", "", true),
			components.Input(ctx, passwordID, "password", "Password", ctx.Class(NewUserPasswdStyle)),
			components.Input(ctx, repeatPasswordID, "password", "Repeat password"),

			h.Div(ctx.Class(UserButtonGroupStyle),
				components.Button(ctx, h.Type("submit"), g.Text("Create user")),
			),

			h.Div(h.ID("error-container")),
		),
	}
}
