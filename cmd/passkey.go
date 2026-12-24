package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/tmptokens"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/labstack/echo/v5"
)

const passkeyTTL = 5 * time.Minute

type passkeyRegistration struct {
	name    string
	session *webauthn.SessionData
}

func initPasskeys(cfg *Config, urls *UrlConfig) *webauthn.WebAuthn {
	if !cfg.Security.EnablePasskeyLogin {
		return nil
	}

	u, err := url.Parse(urls.RootURL)
	if err != nil || u.Hostname() == "" {
		lo.Println("invalid root URL for passkey login")
		return nil
	}

	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" && (u.Scheme != "http" || host != "localhost") {
		lo.Println("passkey login requires HTTPS or localhost")
		return nil
	}

	w, err := webauthn.New(&webauthn.Config{
		RPID:          host,
		RPDisplayName: cfg.SiteName,
		RPOrigins:     []string{u.Scheme + "://" + u.Host},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
	})
	if err != nil {
		lo.Printf("error initializing passkey login: %v", err)
		return nil
	}

	return w
}

// BeginPasskeyLogin binds a discoverable login challenge to the login page nonce.
func (a *App) BeginPasskeyLogin(c *echo.Context) error {
	nonce := loginNonce(c)
	if nonce == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, a.i18n.T("users.invalidRequest"))
	}
	if !a.throttle.SetWithTTL("passkey:"+c.RealIP(), maxLoginAttemptsTTL, maxLoginAttemptsPerTTL) {
		return echo.NewHTTPError(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
	}

	opts, session, err := a.passkeys.BeginDiscoverableLogin()
	if err != nil {
		return err
	}
	tmptokens.Set("passkey:"+nonce, passkeyTTL, session)

	return c.JSON(http.StatusOK, okResp{opts.Response})
}

// BeginPasskeyRegistration issues a registration challenge for the current user.
func (a *App) BeginPasskeyRegistration(c *echo.Context) error {
	name, err := a.verifyPasskeyRequest(c)
	if err != nil {
		return err
	}
	if !strHasLen(name, 1, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "{users.passkeyName}"))
	}

	user := auth.GetUser(c)
	keys, err := a.core.GetPasskeys(user.ID)
	if err != nil {
		return err
	}

	exclude := make([]protocol.CredentialDescriptor, len(keys))
	for i, key := range keys {
		exclude[i] = protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: key.CredentialID}
	}
	opts, session, err := a.passkeys.BeginRegistration(auth.PasskeyUser{User: user}, webauthn.WithExclusions(exclude))
	if err != nil {
		return err
	}

	tmptokens.Set("passkey-register:"+strconv.Itoa(user.ID), passkeyTTL, passkeyRegistration{name, session})
	return c.JSON(http.StatusOK, okResp{opts.Response})
}

// CreatePasskey consumes the current user's registration challenge.
func (a *App) CreatePasskey(c *echo.Context) error {
	if !canManagePasskeys(c) {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	user := auth.GetUser(c)
	data, _ := tmptokens.Get("passkey-register:" + strconv.Itoa(user.ID))
	reg, ok := data.(passkeyRegistration)
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}

	key, err := a.passkeys.FinishRegistration(auth.PasskeyUser{User: user}, *reg.session, c.Request())
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.passkeyError"))
	}

	if err := a.core.CreatePasskey(user.ID, reg.name, key); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// DeletePasskey removes one passkey from the current user's profile.
func (a *App) DeletePasskey(c *echo.Context) error {
	if _, err := a.verifyPasskeyRequest(c); err != nil {
		return err
	}
	if err := a.core.DeletePasskey(auth.GetUser(c).ID, getID(c)); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// finishPasskeyLogin verifies the passkey assertion and logs the user in.
func (a *App) finishPasskeyLogin(c *echo.Context, credential string) error {
	invalid := echo.NewHTTPError(http.StatusUnauthorized, a.i18n.T("users.passkeyError"))
	nonce := loginNonce(c)
	if nonce == "" {
		return invalid
	}

	data, _ := tmptokens.Get("passkey:" + nonce)
	session, ok := data.(*webauthn.SessionData)
	if !ok {
		return invalid
	}

	assertion, err := protocol.ParseCredentialRequestResponseBytes([]byte(credential))
	if err != nil {
		return invalid
	}

	user, err := a.core.LoginPasskey(a.passkeys, *session, assertion)
	if err != nil {
		return err
	}

	// The passkey was verified with a biometric or PIN (UserVerification is mandatory).
	// Skip TOTP even if it's enabled as that satisfies the 2FA requirement.
	if err := a.auth.SaveSession(user, "", c); err != nil {
		return err
	}

	return c.Redirect(http.StatusFound, utils.SanitizeURI(c.FormValue("next")))
}

// verifyPasskeyRequest checks the current password before adding or removing a key.
func (a *App) verifyPasskeyRequest(c *echo.Context) (string, error) {
	if !canManagePasskeys(c) {
		return "", echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return "", err
	}

	if _, err := a.verifyPassword(auth.GetUser(c).Username, req.Password); err != nil {
		return "", err
	}

	return strings.TrimSpace(req.Name), nil
}

// canManagePasskeysOnly checks if the current user can manage passkeys.
func canManagePasskeys(c *echo.Context) bool {
	user := auth.GetUser(c)
	return user.Type == auth.UserTypeUser && user.PasswordLogin
}
