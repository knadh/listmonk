package main

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/i18n"
	"github.com/labstack/echo/v5"
)

type nopRenderer struct{}

func (nopRenderer) Render(_ *echo.Context, _ io.Writer, _ string, _ any) error { return nil }

// TestLoginNonceCookieSecure ensures the CSRF nonce cookie carries Secure on
// HTTPS deployments and stays usable on plain-HTTP setups.
func TestLoginNonceCookieSecure(t *testing.T) {
	lang, err := i18n.New([]byte(`{"_.code":"en","_.name":"English"}`))
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name    string
		rootURL string
		secure  bool
	}{
		{"https", "https://listmonk.app", true},
		{"http", "http://localhost:9000", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Renderer = nopRenderer{}

			req := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			app := &App{
				cfg:    &Config{},
				urlCfg: &UrlConfig{RootURL: tt.rootURL},
				i18n:   lang,
				log:    log.New(io.Discard, "", 0),
			}
			if err := app.renderLoginPage(c, nil); err != nil {
				t.Fatal(err)
			}

			got := rec.Header().Get("Set-Cookie")
			if strings.Contains(got, "nonce=") == false {
				t.Fatalf("no nonce cookie set: %q", got)
			}
			if hasSecure := strings.Contains(got, "; Secure"); hasSecure != tt.secure {
				t.Fatalf("Secure=%v, want %v in %q", hasSecure, tt.secure, got)
			}
		})
	}
}
