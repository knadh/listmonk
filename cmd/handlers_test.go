package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestRoutePath(t *testing.T) {
	f := func(root, uri string, code int, expected string) {
		t.Helper()

		a := &App{urlCfg: &UrlConfig{RootPath: root}}
		e := echo.New()
		e.Pre(a.routePath)
		for _, p := range []string{"/", "/admin", "/admin/lists", "/admin/static/*", "/api/lists", "/link/:id"} {
			e.GET(p, func(c *echo.Context) error { return c.String(http.StatusOK, c.Path()) })
		}

		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, uri, nil))

		// Compare the redirect target or the matched route.
		out := w.Header().Get("Location")
		if w.Code == http.StatusOK {
			out = w.Body.String()
		}
		if w.Code != code || out != expected {
			t.Fatalf("root=%q uri=%q: expected %d %q, got %d %q", root, uri, code, expected, w.Code, out)
		}
	}

	// No root path.
	f("", "/", 200, "/")
	f("", "/admin/lists", 200, "/admin/lists")
	f("", "/admin/?a=1", 308, "/admin?a=1")
	f("", "/adminx/", 404, "")
	f("", "/admin/custom.css/", 404, "")
	f("", "/admin/custom.js/", 404, "")
	f("", "/news/admin", 404, "")

	// Prefixed requests.
	f("/news", "/news", 200, "/")
	f("/news", "/news/", 200, "/")
	f("/news", "/news/admin/lists", 200, "/admin/lists")
	f("/news", "/news/api/lists", 200, "/api/lists")
	f("/news", "/news/link/a%2Fb", 200, "/link/:id")
	f("/news", "/news/admin/lists/?a=1", 308, "/news/admin/lists?a=1")
	f("/news", "/news/admin/lists/%2F/?a=1", 308, "/news/admin/lists/%2F?a=1")
	f("/news", "/news/admin/lists%2F", 404, "")
	f("/news", "/news%2Fadmin/", 404, "")
	f("/news", "/%6Eews/admin/", 404, "")
	f("/news", "/news/admin/static/", 200, "/admin/static/*")
	f("/news", "/news/admin/static/css/", 200, "/admin/static/*")
	f("/news", "/news/admin/static-page/", 308, "/news/admin/static-page")
	f("/news", "/newsx/admin", 404, "")
	f("/a/b", "/a/b/admin", 200, "/admin")
	f("/admin", "/admin/admin/lists", 200, "/admin/lists")
	f("/api", "/api/api/lists", 200, "/api/lists")

	// Reject requests outside the mount, even if they match an internal route.
	f("/news", "/", 404, "")
	f("/news", "/admin/lists", 404, "")
	f("/news", "/admin/", 404, "")
	f("/news", "/api/lists", 404, "")
	f("/adm", "/admin/lists", 404, "")
}

func TestLoginNext(t *testing.T) {
	f := func(root, next, expected string) {
		t.Helper()

		a := &App{urlCfg: &UrlConfig{RootPath: root}}
		if out := a.loginNext(next); out != expected {
			t.Fatalf("root=%q next=%q: expected %q, got %q", root, next, expected, out)
		}
	}

	f("", "", "/admin")
	f("", "/", "/admin")
	f("", "/?page=2", "/admin")
	f("", "/admin/lists", "/admin/lists")
	f("", "/admin/lists?tag=a%20b&tag=c", "/admin/lists?tag=a%20b&tag=c")
	f("", "https://example.org", "/admin")
	f("", "https://evil.com/admin", "/admin")
	f("", "//evil.com/x", "/x")

	f("/news", "", "/news/admin")
	f("/news", "/news", "/news/admin")
	f("/news", "/news/", "/news/admin")
	f("/news", "/news/?page=2", "/news/admin")
	f("/news", "/admin/lists?status=archived", "/news/admin/lists?status=archived")
	f("/news", "/news/admin/lists?tag=a%2Fb&page=2", "/news/admin/lists?tag=a%2Fb&page=2")
	f("/news", "/news/../admin?foo=bar", "/news/admin")
	f("/admin", "/admin/admin/settings?tab=general", "/admin/admin/settings?tab=general")
	f("/admin", "/admin/lists?tag=a", "/admin/admin/lists?tag=a")
	f("/admin", "/admin/admin?tab=1", "/admin/admin?tab=1")
	f("/news", "/admin/lists", "/news/admin/lists")
	f("/news", "/news/admin/lists", "/news/admin/lists")
	f("/news", "/newsx", "/news/newsx")
	f("/news", "//evil.com/x", "/news/x")
}
