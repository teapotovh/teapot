package oidc

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	zitadeloidc "github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/teapotovh/teapot/lib/ldap"
)

//nolint:gosec // These values are only used in tests.
const (
	testOIDCIssuer       = "https://oauth.example.com"
	testOIDCClientID     = "immich"
	testOIDCClientSecret = "immich-secret"
	testOIDCRedirectURI  = "https://photos.example.com/callback"
	testOIDCVerifier     = "de9a0e4b4cf44c2e9a73a0d5b4e57c2f5a0d1b2c3d4e5f60718293a4b5c6d7e8"
	testOIDCUser         = "alice"
	testOIDCKey          = `-----BEGIN PRIVATE KEY-----
MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgU37jqJ/ATS+zl4fs
ETt8diuHO1Q+BA4SSrJRvw/dPZGhRANCAASwErE+7mRfUfHGGyr/BCBel0BM8PHb
FMi9QYUvTwMdogA4XCg8B/lpoj3h4KJkEhMjgrXJUMvVGR4xPKDhGHSR
-----END PRIVATE KEY-----
`

	testOIDCPathLogin     = "/oidc/authenticate"
	testOIDCPathAuthorize = "/authorize"
	testOIDCPathToken     = "/oauth/token" //nolint:gosec // This is a URL path, not a credential.
	testOIDCPathUserInfo  = "/userinfo"
	testOIDCPathKeys      = "/keys"
	testOIDCIDParam       = "id"
)

func testOIDCLoginURL(id string) string {
	return testOIDCPathLogin + "?" + url.Values{testOIDCIDParam: {id}}.Encode()
}

func testOIDCConfig(clients map[string]OIDCClientConfig) OIDCConfig {
	return OIDCConfig{
		Issuer:   testOIDCIssuer,
		Secret:   testOIDCKey,
		Clients:  clients,
		LoginURL: testOIDCLoginURL,
	}
}

type testUserGetter struct{}

// Get implements ldapusers.Get.
func (testUserGetter) Get(context.Context, string) (*ldap.User, error) {
	return testOIDCUserRecord(), nil
}

func testOIDCUserRecord() *ldap.User {
	return &ldap.User{
		Username:  testOIDCUser,
		Firstname: "Alice",
		Lastname:  "Doe",
		Mail:      "alice@example.com",
		Groups: []string{
			"cn=developers,ou=groups,dc=example,dc=com",
			"invalid",
		},
	}
}

func testOIDCStore(t *testing.T) oidcStore {
	t.Helper()

	key, err := parseOIDCKey(testOIDCKey)
	require.NoError(t, err)

	cryptoKey := sha256.Sum256([]byte("kontakte oidc crypto: " + testOIDCKey))

	return oidcStore{
		issuer: testOIDCIssuer,
		key:    key,
		crypto: op.NewAES256GCMCrypto(cryptoKey, key.id),
		clients: map[string]oidcClient{
			testOIDCClientID: {
				OIDCClientConfig: OIDCClientConfig{
					ID:           testOIDCClientID,
					Secret:       testOIDCClientSecret,
					RedirectURIs: []string{testOIDCRedirectURI},
				},
			},
		},
		users: testUserGetter{},
	}
}

func TestNewOIDCClients(t *testing.T) {
	t.Parallel()

	valid := OIDCClientConfig{
		Name:            "Immich",
		ApplicationType: oidcApplicationTypeNative,
		Secret:          testOIDCClientSecret,
		RedirectURIs:    []string{"app.immich:///oauth-callback"},
	}

	provider, err := NewOIDC(
		testOIDCConfig(map[string]OIDCClientConfig{testOIDCClientID: valid}),
		testUserGetter{},
	)
	require.NoError(t, err)
	require.Len(t, provider.store.clients, 1)
	client := provider.store.clients[testOIDCClientID]
	require.NotNil(t, client)
	require.Equal(t, testOIDCClientID, client.GetID())
	require.Equal(t, testOIDCClientSecret, client.Secret)
	require.Equal(t, op.ApplicationTypeNative, client.applicationType)
	require.Equal(t, zitadeloidc.AuthMethodBasic, client.AuthMethod())
	require.True(t, client.IsScopeAllowed(oidcScopeGroups))

	tests := []struct {
		name    string
		clients map[string]OIDCClientConfig
		wantErr error
	}{
		{
			name: "missing id",
			clients: map[string]OIDCClientConfig{
				"": {
					Secret:       testOIDCClientSecret,
					RedirectURIs: []string{"https://a.example.com/cb"},
				},
			},
			wantErr: ErrInvalidOIDCClients,
		},
		{
			name: "missing secret",
			clients: map[string]OIDCClientConfig{
				"a": {
					RedirectURIs: []string{"https://a.example.com/cb"},
				},
			},
			wantErr: ErrMissingOIDCClientSecret,
		},
		{
			name: "missing redirect uri",
			clients: map[string]OIDCClientConfig{
				"a": {
					Secret: testOIDCClientSecret,
				},
			},
			wantErr: ErrInvalidOIDCClients,
		},
		{
			name: "invalid application type",
			clients: map[string]OIDCClientConfig{
				"a": {
					ApplicationType: "other",
					Secret:          testOIDCClientSecret,
					RedirectURIs:    []string{"https://a.example.com/cb"},
				},
			},
			wantErr: ErrInvalidOIDCClients,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewOIDC(
				testOIDCConfig(tt.clients),
				testUserGetter{},
			)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestOIDCStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := testOIDCStore(t)

	request, err := store.CreateAuthRequest(ctx, &zitadeloidc.AuthRequest{
		ClientID:            testOIDCClientID,
		RedirectURI:         testOIDCRedirectURI,
		Scopes:              []string{zitadeloidc.ScopeOpenID, zitadeloidc.ScopeProfile, zitadeloidc.ScopeEmail},
		ResponseType:        zitadeloidc.ResponseTypeCode,
		State:               "state",
		Nonce:               "nonce",
		CodeChallenge:       "challenge",
		CodeChallengeMethod: zitadeloidc.CodeChallengeMethodS256,
	}, "")
	require.NoError(t, err)

	decoded, err := store.AuthRequestByID(ctx, request.GetID())
	require.NoError(t, err)
	require.False(t, decoded.Done())
	require.Equal(t, testOIDCClientID, decoded.GetClientID())

	stored := decoded.(*storedAuthRequest) //nolint:forcetypeassert // The store always returns this type.
	authRequest := &stored.AuthRequest
	authRequest.UserID = testOIDCUser
	authRequest.AuthTime = time.Now().Unix()
	authorizedID, err := store.encodeAuthRequest(authRequest)
	require.NoError(t, err)

	code, err := store.crypto.Encrypt(authorizedID)
	require.NoError(t, err)

	byCode, err := store.AuthRequestByCode(ctx, code)
	require.NoError(t, err)
	require.True(t, byCode.Done())
	require.Equal(t, testOIDCUser, byCode.GetSubject())

	accessToken, expiration, err := store.CreateAccessToken(ctx, byCode)
	require.NoError(t, err)
	require.False(t, expiration.IsZero())

	userinfo := new(zitadeloidc.UserInfo)
	require.NoError(t, store.SetUserinfoFromToken(ctx, userinfo, accessToken, testOIDCUser, ""))
	require.Equal(t, testOIDCUser, userinfo.PreferredUsername)
	require.Equal(t, "alice@example.com", userinfo.Email)

	accessToken, refreshToken, _, err := store.CreateAccessAndRefreshTokens(ctx, byCode, "")
	require.NoError(t, err)
	require.NotEmpty(t, accessToken)
	require.NotEmpty(t, refreshToken)

	refreshRequest, err := store.TokenRequestByRefreshToken(ctx, refreshToken)
	require.NoError(t, err)
	require.Equal(t, testOIDCUser, refreshRequest.GetSubject())

	require.NoError(t, store.AuthorizeClientIDSecret(ctx, testOIDCClientID, testOIDCClientSecret))
	require.Error(t, store.AuthorizeClientIDSecret(ctx, testOIDCClientID, "wrong"))
}

func TestOIDCUserInfo(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := testOIDCStore(t)

	userinfo := new(zitadeloidc.UserInfo)
	require.NoError(t, store.SetUserinfoFromScopes(
		ctx,
		userinfo,
		testOIDCUser,
		testOIDCClientID,
		[]string{zitadeloidc.ScopeOpenID, zitadeloidc.ScopeProfile, zitadeloidc.ScopeEmail, oidcScopeGroups},
	))
	require.Equal(t, testOIDCUser, userinfo.PreferredUsername)
	require.Equal(t, "Alice Doe", userinfo.Name)
	require.Equal(t, "alice@example.com", userinfo.Email)
	require.Equal(t, zitadeloidc.Bool(true), userinfo.EmailVerified)
	require.Equal(t, []string{"developers"}, userinfo.Claims[oidcScopeGroups])

	emailOnly := new(zitadeloidc.UserInfo)
	require.NoError(t, store.SetUserinfoFromScopes(
		ctx,
		emailOnly,
		testOIDCUser,
		testOIDCClientID,
		[]string{zitadeloidc.ScopeOpenID, zitadeloidc.ScopeEmail},
	))
	require.Equal(t, "alice@example.com", emailOnly.Email)
	require.Empty(t, emailOnly.PreferredUsername)
	require.NotContains(t, emailOnly.Claims, oidcScopeGroups)
}

func oidcTestAuthorizeValues() url.Values {
	sum := sha256.Sum256([]byte(testOIDCVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	return url.Values{
		"response_type":         {"code"},
		"client_id":             {testOIDCClientID},
		"redirect_uri":          {testOIDCRedirectURI},
		"scope":                 {"openid profile email offline_access groups"},
		"state":                 {"state-123"},
		"nonce":                 {"nonce-123"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
}

func oidcRedirect(
	t *testing.T,
	client *http.Client,
	method string,
	rawURL string,
	form url.Values,
	status int,
) string {
	t.Helper()

	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	var (
		request *http.Request
		err     error
	)
	if body != nil {
		request, err = http.NewRequest(method, rawURL, body)
	} else {
		request, err = http.NewRequest(method, rawURL, nil)
	}

	require.NoError(t, err)

	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	response, err := client.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, status, response.StatusCode)

	return response.Header.Get("Location")
}

func oidcJSONRequest(t *testing.T, client *http.Client, request *http.Request) map[string]any {
	t.Helper()

	response, err := client.Do(request)

	require.NoError(t, err)
	defer func() {
		require.NoError(t, response.Body.Close())
	}()

	require.Equal(t, http.StatusOK, response.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))

	return body
}

func oidcTokenRequest(
	t *testing.T,
	client *http.Client,
	serverURL string,
	values url.Values,
) map[string]any {
	t.Helper()

	request, err := http.NewRequest(
		http.MethodPost,
		serverURL+testOIDCPathToken,
		strings.NewReader(values.Encode()),
	)
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(testOIDCClientID, testOIDCClientSecret)

	return oidcJSONRequest(t, client, request)
}

func TestOIDCFlow(t *testing.T) {
	t.Parallel()

	provider, err := NewOIDC(
		testOIDCConfig(map[string]OIDCClientConfig{
			testOIDCClientID: {
				Name:         "Immich",
				Secret:       testOIDCClientSecret,
				RedirectURIs: []string{testOIDCRedirectURI},
			},
		}),
		testUserGetter{},
	)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc(testOIDCPathAuthorize, func(w http.ResponseWriter, r *http.Request) {
		op.Authorize(w, r, provider.Authorizer())
	})
	mux.HandleFunc(testOIDCPathAuthorize+"/callback", func(w http.ResponseWriter, r *http.Request) {
		op.AuthorizeCallback(w, r, provider.Authorizer())
	})
	mux.HandleFunc(testOIDCPathToken, func(w http.ResponseWriter, r *http.Request) {
		op.Exchange(w, r, provider.Exchanger())
	})
	mux.HandleFunc(testOIDCPathUserInfo, func(w http.ResponseWriter, r *http.Request) {
		op.Userinfo(w, r, provider.UserinfoProvider())
	})
	mux.HandleFunc(testOIDCPathKeys, func(w http.ResponseWriter, r *http.Request) {
		op.Keys(w, r, provider.KeyProvider())
	})

	server := httptest.NewServer(provider.Middleware(mux))
	t.Cleanup(server.Close)

	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	authorizeURL := server.URL + testOIDCPathAuthorize + "?" + oidcTestAuthorizeValues().Encode()
	loginURL := oidcRedirect(t, client, http.MethodGet, authorizeURL, nil, http.StatusFound)
	require.True(t, strings.HasPrefix(loginURL, testOIDCPathLogin+"?"))

	parsedLoginURL, err := url.Parse(loginURL)
	require.NoError(t, err)

	request, err := provider.ParseAuthRequest(parsedLoginURL.Query().Get(testOIDCIDParam))
	require.NoError(t, err)
	require.False(t, request.PromptNone())

	name, ok := provider.ClientName(request.ClientID)
	require.True(t, ok)
	require.Equal(t, "Immich", name)

	token, err := provider.AuthorizeRequest(request, testOIDCUser)
	require.NoError(t, err)
	require.NotEmpty(t, token)

	callbackURL := testOIDCPathAuthorize + "/callback?" +
		url.Values{testOIDCIDParam: {token}}.Encode()

	redirectURL, err := url.Parse(oidcRedirect(
		t,
		client,
		http.MethodGet,
		server.URL+callbackURL,
		nil,
		http.StatusFound,
	))
	require.NoError(t, err)
	require.Equal(t, testOIDCRedirectURI, redirectURL.Scheme+"://"+redirectURL.Host+redirectURL.Path)
	require.Equal(t, "state-123", redirectURL.Query().Get("state"))
	code := redirectURL.Query().Get("code")
	require.NotEmpty(t, code)

	tokens := oidcTokenRequest(t, client, server.URL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {testOIDCRedirectURI},
		"code_verifier": {testOIDCVerifier},
	})
	require.Equal(t, "Bearer", tokens["token_type"])
	require.NotEmpty(t, tokens["access_token"])
	require.NotEmpty(t, tokens["id_token"])
	require.NotEmpty(t, tokens["refresh_token"])

	userInfoRequest, err := http.NewRequest(http.MethodGet, server.URL+testOIDCPathUserInfo, nil)
	require.NoError(t, err)
	userInfoRequest.Header.Set(
		"Authorization",
		"Bearer "+tokens["access_token"].(string),
	) //nolint:forcetypeassert // JSON strings decode as string.

	userInfo := oidcJSONRequest(t, client, userInfoRequest)
	require.Equal(t, testOIDCUser, userInfo["preferred_username"])
	require.Equal(t, "alice@example.com", userInfo["email"])
	require.Equal(t, []any{"developers"}, userInfo["groups"])

	refreshed := oidcTokenRequest(t, client, server.URL, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokens["refresh_token"].(string)}, //nolint:forcetypeassert // JSON strings decode as string.
	})
	require.NotEmpty(t, refreshed["access_token"])
	require.NotEmpty(t, refreshed["id_token"])
	require.NotEmpty(t, refreshed["refresh_token"])
}
