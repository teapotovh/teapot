package kontakte

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/ldap"
	"github.com/teapotovh/teapot/lib/pagetitle"
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
)

var (
	ErrFetchUser           = errors.New("error while fetching user information")
	ErrInvalidSSHPublicKey = errors.New("invalid SSH public key")
)

const InvalidGroupDN = "<invalid>"

type unit struct{}

const (
	firstNameID    = "firstname"
	lastNameID     = "lastname"
	mailID         = "mail"
	recoveryMailID = "recoverymail"
	homeID         = "home"
	uidID          = "uid"
	userGIDID      = "gid"
	sshPublicKeyID = "ssh-public-keys"

	membershipGroupID  = "group"
	membershipAccessID = "access"

	membershipGroupErrorID         = "group-membership-error"
	membershipAccessErrorID        = "access-membership-error"
	membershipGroupRemovalErrorID  = "group-removal-error"
	membershipAccessRemovalErrorID = "access-removal-error"
)

func canViewUser(auth *httpauth.Auth, username string) bool {
	return auth != nil && (auth.Username == username || auth.Admin)
}

func canEditUser(auth *httpauth.Auth, username string) bool {
	return auth != nil && (auth.Username == username || auth.Admin)
}

func (k *Kontakte) User(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	username := r.PathValue("username")

	auth := webauth.GetAuth(r)
	if !canViewUser(auth, username) {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodGet:
		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		usr, err := client.User(r.Context(), username)
		if err != nil {
			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while fetching user %q from LDAP: %w", username, err),
				nil,
			)
		}

		var (
			groups   []ldap.Group
			accesses []ldap.Access
		)

		if auth.Admin {
			groups, accesses, err = k.listMemberships(r.Context(), client)
			if err != nil {
				return nil, webhandler.NewInternalError(err, nil)
			}
		}

		component := user{
			user:     usr,
			groups:   groups,
			accesses: accesses,
			editable: canEditUser(auth, username),
			admin:    auth.Admin,
		}

		return webhandler.NewPage(
			pagetitle.Title(username+"'s profile", App),
			"View the details of the user: "+username+" as stored in LDAP",
			component,
		), nil

	case http.MethodPost:
		if !canEditUser(auth, username) {
			w.WriteHeader(http.StatusUnauthorized)

			return dialogError{
				err: fmt.Errorf("not authorized to update user %q: %w", username, webhandler.ErrBadRequest),
			}, nil
		}

		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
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

		usr, err := client.User(r.Context(), username)
		if err != nil {
			return nil, webhandler.NewInternalError(
				fmt.Errorf("error while fetching user %q from LDAP: %w", username, err),
				nil,
			)
		}

		usr.Firstname = r.FormValue(firstNameID)
		usr.Lastname = r.FormValue(lastNameID)
		usr.RecoveryMail = r.FormValue(recoveryMailID)
		usr.SSHPublicKeys = sshPublicKeys

		if auth.Admin {
			usr.Mail = r.FormValue(mailID)
		}

		if err := client.UpdateUser(r.Context(), usr); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return dialogError{err: fmt.Errorf("error while updating user: %w", err)}, nil
		}

		w.WriteHeader(http.StatusOK)

		return dialogSuccess{
			username: username,
			message:  "The user has been updated successfully.",
		}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) listMemberships(
	ctx context.Context,
	client *ldap.Client,
) ([]ldap.Group, []ldap.Access, error) {
	groups, err := client.Groups(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("error while enumerating groups from LDAP: %w", err)
	}

	accesses, err := client.Accesses(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("error while enumerating accesses from LDAP: %w", err)
	}

	return groups, accesses, nil
}

func (k *Kontakte) UserGroupMembership(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	username := r.PathValue("username")

	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		groupname := r.FormValue(membershipGroupID)
		if groupname == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("missing group name: %w", webhandler.ErrBadRequest)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		if err := client.AddUserToGroup(r.Context(), username, groupname); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("error while adding user to group: %w", err)}, nil
		}

		w.WriteHeader(http.StatusOK)

		return dialogSuccess{
			username: username,
			message:  "The user has been added to the group successfully.",
		}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) UserAccessMembership(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	username := r.PathValue("username")

	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		accessname := r.FormValue(membershipAccessID)
		if accessname == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("missing access name: %w", webhandler.ErrBadRequest)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		if err := client.AddUserToAccess(r.Context(), username, accessname); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("error while granting access: %w", err)}, nil
		}

		w.WriteHeader(http.StatusOK)

		return dialogSuccess{
			username: username,
			message:  "The access has been granted successfully.",
		}, nil
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) UserGroupRemoval(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	username := r.PathValue("username")

	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		groupname := r.FormValue(membershipGroupID)
		if groupname == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("missing group name: %w", webhandler.ErrBadRequest)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		if err := client.RemoveUserFromGroup(r.Context(), username, groupname); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("error while removing user from group: %w", err)}, nil
		}

		return nil, webhandler.NewRedirectError(PathUser(username), http.StatusFound)
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (k *Kontakte) UserAccessRemoval(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	username := r.PathValue("username")

	auth := webauth.GetAuth(r)
	if auth == nil || !auth.Admin {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	switch r.Method {
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("invalid form: %w", err)}, nil
		}

		accessname := r.FormValue(membershipAccessID)
		if accessname == "" {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("missing access name: %w", webhandler.ErrBadRequest)}, nil
		}

		client, err := k.ldapFactory.NewClient(r.Context())
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}
		defer client.Close()

		if err := client.RemoveUserFromAccess(r.Context(), username, accessname); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return dialogError{err: fmt.Errorf("error while removing access: %w", err)}, nil
		}

		return nil, webhandler.NewRedirectError(PathUser(username), http.StatusFound)
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func parseSSHPublicKeys(values []string) ([]ssh.PublicKey, error) {
	keys := []ssh.PublicKey{}
	seen := map[string]unit{}

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(value))
		if err != nil {
			return nil, fmt.Errorf("invalid SSH public key %q: %w: %w", value, err, ErrInvalidSSHPublicKey)
		}

		normalized := string(key.Marshal())
		if _, ok := seen[normalized]; ok {
			continue
		}

		seen[normalized] = unit{}

		keys = append(keys, key)
	}

	return keys, nil
}

type user struct {
	user     *ldap.User
	groups   []ldap.Group
	accesses []ldap.Access
	editable bool
	admin    bool
}

var UserDNStyle = ui.MustParseStyle(`
  display: flex;
  flex-direction: column;
	margin-bottom: var(--size-3);

	& div {
	  display: flex;
		flex-direction: row;
		align-items: center;

		& h3 {
			font-weight: var(--font-weight-4);
		}
	}

	& span {
		font-size: var(--font-size-1);
		color: var(--theme-wireframe-1);
		user-select: none;
	}
`)

var UserAdminStyle = ui.MustParseStyle(`
  border: var(--size-1) solid var(--theme-error-0);
	font-size: var(--font-size-1);
  padding: var(--size-2);
  margin: 0 var(--size-3);

  display: flex;
  align-items: center;
  height: 0%;
`)

var UserFormStyle = ui.MustParseStyle(`
  display: flex;
  flex-direction: column;

	& div {
		margin-top: var(--size-3);

		display: flex;
		flex-direction: row;
		justify-content: space-between;

		& input {
			font-size: var(--font-size-3);
		}
	}
`)

var UserButtonGroupStyle = ui.MustParseStyle(`
	margin: var(--size-3) 0 !important;
`)

var UserChangePasswordStyle = ui.MustParseStyle(`
	&:not([disabled]) {
		background: var(--theme-error-0);
		color: var(--theme-background-9);
	}

	text-decoration: none;

	&:focus {
		outline-color: var(--theme-error-1) !important;
	}
`)

var UserRemoveButtonStyle = ui.MustParseStyle(`
	&:not([disabled]) {
		background: var(--theme-error-0);
		color: var(--theme-background-9);
	}

	&:focus {
		outline-color: var(--theme-error-1) !important;
	}
`)

var UserMembershipStyle = ui.MustParseStyle(`
	margin-top: var(--size-7);
`)

var UserMembershipRowStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: row;
	align-items: center;
	gap: var(--size-2);

	& form {
		margin-left: auto;
	}

	& a > div,
	& > div {
		margin-bottom: 0;
	}

	& select {
		flex: 1;
	}
`)

func (u user) Render(ctx ui.Context) g.Node {
	keyInputs := make([]g.Node, 0, len(u.user.SSHPublicKeys)+1)

	for i, key := range u.user.SSHPublicKeys {
		keyInputs = append(keyInputs, components.ValueInputNamed(
			ctx,
			fmt.Sprintf("%s-%d", sshPublicKeyID, i),
			sshPublicKeyID,
			"text",
			fmt.Sprintf("SSH Public Key %d", i+1),
			strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))),
			u.editable,
		))
	}

	keyInputs = append(keyInputs, components.ValueInputNamed(
		ctx,
		fmt.Sprintf("%s-%d", sshPublicKeyID, len(u.user.SSHPublicKeys)),
		sshPublicKeyID,
		"text",
		"New SSH Public Key",
		"",
		u.editable,
	))

	groups := slices.DeleteFunc(slices.Clone(u.groups), func(group ldap.Group) bool {
		return slices.Contains(u.user.Groups, group.DN)
	})

	accesses := slices.DeleteFunc(slices.Clone(u.accesses), func(access ldap.Access) bool {
		return slices.Contains(u.user.Accesses, access.DN)
	})

	return g.Group{
		h.H2(ctx.Class(HeaderStyle), g.Text("Overview")),
		h.Section(
			dn(ctx, u.user.Username, u.user.DN, u.user.Admin),

			h.Form(
				ctx.Class(UserFormStyle),
				hx.Ext("response-targets"),
				hx.Post(PathUser(u.user.Username)),
				hx.Swap("innerHTML"),
				g.Attr("hx-target-error", "#error-container"),

				components.ValueInput(ctx, firstNameID, "text", "First Name", u.user.Firstname, u.editable),
				components.ValueInput(ctx, lastNameID, "text", "Last Name", u.user.Lastname, u.editable),
				components.ValueInput(ctx, mailID, "text", "Mail", u.user.Mail, u.admin),
				components.ValueInput(
					ctx,
					recoveryMailID,
					"text",
					"Recovery Mail",
					u.user.RecoveryMail,
					u.editable,
				),
				components.ValueInput(ctx, homeID, "text", "Unix Home", u.user.Home, false),
				components.ValueInput(ctx, uidID, "text", "Unix UID", strconv.Itoa(u.user.UID), false),
				components.ValueInput(ctx, userGIDID, "text", "Unix GID", strconv.Itoa(u.user.GID), false),
				g.Group(keyInputs),

				h.Div(ctx.Class(UserButtonGroupStyle),
					h.A(ctx.Class(components.ButtonStyle, UserChangePasswordStyle),
						hx.Boost("true"),
						h.Href(PathPasswd(u.user.Username)),
						g.Text("Change Password"),
					),
					components.Button(
						ctx,
						g.If(!u.editable, h.Disabled()),
						h.Type("submit"),
						g.Text("Update"),
					),
				),

				h.Div(h.ID("error-container")),
			),
		),

		components.HorizontalLine(ctx),

		h.H2(ctx.Class(HeaderStyle), g.Text("Groups")),
		h.Section(
			g.Map(u.user.Groups, func(group string) g.Node {
				return groupRow(ctx, u.user.Username, group, u.admin, isPrimaryGroup(u, group))
			}),

			g.If(u.admin, h.Div(h.ID(membershipGroupRemovalErrorID))),

			g.If(u.admin && len(groups) > 0, h.Form(
				ctx.Class(UserMembershipStyle),
				hx.Ext("response-targets"),
				hx.Post(PathUserGroupMembership(u.user.Username)),
				hx.Swap("innerHTML"),
				g.Attr("hx-target-error", "#"+membershipGroupErrorID),

				h.Div(ctx.Class(UserMembershipRowStyle),
					components.Select(
						ctx,
						h.ID(membershipGroupID),
						h.Name(membershipGroupID),
						g.Attr("aria-label", "Group"),
						h.Option(h.Value(""), h.Disabled(), h.Selected(), g.Text("Select a group")),
						g.Map(groups, func(group ldap.Group) g.Node {
							return h.Option(h.Value(group.Groupname), g.Text(group.Groupname))
						}),
					),
					components.Button(ctx, h.Type("submit"), g.Text("Add group")),
				),

				h.Div(h.ID(membershipGroupErrorID)),
			)),
		),

		components.HorizontalLine(ctx),

		h.H2(ctx.Class(HeaderStyle), g.Text("Accesses")),
		h.Section(
			g.Map(u.user.Accesses, func(access string) g.Node {
				return accessRow(ctx, u.user.Username, access, u.admin)
			}),

			g.If(u.admin, h.Div(h.ID(membershipAccessRemovalErrorID))),

			g.If(u.admin && len(accesses) > 0, h.Form(
				ctx.Class(UserMembershipStyle),
				hx.Ext("response-targets"),
				hx.Post(PathUserAccessMembership(u.user.Username)),
				hx.Swap("innerHTML"),
				g.Attr("hx-target-error", "#"+membershipAccessErrorID),

				h.Div(ctx.Class(UserMembershipRowStyle),
					components.Select(
						ctx,
						h.ID(membershipAccessID),
						h.Name(membershipAccessID),
						g.Attr("aria-label", "Access"),
						h.Option(h.Value(""), h.Disabled(), h.Selected(), g.Text("Select an access")),
						g.Map(accesses, func(access ldap.Access) g.Node {
							return h.Option(h.Value(access.Accessname), g.Text(access.Accessname))
						}),
					),
					components.Button(ctx, h.Type("submit"), g.Text("Add access")),
				),

				h.Div(h.ID(membershipAccessErrorID)),
			)),
		),
	}
}

func dn(ctx ui.Context, name, dn string, admin bool) g.Node {
	return h.Div(ctx.Class(UserDNStyle),
		h.Div(
			h.H3(g.Text(name)),
			g.If(admin, h.Div(ctx.Class(UserAdminStyle), g.Text("admin"))),
		),
		h.Span(g.Text(dn)),
	)
}

func nameFromDN(dn string) string {
	first, _, found := strings.Cut(dn, ",")
	if !found {
		return InvalidGroupDN
	}

	name, found := strings.CutPrefix(first, "cn=")
	if !found {
		return InvalidGroupDN
	}

	return name
}

func groupLink(ctx ui.Context, group string) g.Node {
	name := nameFromDN(group)

	return h.A(
		hx.Boost("true"),
		h.Href(PathGroup(name)),
		dn(ctx, name, group, false),
	)
}

func accessLink(ctx ui.Context, acess string) g.Node {
	name := nameFromDN(acess)
	return dn(ctx, name, acess, false)
}

func isPrimaryGroup(u user, group string) bool {
	name := nameFromDN(group)

	for _, candidate := range u.groups {
		if candidate.Groupname == name {
			return candidate.GID == u.user.GID
		}
	}

	return false
}

func groupRow(ctx ui.Context, username, group string, admin, primary bool) g.Node {
	return h.Div(ctx.Class(UserMembershipRowStyle),
		groupLink(ctx, group),
		g.If(admin, removalForm(
			ctx,
			PathUserGroupRemoval(username),
			membershipGroupID,
			nameFromDN(group),
			membershipGroupRemovalErrorID,
			primary,
		)),
	)
}

func accessRow(ctx ui.Context, username, access string, admin bool) g.Node {
	return h.Div(ctx.Class(UserMembershipRowStyle),
		accessLink(ctx, access),
		g.If(admin, removalForm(
			ctx,
			PathUserAccessRemoval(username),
			membershipAccessID,
			nameFromDN(access),
			membershipAccessRemovalErrorID,
			false,
		)),
	)
}

func removalForm(ctx ui.Context, path, field, value, errorID string, disabled bool) g.Node {
	return h.Form(
		hx.Ext("response-targets"),
		hx.Post(path),
		hx.Swap("innerHTML"),
		g.Attr("hx-target-error", "#"+errorID),

		h.Input(h.Type("hidden"), h.Name(field), h.Value(value)),
		h.Button(
			ctx.Class(components.ButtonStyle, UserRemoveButtonStyle),
			g.If(disabled, h.Disabled()),
			g.If(disabled, g.Attr("title", "You cannot remove the user from the primary group.")),
			h.Type("submit"),
			g.Text("Remove"),
		),
	)
}
