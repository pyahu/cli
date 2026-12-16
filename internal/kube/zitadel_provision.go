package kube

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/pyahu/cli/internal/certs"
	"github.com/pyahu/cli/pkg/schema"
)

// zitadelAppsSecretName keeps the client ID and secret of every app the CLI
// created. ZITADEL shows a client secret only once, when it is generated.
const zitadelAppsSecretName = "pyahu-zitadel-apps"

// ZitadelAppCredentials are what an application needs to sign users in.
type ZitadelAppCredentials struct {
	OrganizationID string
	Issuer         string
	ClientID       string
	ClientSecret   string
}

// ProvisionZitadel creates or updates the projects, apps and users of the
// stack file through ZITADEL's API, with the service account's PAT. A project
// is found by its ID, an app by its name in its project, a user by its
// username, which is also its user ID. An app's OIDC settings and a user's
// password are set again on every call, so the file stays the truth; nothing
// is deleted when it leaves the file.
func (c *Client) ProvisionZitadel(ctx context.Context, stack *schema.Stack) (map[string]ZitadelAppCredentials, error) {
	z := stack.Services.Zitadel
	if len(z.Projects) == 0 && len(z.Users) == 0 {
		return map[string]ZitadelAppCredentials{}, nil
	}
	namespace := stack.Cluster.Namespace
	patSecret, err := c.clientset.CoreV1().Secrets(namespace).Get(ctx, zitadelPATSecretName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("read the ZITADEL service account PAT: %w", err)
	}
	api, err := newZitadelAPI(stack, strings.TrimSpace(string(patSecret.Data[zitadelPATKey])))
	if err != nil {
		return nil, err
	}

	var org struct {
		Org struct {
			ID string `json:"id"`
		} `json:"org"`
	}
	if err := api.call(ctx, http.MethodGet, "/management/v1/orgs/me", nil, &org); err != nil {
		return nil, err
	}

	saved := map[string][]byte{}
	if existing, err := c.clientset.CoreV1().Secrets(namespace).Get(ctx, zitadelAppsSecretName, metav1.GetOptions{}); err == nil {
		for key, value := range existing.Data {
			saved[key] = value
		}
	} else if !apierrors.IsNotFound(err) {
		return nil, err
	}

	persist := func() error {
		return c.applySecret(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: zitadelAppsSecretName, Namespace: namespace, Labels: baseLabels(stack, "zitadel")},
			Data:       saved,
		})
	}
	credentials := map[string]ZitadelAppCredentials{}
	for _, project := range z.Projects {
		if err := api.ensureProject(ctx, org.Org.ID, project.ID, len(project.Roles) > 0); err != nil {
			return nil, err
		}
		if err := api.ensureProjectRoles(ctx, project); err != nil {
			return nil, err
		}
		apps, err := api.listApps(ctx, project.ID)
		if err != nil {
			return nil, err
		}
		for _, app := range project.Apps {
			clientID, secret, err := api.ensureApp(ctx, project.ID, len(project.Roles) > 0, app, apps[app.Name], string(saved[app.Name+".clientSecret"]))
			if err != nil {
				return nil, err
			}
			saved[app.Name+".clientId"] = []byte(clientID)
			saved[app.Name+".clientSecret"] = []byte(secret)
			// Persist after every app: a secret ZITADEL showed once must not be
			// lost because a later call failed.
			if err := persist(); err != nil {
				return nil, err
			}
			credentials[app.Name] = ZitadelAppCredentials{OrganizationID: org.Org.ID, Issuer: z.ExternalURL, ClientID: clientID, ClientSecret: secret}
		}
	}
	for _, user := range z.Users {
		if err := api.ensureUser(ctx, org.Org.ID, user); err != nil {
			return nil, err
		}
	}
	for _, project := range z.Projects {
		if err := api.seedGrants(ctx, org.Org.ID, project, saved, persist); err != nil {
			return nil, err
		}
	}
	return credentials, nil
}

type zitadelAPI struct {
	base   string
	token  string
	client *http.Client
}

// newZitadelAPI reaches ZITADEL through its ingress, as a browser does. A
// *.localhost host is dialled on the loopback address whatever the host's
// resolver says, and the local CA is trusted.
func newZitadelAPI(stack *schema.Stack, token string) (*zitadelAPI, error) {
	if token == "" {
		return nil, errors.New("the ZITADEL service account PAT is empty")
	}
	base := strings.TrimRight(stack.Services.Zitadel.ExternalURL, "/")
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if _, caPEM, err := certs.EnsureCA(); err == nil {
		roots.AppendCertsFromPEM(caPEM)
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err == nil && strings.HasSuffix(host, ".localhost") {
				address = net.JoinHostPort("127.0.0.1", port)
			}
			return dialer.DialContext(ctx, network, address)
		},
	}
	return &zitadelAPI{base: base, token: token, client: &http.Client{Transport: transport, Timeout: 30 * time.Second}}, nil
}

type zitadelError struct {
	status  int
	message string
}

func (e *zitadelError) Error() string {
	return fmt.Sprintf("ZITADEL answered %d: %s", e.status, e.message)
}

func (a *zitadelAPI) call(ctx context.Context, method string, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("call ZITADEL %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var problem struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &problem)
		if problem.Message == "" {
			problem.Message = strings.TrimSpace(string(data))
		}
		return &zitadelError{status: resp.StatusCode, message: path + ": " + problem.Message}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func notFound(err error) bool {
	var zerr *zitadelError
	return errors.As(err, &zerr) && zerr.status == http.StatusNotFound
}

func (a *zitadelAPI) ensureProject(ctx context.Context, orgID string, id string, assertRoles bool) error {
	var list struct {
		Projects []struct {
			ProjectID   string `json:"projectId"`
			AssertRoles bool   `json:"projectRoleAssertion"`
		} `json:"projects"`
	}
	if err := a.call(ctx, http.MethodPost, projectService+"ListProjects", map[string]any{
		"filters": []any{map[string]any{"inProjectIdsFilter": map[string]any{"ids": []string{id}}}},
	}, &list); err != nil {
		return err
	}
	if len(list.Projects) > 0 {
		if assertRoles && !list.Projects[0].AssertRoles {
			return a.call(ctx, http.MethodPost, projectService+"UpdateProject", map[string]any{"projectId": id, "projectRoleAssertion": true}, nil)
		}
		return nil
	}
	return a.call(ctx, http.MethodPost, projectService+"CreateProject", map[string]any{
		"organizationId":       orgID,
		"projectId":            id,
		"projectRoleAssertion": assertRoles,
		"name":                 id,
	}, nil)
}

type zitadelApp struct {
	ApplicationID string `json:"applicationId"`
	Name          string `json:"name"`
	OIDC          struct {
		ClientID string `json:"clientId"`
	} `json:"oidcConfiguration"`
}

func (a *zitadelAPI) listApps(ctx context.Context, projectID string) (map[string]zitadelApp, error) {
	var list struct {
		Applications []zitadelApp `json:"applications"`
	}
	if err := a.call(ctx, http.MethodPost, "/zitadel.application.v2.ApplicationService/ListApplications", map[string]any{
		"filters": []any{map[string]any{"projectIdFilter": map[string]any{"projectId": projectID}}},
	}, &list); err != nil {
		return nil, err
	}
	apps := map[string]zitadelApp{}
	for _, app := range list.Applications {
		apps[app.Name] = app
	}
	return apps, nil
}

func oidcSettings(app schema.ZitadelApp) map[string]any {
	postLogout := app.PostLogoutRedirectURIs
	if postLogout == nil {
		postLogout = []string{}
	}
	return map[string]any{
		"redirectUris":           app.RedirectURIs,
		"postLogoutRedirectUris": postLogout,
		"responseTypes":          []string{"OIDC_RESPONSE_TYPE_CODE"},
		"grantTypes":             []string{"OIDC_GRANT_TYPE_AUTHORIZATION_CODE", "OIDC_GRANT_TYPE_REFRESH_TOKEN"},
		"applicationType":        "OIDC_APP_TYPE_WEB",
		"authMethodType":         "OIDC_AUTH_METHOD_TYPE_BASIC",
		"accessTokenType":        "OIDC_TOKEN_TYPE_JWT",
		// Redirects to http://localhost are allowed only in development mode.
		"developmentMode": true,
	}
}

// ensureApp creates the app or brings its OIDC settings back to the file. It
// returns the client ID and a secret that works: the saved one, a new one
// when the app is new, or a regenerated one when the saved one is lost.
func (a *zitadelAPI) ensureApp(ctx context.Context, projectID string, assertRoles bool, app schema.ZitadelApp, existing zitadelApp, savedSecret string) (string, string, error) {
	settings := oidcSettings(app)
	if assertRoles {
		settings["accessTokenRoleAssertion"] = true
	}
	if existing.ApplicationID == "" {
		var created struct {
			OIDC struct {
				ClientID     string `json:"clientId"`
				ClientSecret string `json:"clientSecret"`
			} `json:"oidcConfiguration"`
		}
		if err := a.call(ctx, http.MethodPost, "/zitadel.application.v2.ApplicationService/CreateApplication", map[string]any{
			"projectId":         projectID,
			"name":              app.Name,
			"oidcConfiguration": settings,
		}, &created); err != nil {
			return "", "", err
		}
		return created.OIDC.ClientID, created.OIDC.ClientSecret, nil
	}
	if err := a.call(ctx, http.MethodPost, "/zitadel.application.v2.ApplicationService/UpdateApplication", map[string]any{
		"applicationId":     existing.ApplicationID,
		"projectId":         projectID,
		"oidcConfiguration": settings,
	}, nil); err != nil && !noChanges(err) {
		return "", "", err
	}
	if savedSecret != "" {
		return existing.OIDC.ClientID, savedSecret, nil
	}
	var generated struct {
		ClientSecret string `json:"clientSecret"`
	}
	if err := a.call(ctx, http.MethodPost, "/zitadel.application.v2.ApplicationService/GenerateClientSecret", map[string]any{
		"applicationId": existing.ApplicationID,
		"projectId":     projectID,
	}, &generated); err != nil {
		return "", "", err
	}
	return existing.OIDC.ClientID, generated.ClientSecret, nil
}

// noChanges reports ZITADEL refusing an update that changes nothing
// ("No changes (COMMAND-1m88i)", status 400).
func noChanges(err error) bool {
	var zerr *zitadelError
	return errors.As(err, &zerr) && strings.Contains(zerr.message, "COMMAND-1m88i")
}

func (a *zitadelAPI) ensureUser(ctx context.Context, orgID string, user schema.ZitadelUser) error {
	password := map[string]any{"password": user.Password, "changeRequired": false}
	err := a.call(ctx, http.MethodGet, "/v2/users/"+url.PathEscape(user.Username), nil, nil)
	if notFound(err) {
		return a.call(ctx, http.MethodPost, "/v2/users/new", map[string]any{
			"organizationId": orgID,
			"userId":         user.Username,
			"username":       user.Username,
			"human": map[string]any{
				"profile":  map[string]any{"givenName": user.Username, "familyName": "Local"},
				"email":    map[string]any{"email": user.Email, "isVerified": true},
				"password": password,
			},
		}, nil)
	}
	if err != nil {
		return err
	}
	return a.call(ctx, http.MethodPost, "/v2/users/"+url.PathEscape(user.Username)+"/password", map[string]any{"newPassword": password}, nil)
}

// ZitadelToken signs a user of the stack file in to an app without a browser,
// the way ZITADEL's Login V2 does: it starts the authorization code flow,
// checks the user's password in a session with the login client's PAT,
// finalises the auth request and exchanges the code with the app's client
// secret. It returns the access token, a JWT a service accepts as it accepts
// the frontend's.
func (c *Client) ZitadelToken(ctx context.Context, stack *schema.Stack, appName string, user schema.ZitadelUser) (string, error) {
	var app *schema.ZitadelApp
	for _, project := range stack.Services.Zitadel.Projects {
		for i := range project.Apps {
			if project.Apps[i].Name == appName {
				app = &project.Apps[i]
			}
		}
	}
	if app == nil {
		return "", fmt.Errorf("app %q is not declared under services.zitadel.projects", appName)
	}
	namespace := stack.Cluster.Namespace
	pats, err := c.clientset.CoreV1().Secrets(namespace).Get(ctx, zitadelPATSecretName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("read the ZITADEL login client PAT: %w", err)
	}
	apps, err := c.clientset.CoreV1().Secrets(namespace).Get(ctx, zitadelAppsSecretName, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("read the credentials of %s (run pyahu up): %w", appName, err)
	}
	clientID, secret := string(apps.Data[appName+".clientId"]), string(apps.Data[appName+".clientSecret"])
	if clientID == "" || secret == "" {
		return "", fmt.Errorf("no credentials for %s yet; run pyahu up", appName)
	}
	api, err := newZitadelAPI(stack, strings.TrimSpace(string(pats.Data[zitadelLoginClientPATKey])))
	if err != nil {
		return "", err
	}
	redirect := app.RedirectURIs[0]

	authorize := api.base + "/oauth/v2/authorize?" + url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirect},
		"response_type": {"code"},
		"scope":         {"openid profile email"},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, authorize, nil)
	if err != nil {
		return "", err
	}
	noRedirect := *api.client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", fmt.Errorf("start the authorization: %w", err)
	}
	_ = resp.Body.Close()
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || location.Query().Get("authRequest") == "" {
		return "", fmt.Errorf("ZITADEL did not start a login (status %d)", resp.StatusCode)
	}
	authRequest := location.Query().Get("authRequest")

	var session struct {
		SessionID    string `json:"sessionId"`
		SessionToken string `json:"sessionToken"`
	}
	if err := api.call(ctx, http.MethodPost, "/v2/sessions", map[string]any{
		"checks": map[string]any{
			"user":     map[string]any{"loginName": user.Username},
			"password": map[string]any{"password": user.Password},
		},
	}, &session); err != nil {
		return "", fmt.Errorf("sign in as %s: %w", user.Username, err)
	}
	var callback struct {
		CallbackURL string `json:"callbackUrl"`
	}
	if err := api.call(ctx, http.MethodPost, "/v2/oidc/auth_requests/"+url.PathEscape(authRequest), map[string]any{
		"session": map[string]any{"sessionId": session.SessionID, "sessionToken": session.SessionToken},
	}, &callback); err != nil {
		return "", err
	}
	back, err := url.Parse(callback.CallbackURL)
	if err != nil || back.Query().Get("code") == "" {
		return "", errors.New("ZITADEL returned no authorization code")
	}

	form := url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "redirect_uri": {redirect}}
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, api.base+"/oauth/v2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(secret))
	tokenResp, err := api.client.Do(tokenReq)
	if err != nil {
		return "", err
	}
	defer func() { _ = tokenResp.Body.Close() }()
	var token struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(tokenResp.Body, 1<<20)).Decode(&token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("token exchange failed: %s", token.Error)
	}
	return token.AccessToken, nil
}
