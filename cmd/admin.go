package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"syscall"
	"time"

	"github.com/knadh/listmonk/internal/captcha"
	"github.com/labstack/echo/v5"
	null "gopkg.in/volatiletech/null.v6"
)

type serverConfig struct {
	RootURL            string   `json:"root_url"`
	RootPath           string   `json:"root_path"`
	FromEmail          string   `json:"from_email"`
	FromEmails         []string `json:"from_emails"`
	PublicSubscription struct {
		Enabled          bool        `json:"enabled"`
		CaptchaEnabled   bool        `json:"captcha_enabled"`
		CaptchaProvider  null.String `json:"captcha_provider"`
		CaptchaKey       null.String `json:"captcha_key"`
		AltchaComplexity int         `json:"altcha_complexity"`
		RedirectURLs     []string    `json:"redirect_urls"`
	} `json:"public_subscription"`
	Privacy struct {
		DisableTracking    bool `json:"disable_tracking"`
		IndividualTracking bool `json:"individual_tracking"`
	} `json:"privacy"`
	MediaProvider string          `json:"media_provider"`
	Messengers    []string        `json:"messengers"`
	Langs         []i18nLang      `json:"langs"`
	Lang          string          `json:"lang"`
	Permissions   json.RawMessage `json:"permissions"`
	Update        *AppUpdate      `json:"update"`
	NeedsRestart  bool            `json:"needs_restart"`
	HasLegacyUser bool            `json:"has_legacy_user"`
	Version       string          `json:"version"`
}

func (a *App) makeServerConfig() (serverConfig, error) {
	out := serverConfig{
		RootURL:       a.urlCfg.RootURL,
		RootPath:      a.urlCfg.RootPath,
		FromEmail:     a.cfg.FromEmail,
		FromEmails:    a.cfg.FromEmails,
		Lang:          a.cfg.Lang,
		Permissions:   a.cfg.PermissionsRaw,
		HasLegacyUser: a.cfg.HasLegacyUser,
		Privacy: struct {
			DisableTracking    bool `json:"disable_tracking"`
			IndividualTracking bool `json:"individual_tracking"`
		}{
			DisableTracking:    a.cfg.Privacy.DisableTracking,
			IndividualTracking: a.cfg.Privacy.IndividualTracking,
		},
	}
	out.PublicSubscription.Enabled = a.cfg.EnablePublicSubPage
	for _, d := range a.cfg.Security.TrustedURLs {
		if d == "*" {
			continue
		}
		out.PublicSubscription.RedirectURLs = append(out.PublicSubscription.RedirectURLs, d)
	}

	// CAPTCHA.
	if a.cfg.Security.Captcha.Altcha.Enabled {
		out.PublicSubscription.CaptchaEnabled = true
		out.PublicSubscription.CaptchaProvider = null.StringFrom(captcha.ProviderAltcha)
		out.PublicSubscription.AltchaComplexity = a.cfg.Security.Captcha.Altcha.Complexity
	} else if a.cfg.Security.Captcha.HCaptcha.Enabled {
		out.PublicSubscription.CaptchaEnabled = true
		out.PublicSubscription.CaptchaProvider = null.StringFrom(captcha.ProviderHCaptcha)
		out.PublicSubscription.CaptchaKey = null.StringFrom(a.cfg.Security.Captcha.HCaptcha.Key)
	}

	out.MediaProvider = a.cfg.MediaUpload.Provider

	// Language list.
	langList, err := getI18nLangList(a.fs)
	if err != nil {
		return out, fmt.Errorf("error loading language list: %v", err)
	}
	out.Langs = langList

	out.Messengers = make([]string, 0, len(a.messengers))
	for _, m := range a.messengers {
		out.Messengers = append(out.Messengers, m.Name())
	}

	a.Lock()
	out.NeedsRestart = a.needsRestart
	out.Update = a.update
	a.Unlock()
	out.Version = versionString

	return out, nil
}

func (a *App) makeAdminJSI18n() json.RawMessage {
	var lang map[string]string
	if err := json.Unmarshal(a.i18n.JSON(), &lang); err != nil {
		return json.RawMessage("{}")
	}

	out := make(map[string]string, len(a.cfg.AdminI18nKeys))
	for _, key := range a.cfg.AdminI18nKeys {
		if val, ok := lang[key]; ok {
			out[key] = val
		}
	}

	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

// GetServerConfig returns general server config.
func (a *App) GetServerConfig(c *echo.Context) error {
	out, err := a.makeServerConfig()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError,
			fmt.Sprintf("Error loading server config: %v", err))
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// GetDashboardCharts returns chart data points to render ont he dashboard.
func (a *App) GetDashboardCharts(c *echo.Context) error {
	// Get the chart data from the DB.
	out, err := a.core.GetDashboardCharts()
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// GetDashboardCounts returns stats counts to show on the dashboard.
func (a *App) GetDashboardCounts(c *echo.Context) error {
	// Get the chart data from the DB.
	out, err := a.core.GetDashboardCounts()
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// ReloadApp sends a reload signal to the app, causing a full restart.
func (a *App) ReloadApp(c *echo.Context) error {
	a.audit(c, "app.reload_requested", nil)

	return a.restart(c)
}

// restart schedules an app restart and responds to the request. If the path in the saved
// root URL has changed, the response has the new admin URL also because without that,
// the UI refresh will 404.
func (a *App) restart(c *echo.Context) error {
	s, err := a.core.GetSettings()
	if err != nil {
		return err
	}

	go func() {
		<-time.After(time.Millisecond * 500)

		// Send the reload signal to trigger the wait loop in main.
		a.chReload <- syscall.SIGHUP
	}()

	if u := (&UrlConfig{RootPath: getRootPath(s.AppRootURL)}); u.RootPath != a.urlCfg.RootPath {
		return c.JSON(http.StatusOK, okResp{struct {
			RedirectURL string `json:"redirect_url"`
		}{u.URI(uriAdmin + "/settings")}})
	}

	return c.JSON(http.StatusOK, okResp{true})
}
