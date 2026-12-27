package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/i18n"
	"github.com/knadh/listmonk/internal/notifs"
	"github.com/knadh/listmonk/internal/tmptokens"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
	"github.com/pquerna/otp/totp"
	"github.com/zerodha/simplesessions/v3"
	"gopkg.in/volatiletech/null.v6"
)

const (
	maxLoginAttemptsPerTTL = 10

	passwordResetTTL = 30 * time.Minute
	twofaTokenTTL    = 5 * time.Minute
	totpSetupPrefix  = "totp-setup:"

	// Length of reset and 2FA auth tokens.
	tmpAuthTokenLen = 64
)

// identityRequest is used for reconfirming an action with either the
// existing password or a passkey.
type identityRequest struct {
	Password string          `json:"password"`
	Passkey  json.RawMessage `json:"passkey"`
}

type loginTpl struct {
	Title       string
	Description string

	NextURI          string
	Nonce            string
	PasswordEnabled  bool
	PasskeyEnabled   bool
	OIDCProvider     string
	OIDCProviderLogo string
	Error            string
}

type oidcState struct {
	Nonce string `json:"nonce"`
	Next  string `json:"next"`
}

type forgotPasswordTpl struct {
	Title       string
	Description string
	Error       string
}

type resetPasswordTpl struct {
	Title       string
	Description string
	Token       string
	Email       string
	Error       string
}

type twofaTpl struct {
	Title       string
	Description string
	Token       string
	NextURI     string
	Error       string
}

var (
	maxLoginAttemptsTTL = time.Minute

	oidcProviders = map[string]struct{}{
		"google.com":          {},
		"microsoftonline.com": {},
		"auth0.com":           {},
		"github.com":          {},
	}
)

// LoginPage renders the login page and handles the login form.
func (a *App) LoginPage(c *echo.Context) error {
	// Has the user been setup? Ideally EnablePasswordLogin scenario will never happen during
	// a regular first time setup, but the legacy TOML admin creds logic could lead here.
	a.Lock()
	needsUserSetup := a.needsUserSetup && a.cfg.Security.EnablePasswordLogin
	a.Unlock()

	// If another instance on the same DB has already completed the setup,
	// don't create a new user, verify against the DB before proceeding.
	if needsUserSetup {
		users, err := a.core.GetUsers(auth.UserTypeUser, "", 0, 0, "", "")
		if err != nil {
			return err
		}

		if len(users) > 0 {
			a.Lock()
			a.needsUserSetup = false
			a.Unlock()
			needsUserSetup = false
		}
	}

	if needsUserSetup {
		return a.LoginSetupPage(c)
	}

	// Process POST login request.
	var loginErr error
	if c.Request().Method == http.MethodPost {
		if credential := c.Request().PostFormValue("credential"); a.passkeys != nil && credential != "" {
			loginErr = a.finishPasskeyLogin(c, credential)
		} else if a.cfg.Security.EnablePasswordLogin {
			loginErr = a.doLogin(c)
		} else {
			return a.passwordLoginDisabled(c)
		}
		if loginErr == nil {
			return nil
		}

		if echo.StatusCode(loginErr) == http.StatusTooManyRequests {
			return loginErr
		}
	}

	// Render the page, with or without POST.
	return a.renderLoginPage(c, loginErr)
}

// LoginSetupPage renders the first time user login page and handles the login form.
func (a *App) LoginSetupPage(c *echo.Context) error {
	// Process POST login request.
	var loginErr error
	if c.Request().Method == http.MethodPost {
		loginErr = a.doFirstTimeSetup(c)
		if loginErr == nil {
			a.Lock()
			a.needsUserSetup = false
			a.Unlock()
			return c.Redirect(http.StatusFound, a.loginNext(c.FormValue("next")))
		}
	}

	// Render the page, with or without POST.
	return a.renderLoginSetupPage(c, loginErr)
}

// TwofaPage renders the 2FA verification page and handles the 2FA form submission.
func (a *App) TwofaPage(c *echo.Context) error {
	if !a.cfg.Security.EnablePasswordLogin {
		return a.passwordLoginDisabled(c)
	}

	var token, next string

	if c.Request().Method == http.MethodPost {
		token = strings.TrimSpace(c.FormValue("token"))
		next = a.loginNext(c.FormValue("next"))
	} else {
		token = strings.TrimSpace(c.QueryParam("token"))
		next = a.loginNext(c.QueryParam("next"))
	}

	// If there's no token, redirect.
	if len(token) < tmpAuthTokenLen {
		return c.Redirect(http.StatusFound, a.urlCfg.URI(uriAdmin))
	}

	// Validate the 2FA temp token.
	data, err := tmptokens.Check(token)
	if err != nil {
		return c.Redirect(http.StatusFound, a.urlCfg.URI(uriAdmin))
	}

	userID, ok := data.(int)
	if !ok {
		return a.renderTwofaPage(c, token, next, a.i18n.T("users.invalidRequest"))
	}

	// Process the 2FA verification POST request.
	if c.Request().Method == http.MethodPost {
		return a.doTwofaVerify(c, token, userID, next)
	}

	// Render the 2FA verification page.
	return a.renderTwofaPage(c, token, next, "")
}

// Logout logs a user out.
func (a *App) Logout(c *echo.Context) error {
	sess, ok := c.Get(auth.SessionKey).(*simplesessions.Session)
	if !ok {
		return auth.ErrPermDenied
	}

	token, err := sess.String(sess.Get("oidc_token"))
	if err != nil {
		a.log.Printf("error reading OIDC session token: %v", err)
	}

	// Delete the session from the DB and cookie.
	if err := sess.Destroy(); err != nil {
		return err
	}
	a.audit(c, "auth.logout", nil)

	// There might be an OIDC logout URL to redirect to.
	var logoutURL string
	if err == nil && token != "" {
		logoutURL, err = a.auth.GetOIDCLogoutURL(token, a.urlCfg.RootURL+uriAdmin+"/login")
		if err != nil {
			a.log.Printf("error getting OIDC logout URL: %v", err)
		}
	}

	return c.JSON(http.StatusOK, struct {
		okResp
		RedirectURL null.String `json:"redirect_url"`
	}{okResp{true}, null.NewString(logoutURL, logoutURL != "")})
}

// OIDCLogin initializes an OIDC request and redirects to the OIDC provider for login.
func (a *App) OIDCLogin(c *echo.Context) error {
	nonce := loginNonce(c)
	if nonce == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, a.i18n.T("users.invalidRequest"))
	}

	// Sanitize the URL and make it relative.
	next := a.loginNext(c.FormValue("next"))

	// Preparethe OIDC payload to send to the provider.
	state := oidcState{Nonce: nonce, Next: next}

	b, err := json.Marshal(state)
	if err != nil {
		a.log.Printf("error marshalling OIDC state: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	authURL, codeVerifier := a.auth.GetOIDCAuthURL(base64.URLEncoding.EncodeToString(b), nonce)

	if authURL == "" {
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Store the verifier for the callback, or clear a stale cookie if PKCE is disabled.
	a.setOIDCVerifierCookie(c, codeVerifier)

	// Redirect to the external OIDC provider.
	return c.Redirect(http.StatusFound, authURL)
}

// setOIDCVerifierCookie stores the PKCE verifier or deletes it if it's empty.
func (a *App) setOIDCVerifierCookie(c *echo.Context, verifier string) {
	ck := &http.Cookie{
		Name:     "oidc_code_verifier",
		Value:    verifier,
		HttpOnly: true,
		Secure:   strings.HasPrefix(a.urlCfg.RootURL, "https://"),
		Path:     a.urlCfg.URI("/"),
		SameSite: http.SameSiteLaxMode,
	}

	if verifier == "" {
		ck.MaxAge = -1
	}

	c.SetCookie(ck)
}

// OIDCFinish receives the redirect callback from the OIDC provider and completes the handshake.
func (a *App) OIDCFinish(c *echo.Context) error {
	// Verify that the request actually originated from the login request (which sets the nonce value).
	nonce, err := c.Cookie("nonce")
	if err != nil || nonce.Value == "" {
		return a.renderLoginPage(c, echo.NewHTTPError(http.StatusUnauthorized, a.i18n.T("users.invalidRequest")))
	}

	// Get the PKCE code verifier set on the login request, if any, and clear it as it's single-use.
	codeVerifier := ""
	if ck, err := c.Cookie("oidc_code_verifier"); err == nil {
		codeVerifier = ck.Value
		a.setOIDCVerifierCookie(c, "")
	}

	// Validate the OIDC token.
	oidcToken, claims, err := a.auth.ExchangeOIDCToken(c.Request().URL.Query().Get("code"), nonce.Value, codeVerifier)
	if err != nil {
		return a.renderLoginPage(c, err)
	}

	// Validate the state.
	var state oidcState
	stateB, err := base64.URLEncoding.DecodeString(c.QueryParam("state"))
	if err != nil {
		a.log.Printf("error decoding OIDC state: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}
	if err := json.Unmarshal(stateB, &state); err != nil {
		a.log.Printf("error unmarshalling OIDC state: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}
	if state.Nonce != nonce.Value {
		return a.renderLoginPage(c, echo.NewHTTPError(http.StatusUnauthorized, a.i18n.T("users.invalidRequest")))
	}

	// Validate e-mail from the claim.
	email := strings.TrimSpace(claims.Email)
	if email == "" {
		return a.renderLoginPage(c, errors.New(a.i18n.Ts("globals.messages.invalidFields", "name", "email")))
	}
	em, err := mail.ParseAddress(email)
	if err != nil {
		return a.renderLoginPage(c, err)
	}
	email = strings.ToLower(em.Address)
	claims.Email = email

	// Get the user by e-mail received from OIDC.
	user, userErr := a.core.GetUser(0, "", email)
	if userErr != nil {
		// If the user doesn't exist, and auto-creation is enabled, create a new user.
		if httpErr, ok := userErr.(*echo.HTTPError); ok && httpErr.Code == http.StatusNotFound && a.cfg.Security.OIDC.AutoCreateUsers {
			u, err := a.createOIDCUser(claims, c)
			if err != nil {
				return a.renderLoginPage(c, err)
			}
			user = u
			a.auditUser(c, user, "user.created", userLogMeta(user))
			userErr = nil
		} else {
			return a.renderLoginPage(c, userErr)
		}
	}

	// Disallow disabled users from logging in via OIDC.
	if user.Status != auth.UserStatusEnabled {
		return a.renderLoginPage(c, echo.NewHTTPError(http.StatusForbidden, a.i18n.T("users.invalidLogin")))
	}

	// Sync the roles from claims.
	if a.cfg.Security.OIDC.AutoSyncRoles {
		userRoleID, listRoleID := resolveOIDCRoles(claims.RawClaims, a.cfg.Security.OIDC.Roles, a.cfg.Security.OIDC.DefaultUserRoleID, a.cfg.Security.OIDC.DefaultListRoleID)
		prev := user
		user.UserRoleID = userRoleID
		user.ListRoleID = nil
		if listRoleID > 0 {
			user.ListRoleID = &listRoleID
		}

		user.Password = null.String{}
		user, err = a.core.UpdateUser(user.ID, user)
		if err != nil {
			return a.renderLoginPage(c, err)
		}
		if prev.UserRole.ID != user.UserRole.ID || !sameListRole(prev.ListRoleID, user.ListRoleID) {
			meta := userLogMeta(user)
			meta["previous_user_role_id"] = prev.UserRole.ID
			meta["previous_list_role_id"] = prev.ListRoleID
			meta["method"] = auth.LoginOIDC
			a.auditUser(c, user, "user.updated", meta)
		}
	}

	// Update the user login state (avatar, logged in date) in the DB.
	if err := a.core.UpdateUserLogin(user.ID, claims.Picture); err != nil {
		return a.renderLoginPage(c, err)
	}

	// Set the session in the DB and cookie.
	if err := a.auth.SaveSession(user, auth.LoginOIDC, oidcToken, c); err != nil {
		return a.renderLoginPage(c, err)
	}
	a.auditUser(c, user, "auth.login", models.JSON{"method": auth.LoginOIDC})

	// Redirect to the next page.
	return c.Redirect(http.StatusFound, a.loginNext(state.Next))
}

// ForgotPage renders the forgot password page and handles the forgot password form.
func (a *App) ForgotPage(c *echo.Context) error {
	if !a.cfg.Security.EnablePasswordLogin {
		return a.passwordLoginDisabled(c)
	}

	// Process the forgot password request.
	if c.Request().Method == http.MethodPost {
		return a.doForgotPassword(c)
	}

	// Render the forgot page.
	out := forgotPasswordTpl{Title: a.i18n.T("users.forgotPassword")}
	return c.Render(http.StatusOK, "admin-forgot-password", out)
}

// ResetPage renders the reset password page and handles the reset password form.
func (a *App) ResetPage(c *echo.Context) error {
	if !a.cfg.Security.EnablePasswordLogin {
		return a.passwordLoginDisabled(c)
	}

	var (
		token = strings.TrimSpace(c.QueryParam("token"))
		email = strings.ToLower(strings.TrimSpace(c.QueryParam("email")))
	)

	// Validate token and email (don't delete it yet, as we may need it for POST).
	if !tmptokens.Match(email, token, false) {
		return c.Render(http.StatusBadRequest, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.invalidResetLink")))
	}

	user, err := a.core.GetUser(0, "", email)
	if err != nil {
		return c.Render(http.StatusBadRequest, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.invalidResetLink")))
	}
	if !canResetPassword(user) {
		return c.Render(http.StatusForbidden, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.invalidLogin")))
	}

	// Process the reset password request form with the new passwords.
	if c.Request().Method == http.MethodPost {
		return a.doResetPassword(c, token, user)
	}

	// Render the reset password form for GET request.
	return a.renderResetPasswordPage(c, token, email, "")
}

// loginNext resolves the login destination once, including across 2FA and OIDC.
func (a *App) loginNext(raw string) string {
	next := utils.SanitizeURI(raw)
	p, _, _ := strings.Cut(next, "?")
	if p == "/" || p == a.urlCfg.RootPath {
		return a.urlCfg.URI(uriAdmin)
	}

	// At an /admin mount, only /admin/admin/... is already prefixed.
	prefix := a.urlCfg.RootPath
	if prefix == uriAdmin {
		prefix = a.urlCfg.URI(uriAdmin)
	}
	if p == prefix || strings.HasPrefix(p, prefix+"/") {
		return next
	}

	return a.urlCfg.URI(next)
}

// renderLoginPage renders the login page and handles the login form.
func (a *App) renderLoginPage(c *echo.Context, loginErr error) error {
	next := a.loginNext(c.FormValue("next"))

	var (
		oidcProviderName = ""
		oidcLogo         = ""
	)
	if a.cfg.Security.OIDC.Enabled {
		// Defaults.
		oidcProviderName = a.cfg.Security.OIDC.ProviderName
		oidcLogo = "oidc.png"

		u, err := url.Parse(a.cfg.Security.OIDC.ProviderURL)
		if err == nil {
			h := strings.Split(u.Hostname(), ".")

			// Get the last two h for the root domain
			prov := ""
			if len(h) >= 2 {
				prov = h[len(h)-2] + "." + h[len(h)-1]
			} else {
				prov = u.Hostname()
			}

			if oidcProviderName == "" {
				oidcProviderName = prov
			}

			// Lookup the logo in the known providers map.
			if _, ok := oidcProviders[prov]; ok {
				oidcLogo = prov + ".png"
			}
		}
	}

	out := loginTpl{
		Title:            a.i18n.T("globals.buttons.login"),
		PasswordEnabled:  a.cfg.Security.EnablePasswordLogin,
		PasskeyEnabled:   a.passkeys != nil,
		OIDCProvider:     oidcProviderName,
		OIDCProviderLogo: oidcLogo,
		NextURI:          next,
	}

	// If there was an error in the previous state (POST request), set it to render in the template.
	if loginErr != nil {
		if e, ok := loginErr.(*echo.HTTPError); ok {
			out.Error = e.Message
		} else {
			out.Error = loginErr.Error()
		}
	}

	// Generate and set a nonce for preventing CSRF requests that will be validated in the subsequent requests.
	nonce, err := utils.GenerateRandomString(16)
	if err != nil {
		a.log.Printf("error generating login nonce: %v", err)
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.internalError"))
	}
	c.SetCookie(&http.Cookie{
		Name:     "nonce",
		Value:    nonce,
		HttpOnly: true,
		Secure:   strings.HasPrefix(a.urlCfg.RootURL, "https://"),
		Path:     a.urlCfg.URI("/"),
		SameSite: http.SameSiteLaxMode,
	})
	out.Nonce = nonce

	// Render the login page.
	return c.Render(http.StatusOK, "admin-login", out)
}

// renderLoginSetupPage renders the first time user setup page.
func (a *App) renderLoginSetupPage(c *echo.Context, loginErr error) error {
	next := a.loginNext(c.FormValue("next"))

	out := loginTpl{
		Title:   a.i18n.T("globals.buttons.login"),
		NextURI: next,
	}

	// If there was an error in the previous state (POST request), set it to render in the template.
	if loginErr != nil {
		if e, ok := loginErr.(*echo.HTTPError); ok {
			out.Error = e.Message
		} else {
			out.Error = loginErr.Error()
		}
	}

	return c.Render(http.StatusOK, "admin-login-setup", out)
}

// createOIDCUser creates a new user in the DB with the OIDC claims.
func (a *App) createOIDCUser(claims auth.OIDCclaim, c *echo.Context) (auth.User, error) {
	name := claims.Name
	if name == "" {
		name = strings.TrimSpace(claims.PreferredUsername)
	}
	if name == "" {
		name = strings.Split(claims.Email, "@")[0]
	}

	userRoleID, claimListRoleID := resolveOIDCRoles(
		claims.RawClaims,
		a.cfg.Security.OIDC.Roles,
		a.cfg.Security.OIDC.DefaultUserRoleID,
		a.cfg.Security.OIDC.DefaultListRoleID,
	)

	var listRoleID *int
	if claimListRoleID > 0 {
		listRoleID = &claimListRoleID
	}

	user, err := a.core.CreateUser(auth.User{
		Type:          auth.UserTypeUser,
		HasPassword:   false,
		PasswordLogin: false,
		Username:      claims.Email,
		Name:          name,
		Email:         null.NewString(claims.Email, true),
		UserRoleID:    userRoleID,
		ListRoleID:    listRoleID,
		Status:        auth.UserStatusEnabled,
	})

	return user, err
}

func sameListRole(a, b *int) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// doLogin logs a user in with a username and password.
func (a *App) doLogin(c *echo.Context) error {
	var (
		startTime = time.Now()
		username  = strings.TrimSpace(c.FormValue("username"))
		password  = strings.TrimSpace(c.FormValue("password"))
	)

	// Ensure timing mitigation is applied regardless of early returns
	defer func() {
		if elapsed := time.Since(startTime).Milliseconds(); elapsed < 100 {
			time.Sleep(time.Duration(100-elapsed) * time.Millisecond)
		}
	}()

	if !strHasLen(username, 3, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}
	if !strHasLen(password, 8, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
	}

	user, err := a.verifyPassword(username, password)
	if err != nil {
		return err
	}

	return a.finishPasswordLogin(c, user, c.FormValue("next"))
}

// verifyPassword shares the login attempt limit with password checks on the profile.
func (a *App) verifyPassword(username, password string) (auth.User, error) {
	if !a.throttle.SetWithTTL("login:"+username, maxLoginAttemptsTTL, maxLoginAttemptsPerTTL) {
		return auth.User{}, echo.NewHTTPError(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
	}

	return a.core.LoginUser(username, password)
}

// verifyIdentity reconfirms the current user before changing passkeys or TOTP.
func (a *App) verifyIdentity(c *echo.Context, req identityRequest) (err error) {
	defer func() {
		if err != nil {
			a.audit(c, "credentials.verification_failed", models.JSON{"action": c.Path()})
		}
	}()
	user := auth.GetUser(c)
	if !canManageTwofa(user) {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	if len(req.Passkey) == 0 {
		_, err := a.verifyPassword(user.Username, req.Password)

		return err
	}

	// The challenge is only valid if passkeys are enabled (BeginPasskeyVerify).
	var (
		invalid = echo.NewHTTPError(http.StatusForbidden, a.i18n.T("users.passkeyError"))
		data, _ = tmptokens.Get(passkeyVerifyPrefix + auth.GetSessionID(c))
	)
	sess, ok := data.(*webauthn.SessionData)
	if !ok {
		return invalid
	}

	assertion, err := protocol.ParseCredentialRequestResponseBytes(req.Passkey)
	if err != nil {
		return invalid
	}

	return a.core.VerifyPasskey(a.passkeys, *sess, assertion, user.ID)
}

// finishPasswordLogin handles the last step after a password has been auth'd.
// If 2FA is enabled, that's prompted, otherwise, the session is set and the user
// is redirected to the next page.
func (a *App) finishPasswordLogin(c *echo.Context, user auth.User, next string) error {
	next = a.loginNext(next)

	// If TOTP is enabled for the user, create a temp token and redirect to the 2FA page.
	if user.TwofaType == models.TwofaTypeTOTP {
		// Generate a random token.
		token, err := generateRandomString(tmpAuthTokenLen)
		if err != nil {
			a.log.Printf("error generating 2FA token: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
		}

		// Set the token.
		tmptokens.Set(token, twofaTokenTTL, user.ID)

		// Redirect to 2FA page.
		return c.Redirect(http.StatusFound, fmt.Sprintf("%s/login/twofa?token=%s&next=%s", a.urlCfg.URI(uriAdmin), token, url.QueryEscape(next)))
	}

	// When only a passkey is enrolled, a password (including a reset) cannot satisfy 2FA.
	if a.isTwofaMandatory(user) && a.hasTwofa(user) {
		a.auditUser(c, user, "auth.login_failed", models.JSON{"method": auth.LoginPassword})
		return a.renderLoginPage(c, errors.New(a.i18n.T("users.loginPasskey")))
	}

	// Set the session in the DB and cookie.
	if err := a.auth.SaveSession(user, auth.LoginPassword, "", c); err != nil {
		return err
	}
	a.auditUser(c, user, "auth.login", models.JSON{"method": auth.LoginPassword})

	return c.Redirect(http.StatusFound, next)
}

// doFirstTimeSetup sets a user up for the first time.
func (a *App) doFirstTimeSetup(c *echo.Context) error {
	var (
		email     = strings.TrimSpace(c.FormValue("email"))
		username  = strings.TrimSpace(c.FormValue("username"))
		password  = strings.TrimSpace(c.FormValue("password"))
		password2 = strings.TrimSpace(c.FormValue("password2"))
	)
	if !utils.ValidateEmail(email) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "email"))
	}
	if !strHasLen(username, 3, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}
	if !strHasLen(password, 8, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
	}
	if password != password2 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.passwordMismatch"))
	}

	// Create the default "Super Admin" with all permissions if it doesn't exist.
	if _, err := a.core.GetRole(auth.SuperAdminRoleID); err != nil {
		r := auth.Role{
			Type: auth.RoleTypeUser,
			Name: null.NewString("Super Admin", true),
		}
		for p := range a.cfg.Permissions {
			r.Permissions = append(r.Permissions, p)
		}

		// Create the role in the DB.
		if _, err := a.core.CreateRole(r); err != nil {
			return err
		}
	}

	// Create the super admin user in the DB.
	u := auth.User{
		Type:          auth.UserTypeUser,
		HasPassword:   true,
		PasswordLogin: true,
		Username:      username,
		Name:          username,
		Password:      null.NewString(password, true),
		Email:         null.NewString(email, true),
		UserRoleID:    auth.SuperAdminRoleID,
		Status:        auth.UserStatusEnabled,
	}
	created, err := a.core.CreateUser(u)
	if err != nil {
		return err
	}
	a.auditUser(c, created, "user.created", userLogMeta(created))

	// Log the user in directly.
	user, err := a.core.LoginUser(username, password)
	if err != nil {
		return err
	}

	// Set the session in the DB and cookie.
	if err := a.auth.SaveSession(user, auth.LoginPassword, "", c); err != nil {
		return err
	}
	a.auditUser(c, user, "auth.login", models.JSON{"method": auth.LoginPassword})

	return nil
}

// renderResetPasswordPage renders the reset password page.
func (a *App) renderResetPasswordPage(c *echo.Context, token, email, errMsg string) error {
	out := resetPasswordTpl{
		Title: a.i18n.T("users.resetPassword"),
		Token: token,
		Email: email,
		Error: errMsg,
	}
	return c.Render(http.StatusOK, "admin-reset-password", out)
}

// doForgotPassword handles the forgot password form submission.
func (a *App) doForgotPassword(c *echo.Context) error {
	var (
		email = strings.ToLower(strings.TrimSpace(c.FormValue("email")))
	)

	// Validate email format.
	if !utils.ValidateEmail(email) {
		return c.Render(http.StatusOK, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.resetLinkSent")))
	}

	// Give the same response for unknown and ineligible accounts to prevent enumeration.
	user, err := a.core.GetUser(0, "", email)
	if err != nil || !canResetPassword(user) {
		return c.Render(http.StatusOK, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.resetLinkSent")))
	}

	// Generate a random token.
	token, err := generateRandomString(tmpAuthTokenLen)
	if err != nil {
		a.log.Printf("error generating reset token: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Preserve pending reset links and their original expiry on repeat requests.
	token = tmptokens.SetNX(email, passwordResetTTL, token).(string)

	// Prepare the reset URL.
	resetURL := fmt.Sprintf("%s/admin/reset?token=%s&email=%s", a.urlCfg.RootURL, token, url.QueryEscape(email))

	// Prepare the email.
	var msg bytes.Buffer
	data := struct {
		ResetURL  string
		IP        string
		UserAgent string
		L         *i18n.I18n
	}{
		ResetURL:  resetURL,
		IP:        c.RealIP(),
		UserAgent: c.Request().UserAgent(),
		L:         a.i18n,
	}

	// Render the email template.
	if err := notifs.Tpls.ExecuteTemplate(&msg, notifs.TplForgotPassword, data); err != nil {
		a.log.Printf("error compiling notification template '%s': %v", notifs.TplForgotPassword, err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	subject, body := notifs.GetTplSubject(a.i18n.T("email.forgotPassword.subject"), msg.Bytes())

	// Send the email.
	if err := a.emailMsgr.Push(models.Message{
		From:    a.cfg.FromEmail,
		To:      []string{email},
		Subject: subject,
		Body:    body,
	}); err != nil {
		a.log.Printf("error sending reset email: %s", err)
	}

	// Show the success e-mail nonetheless to prevent e-mail enumeration.
	return c.Render(http.StatusOK, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.resetLinkSent")))
}

// doResetPassword handles the reset password form submission.
func (a *App) doResetPassword(c *echo.Context, token string, user auth.User) error {
	var (
		email     = user.Email.String
		password  = c.FormValue("password")
		password2 = c.FormValue("password2")
	)

	// Validate password.
	if !strHasLen(password, 8, stdInputMaxLen) {
		return a.renderResetPasswordPage(c, token, email, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
	}
	if password != password2 {
		return a.renderResetPasswordPage(c, token, email, a.i18n.T("users.passwordMismatch"))
	}

	// Atomically consume only the matching token.
	if !tmptokens.Match(email, token, true) {
		return c.Render(http.StatusBadRequest, tplMessage, makeMsgTpl(a.i18n.T("users.resetPassword"), "", a.i18n.T("users.invalidResetLink")))
	}

	user.Password = null.NewString(password, true)
	if _, err := a.core.UpdateUserProfile(user.ID, user); err != nil {
		a.log.Printf("error updating user password: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	a.auditUser(c, user, "auth.password_reset", nil)

	// Invalidate pending links and all existing sessions after password reset.
	deleteRecoveryTokens(user.ID, email)
	if err := a.core.DeleteUserSessions(user.ID, ""); err != nil {
		a.log.Printf("error destroying sessions after password reset for user_id=%d: %v", user.ID, err)
	}

	return a.finishPasswordLogin(c, user, uriAdmin)
}

// renderTwofaPage renders the 2FA verification page.
func (a *App) renderTwofaPage(c *echo.Context, token, next, errMsg string) error {
	out := twofaTpl{
		Title:       a.i18n.T("users.twoFA"),
		Description: "",
		Token:       token,
		NextURI:     next,
		Error:       errMsg,
	}
	return c.Render(http.StatusOK, "admin-twofa", out)
}

// doTwofaVerify handles the 2FA verification form submission.
func (a *App) doTwofaVerify(c *echo.Context, token string, userID int, next string) error {
	// Share a budget across all login tokens for this user. Only requests with a
	// valid password-authenticated token reach here. New logins do not reset it.
	attemptKey := fmt.Sprintf("twofa-attempts:%d", userID)
	tmptokens.SetNX(attemptKey, twofaTokenTTL, nil)
	if _, err := tmptokens.Check(attemptKey); err != nil {
		return echo.NewHTTPError(http.StatusTooManyRequests, a.i18n.T("globals.messages.invalidValue"))
	}

	totpCode := strings.TrimSpace(c.FormValue("totp_code"))

	// Get the user.
	user, err := a.core.GetUser(userID, "", "")
	if err != nil {
		return a.renderTwofaPage(c, token, next, a.i18n.T("users.invalidRequest"))
	}

	// Verify that TOTP is actually enabled for the user.
	if user.TwofaType != models.TwofaTypeTOTP {
		return a.renderTwofaPage(c, token, next, a.i18n.T("users.totpNotEnabled"))
	}

	// Verify the TOTP code.
	valid := strHasLen(totpCode, 6, 6) && totp.Validate(totpCode, user.TwofaKey.String)
	if !valid {
		a.auditUser(c, user, "auth.login_failed", models.JSON{"method": auth.LoginTOTP})
		return a.renderTwofaPage(c, token, next, a.i18n.T("globals.messages.invalidValue"))
	}

	// Invalidate the token atomically to prevent concurrency/replay.
	if _, err := tmptokens.Get(token); err != nil {
		return c.Redirect(http.StatusFound, a.urlCfg.URI(uriAdmin))
	}

	if err := a.auth.SaveSession(user, auth.LoginTOTP, "", c); err != nil {
		return err
	}
	a.auditUser(c, user, "auth.login", models.JSON{"method": auth.LoginTOTP})

	// Redirect to the next page.
	return c.Redirect(http.StatusFound, next)
}

// GenerateTOTPQR generates a TOTP QR code for a user to scan with their authenticator app.
func (a *App) GenerateTOTPQR(c *echo.Context) error {
	u := auth.GetUser(c)

	// Generate a new TOTP key.
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      a.cfg.SiteName,
		AccountName: u.Email.String,
	})
	if err != nil {
		a.log.Printf("error generating TOTP key: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Convert the TOTP key to a QR code image.
	img, err := key.Image(200, 200)
	if err != nil {
		a.log.Printf("error generating QR code: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Encode the QR code as a PNG and return it as base64.
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		a.log.Printf("error encoding QR code: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Ensure that TOTP setup is tied to this session only.
	tmptokens.Set(totpSetupPrefix+auth.GetSessionID(c), twofaTokenTTL, key.Secret())
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, okResp{struct {
		Secret string `json:"secret"`
		QR     string `json:"qr"`
	}{
		Secret: key.Secret(),
		QR:     base64.StdEncoding.EncodeToString(buf.Bytes()),
	}})
}

// isTwofaMandatory checks if 2FA is mandatory for the user.
func (a *App) isTwofaMandatory(u auth.User) bool {
	m := a.cfg.Security.MandatoryTwoFA
	if !m.Enabled || !canManageTwofa(u) {
		return false
	}

	// No roles means all roles.
	return len(m.UserRoles) == 0 || slices.Contains(m.UserRoles, u.UserRole.ID)
}

// hasTwofa reports whether the account has a usable second factor.
func (a *App) hasTwofa(u auth.User) bool {
	return u.TwofaType == models.TwofaTypeTOTP || (a.passkeys != nil && u.HasPasskey)
}

// twofaPending reports whether the session's user has to set up mandatory 2FA.
// OIDC sessions are exempt as the provider is responsible for MFA.
func (a *App) twofaPending(c *echo.Context) bool {
	u := auth.GetUser(c)
	if !a.isTwofaMandatory(u) || a.hasTwofa(u) {
		return false
	}

	sess, ok := c.Get(auth.SessionKey).(*simplesessions.Session)
	if !ok {
		return true
	}
	token, _ := sess.String(sess.Get("oidc_token"))
	return token == ""
}

func (a *App) passwordLoginDisabled(c *echo.Context) error {
	return c.Render(http.StatusForbidden, tplMessage, makeMsgTpl(a.i18n.T("globals.buttons.login"), "", a.i18n.T("users.passwordLoginDisabled")))
}

// resolveOIDCRoles applies the first matching mapping, retaining defaults for omitted roles.
func resolveOIDCRoles(claims map[string]json.RawMessage, roles []models.OIDCRoleMapping, userRoleID, listRoleID int) (int, int) {
	for _, m := range roles {
		if !oidcClaimMatches(claims[m.Claim], m.Match) {
			continue
		}

		if m.UserRoleID != nil {
			userRoleID = *m.UserRoleID
		}

		if m.ListRoleID != nil {
			listRoleID = *m.ListRoleID
		}

		break
	}

	return userRoleID, listRoleID
}

// oidcClaimMatches accepts only strings and arrays containing exclusively strings.
func oidcClaimMatches(raw json.RawMessage, expected string) bool {
	var claim any
	if err := json.Unmarshal(raw, &claim); err != nil {
		return false
	}

	switch v := claim.(type) {
	case string:
		return v == expected
	case []any:
		matched := false
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return false
			}
			matched = matched || s == expected
		}

		return matched
	}

	return false
}

// validateOIDCRoles checks mapping fields and references to each role type.
func validateOIDCRoles(roles []models.OIDCRoleMapping, userRoles []auth.Role, listRoles []auth.ListRole) error {
	for i, m := range roles {
		var msg string
		switch {
		case m.Claim == "":
			msg = "claim is required"
		case m.Match == "":
			msg = "match is required"
		case m.UserRoleID != nil && !slices.ContainsFunc(userRoles, func(r auth.Role) bool { return r.ID == *m.UserRoleID }):
			msg = fmt.Sprintf("user role ID %d does not exist", *m.UserRoleID)
		case m.ListRoleID != nil && !slices.ContainsFunc(listRoles, func(r auth.ListRole) bool { return r.ID == *m.ListRoleID }):
			msg = fmt.Sprintf("list role ID %d does not exist", *m.ListRoleID)
		}

		if msg != "" {
			return fmt.Errorf("OIDC role mapping %d: %s", i+1, msg)
		}
	}

	return nil
}

// validateOIDCSettings checks defaults even when automatic user creation is disabled.
func validateOIDCSettings(set models.Settings, userRoles []auth.Role, listRoles []auth.ListRole) error {
	o := set.OIDC
	if o.AutoCreateUsers || o.AutoSyncRoles || o.DefaultUserRoleID.Valid {
		if !o.DefaultUserRoleID.Valid || !slices.ContainsFunc(userRoles, func(r auth.Role) bool { return r.ID == o.DefaultUserRoleID.Int }) {
			return fmt.Errorf("OIDC default user role ID %d does not exist", o.DefaultUserRoleID.Int)
		}
	}
	if o.DefaultListRoleID.Valid && !slices.ContainsFunc(listRoles, func(r auth.ListRole) bool { return r.ID == o.DefaultListRoleID.Int }) {
		return fmt.Errorf("OIDC default list role ID %d does not exist", o.DefaultListRoleID.Int)
	}
	return validateOIDCRoles(o.Roles, userRoles, listRoles)
}

// canManageTwofa checks if the current user can manage TOTP and passkeys.
func canManageTwofa(u auth.User) bool {
	return u.Type == auth.UserTypeUser && u.PasswordLogin
}

func canResetPassword(u auth.User) bool {
	return u.Status == auth.UserStatusEnabled && u.Type == auth.UserTypeUser && u.PasswordLogin
}

// loginNonce verifies that the request really came from the login form.
func loginNonce(c *echo.Context) string {
	nonce, err := c.Cookie("nonce")
	if err != nil || nonce.Value == "" || nonce.Value != c.Request().PostFormValue("nonce") {
		return ""
	}

	return nonce.Value
}
