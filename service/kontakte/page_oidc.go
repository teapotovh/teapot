package kontakte

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/zitadel/oidc/v3/pkg/op"
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
	koidc "github.com/teapotovh/teapot/service/kontakte/oidc"
)

const (
	oidcIDParam      = "id"
	oidcConfirmParam = "confirm"
	oidcConfirmAllow = "allow"
	oidcConfirmDeny  = "deny"
)

func (k *Kontakte) OIDCAuthorize(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		op.Authorize(w, r, k.oidc.Authorizer())
		return nil
	default:
		return fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func (k *Kontakte) OIDCAuthorizeCallback(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		op.AuthorizeCallback(w, r, k.oidc.Authorizer())
		return nil
	default:
		return fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func (k *Kontakte) OIDCToken(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodPost:
		op.Exchange(w, r, k.oidc.Exchanger())
		return nil
	default:
		return fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func (k *Kontakte) OIDCUserInfo(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		op.Userinfo(w, r, k.oidc.UserinfoProvider())
		return nil
	default:
		return fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func (k *Kontakte) OIDCKeys(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		op.Keys(w, r, k.oidc.KeyProvider())
		return nil
	default:
		return fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func (k *Kontakte) OIDCAuthenticate(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	if err := r.ParseForm(); err != nil {
		return nil, fmt.Errorf("%w: invalid form", webhandler.ErrBadRequest)
	}

	id := r.FormValue(oidcIDParam)
	if id == "" {
		return nil, fmt.Errorf("%w: missing OIDC request id", webhandler.ErrBadRequest)
	}

	request, err := k.oidc.ParseAuthRequest(id)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid OIDC request", webhandler.ErrBadRequest)
	}

	auth := webauth.GetAuth(r)
	if auth == nil {
		if request.PromptNone() {
			redirectURL, err := k.oidc.LoginRequiredURL(r.Context(), request)
			if err != nil {
				return nil, webhandler.NewInternalError(err, nil)
			}

			return nil, webhandler.NewRedirectError(redirectURL, http.StatusFound)
		}

		loginURL := urlWithQuery(PathLogin, url.Values{webauth.QueryFrom: {OIDCAuthenticateURL(id)}})

		return nil, webhandler.NewRedirectError(loginURL, http.StatusFound)
	}

	switch r.Method {
	case http.MethodGet:
		if request.PromptNone() {
			return nil, authorizeOIDCRequest(k.oidc, request, auth.Username)
		}

		name, ok := k.oidc.ClientName(request.ClientID)
		if !ok {
			return nil, fmt.Errorf("%w: unknown OIDC client", webhandler.ErrBadRequest)
		}

		return webhandler.NewPage(
			"Authorize "+name,
			"Authorize "+name+" to access your account",
			oidcAuthorize{name: name, id: id, scopes: request.GetScopes()},
		), nil
	case http.MethodPost:
		if !request.PromptNone() && r.PostFormValue(oidcConfirmParam) != oidcConfirmAllow {
			redirectURL, err := k.oidc.AccessDeniedURL(r.Context(), request)
			if err != nil {
				return nil, webhandler.NewInternalError(err, nil)
			}

			return nil, webhandler.NewRedirectError(redirectURL, http.StatusFound)
		}

		return nil, authorizeOIDCRequest(k.oidc, request, auth.Username)
	default:
		return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}
}

func authorizeOIDCRequest(
	oidc *koidc.OIDC,
	request *koidc.AuthRequest,
	username string,
) error {
	token, err := oidc.AuthorizeRequest(request, username)
	if err != nil {
		return webhandler.NewInternalError(err, nil)
	}

	return webhandler.NewRedirectError(OIDCAuthorizeCallbackURL(token), http.StatusSeeOther)
}

var AuthorizeTextStyle = ui.MustParseStyle(`
	margin: 0;
	color: var(--theme-muted-0);
`)

var AuthorizeScopesStyle = ui.MustParseStyle(`
	margin: 0;
	padding-left: var(--size-4);
	color: var(--theme-muted-0);
`)

type oidcAuthorize struct {
	name   string
	id     string
	scopes []string
}

func (p oidcAuthorize) Render(ctx ui.Context) g.Node {
	scopes := make([]g.Node, len(p.scopes))
	for i, scope := range p.scopes {
		scopes[i] = h.Li(g.Text(scope))
	}

	return h.Div(ctx.Class(webauth.LoginBoxStyle),
		h.H2(g.Text("Authorize "+p.name)),
		h.P(ctx.Class(AuthorizeTextStyle), g.Textf("%s requests access to your account.", p.name)),
		g.If(len(p.scopes) > 0, g.Group{
			h.P(ctx.Class(AuthorizeTextStyle), g.Text("Requested permissions:")),
			h.Ul(ctx.Class(AuthorizeScopesStyle), g.Group(scopes)),
		}),
		h.Form(h.Method(http.MethodPost), h.Action(PathOIDCAuthenticate),
			h.Input(h.Type("hidden"), h.Name(oidcIDParam), h.Value(p.id)),
			h.Div(h.Class("buttons"),
				components.SecondaryButton(
					ctx,
					h.Type("submit"),
					h.Name(oidcConfirmParam),
					h.Value(oidcConfirmDeny),
					ctx.Class(webauth.LoginRecoveryStyle),
					g.Text("Cancel"),
				),
				components.Button(
					ctx,
					h.Type("submit"),
					h.Name(oidcConfirmParam),
					h.Value(oidcConfirmAllow),
					g.Text("Authorize"),
				),
			),
		),
	)
}

// Ensure oidcAuthorize implements ui.Component.
var _ ui.Component = oidcAuthorize{}
