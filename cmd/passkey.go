package main

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/tmptokens"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
)

const (
	passkeyTTL          = 5 * time.Minute
	passkeyVerifyPrefix = "passkey-verify:"
)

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
	var req struct {
		identityRequest
		Name string `json:"name"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := a.verifyIdentity(c, req.identityRequest); err != nil {
		return err
	}

	name := strings.TrimSpace(req.Name)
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

	tmptokens.Set("passkey-register:"+auth.GetSessionID(c), passkeyTTL, passkeyRegistration{name, session})
	return c.JSON(http.StatusOK, okResp{opts.Response})
}

// BeginPasskeyVerify issues a challenge for the current user to reconfirm their identity.
func (a *App) BeginPasskeyVerify(c *echo.Context) error {
	user := auth.GetUser(c)
	if !canManageTwofa(user) {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	if !a.throttle.SetWithTTL(passkeyVerifyPrefix+user.Username, maxLoginAttemptsTTL, maxLoginAttemptsPerTTL) {
		return echo.NewHTTPError(http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
	}

	opts, session, err := a.passkeys.BeginDiscoverableLogin()
	if err != nil {
		return err
	}
	tmptokens.Set(passkeyVerifyPrefix+auth.GetSessionID(c), passkeyTTL, session)

	return c.JSON(http.StatusOK, okResp{opts.Response})
}

// CreatePasskey consumes the current user's registration challenge.
func (a *App) CreatePasskey(c *echo.Context) error {
	user := auth.GetUser(c)
	if !canManageTwofa(user) {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	data, _ := tmptokens.Get("passkey-register:" + auth.GetSessionID(c))
	reg, ok := data.(passkeyRegistration)
	if !ok {
		a.audit(c, "credentials.verification_failed", models.JSON{"action": c.Path(), "method": auth.LoginPasskey})
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}

	key, err := a.passkeys.FinishRegistration(auth.PasskeyUser{User: user}, *reg.session, c.Request())
	if err != nil {
		a.audit(c, "credentials.verification_failed", models.JSON{"action": c.Path(), "method": auth.LoginPasskey})
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.passkeyError"))
	}

	if err := a.core.CreatePasskey(user.ID, reg.name, key); err != nil {
		return err
	}
	a.audit(c, "credentials.passkey_added", models.JSON{"name": reg.name})

	return a.finishTwofaChange(c)
}

// DeletePasskey removes one passkey from the current user's profile.
func (a *App) DeletePasskey(c *echo.Context) error {
	var req identityRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	if err := a.verifyIdentity(c, req); err != nil {
		return err
	}
	user := auth.GetUser(c)
	keepOne := a.isTwofaMandatory(user) && user.TwofaType != models.TwofaTypeTOTP
	if err := a.core.DeletePasskey(user.ID, getID(c), keepOne); err != nil {
		return err
	}
	a.audit(c, "credentials.passkey_removed", models.JSON{"id": getID(c)})

	return a.finishTwofaChange(c)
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
	if err := a.auth.SaveSession(user, auth.LoginPasskey, "", c); err != nil {
		return err
	}
	a.auditUser(c, user, "auth.login", models.JSON{"method": auth.LoginPasskey})

	return c.Redirect(http.StatusFound, utils.SanitizeURI(c.FormValue("next")))
}
