package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/labstack/echo/v5"
)

func mcpTestServer() *echo.Echo {
	a := &App{cfg: &Config{}, urlCfg: &UrlConfig{RootURL: "https://listmonk.example/news"}}
	a.cfg.Security.TrustedURLs = []string{"*", "https://agent.example/app"}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			u := auth.User{Type: auth.UserTypeAPI, UserRoleID: auth.SuperAdminRoleID}
			u.UserRole.ID = auth.SuperAdminRoleID
			c.Set(auth.UserHTTPCtxKey, u)
			return next(c)
		}
	})

	e.POST("/api/mcp", a.HandleMCP, a.mcpTransport)
	e.GET("/api/mcp", func(c *echo.Context) error { return echo.ErrMethodNotAllowed }, a.mcpTransport)
	return e
}

func mcpTestRequest(e *echo.Echo, method, body string, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/mcp", strings.NewReader(body))
	if headers != nil {
		r.Header = headers
	}

	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func TestMCPTransport(t *testing.T) {
	e := mcpTestServer()
	f := func(headers http.Header, status int) {
		t.Helper()
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			want := status
			if method == http.MethodGet && want == 200 {
				want = 405
			}
			w := mcpTestRequest(e, method, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, headers)
			if w.Code != want {
				t.Fatalf("%s %v: status %d, want %d: %s", method, headers, w.Code, want, w.Body.String())
			}
		}
	}

	f(nil, 200)
	f(http.Header{"Origin": {"https://listmonk.example"}}, 200)
	f(http.Header{"Origin": {"https://agent.example"}}, 200)
	f(http.Header{"Origin": {"https://attacker.invalid"}}, 403)
	f(http.Header{"Origin": {"*"}}, 403)
	f(http.Header{"Origin": {"null"}}, 403)
	f(http.Header{"Origin": {""}}, 403)
	f(http.Header{"Origin": {"https://listmonk.example", "https://attacker.invalid"}}, 403)
	f(http.Header{"Mcp-Protocol-Version": {"2025-11-25"}}, 200)
	f(http.Header{"Mcp-Protocol-Version": {"garbage"}}, 400)
	f(http.Header{"Mcp-Protocol-Version": {""}}, 400)
	f(http.Header{"Mcp-Protocol-Version": {"2025-11-25", "2025-06-18"}}, 400)
}

func TestMCPRequestValidation(t *testing.T) {
	e := mcpTestServer()
	f := func(body string, status, code int) {
		t.Helper()
		w := mcpTestRequest(e, http.MethodPost, body, nil)
		if w.Code != status {
			t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body.String())
		}
		if status == 202 {
			if w.Body.Len() != 0 {
				t.Fatal("notification response has a body")
			}
			return
		}
		if status != 200 {
			return
		}
		var out mcpResp
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if code == 0 {
			if out.Error != nil {
				t.Fatal(out.Error)
			}
			return
		}
		if out.Error == nil || out.Error.Code != code {
			t.Fatalf("want error %d: %s", code, w.Body.String())
		}
		if code == mcpErrInvalidReq && string(out.ID) != "null" {
			t.Fatalf("invalid ID echoed: %s", out.ID)
		}
	}

	f(`{"jsonrpc":"2.0","id":0,"method":"ping"}`, 200, 0)
	f(`{"jsonrpc":"2.0","id":"a","method":"ping"}`, 200, 0)
	f(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202, 0)
	f(`{"jsonrpc":"2.0","id":1,"method":"ping"}junk`, 200, mcpErrParse)
	f(`{"jsonrpc":"2.0","id":1,"method":"ping"}{}`, 200, mcpErrParse)
	f(`{"jsonrpc":"2.0","id":{},"method":"ping"}`, 200, mcpErrInvalidReq)
	f(`{"jsonrpc":"2.0","id":null,"method":"ping"}`, 200, mcpErrInvalidReq)
	f(`{"jsonrpc":"2.0","id":1.5,"method":"ping"}`, 200, mcpErrInvalidReq)
	f(`null`, 200, mcpErrInvalidReq)
	f(`[]`, 200, mcpErrInvalidReq)
	f(`{"jsonrpc":"2.0","id":1,"method":"ping","params":[]}`, 200, mcpErrInvalidParams)
	f(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, 200, mcpErrInvalidParams)
	f(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":null,"clientInfo":{"name":"test","version":"1"}}}`, 200, mcpErrInvalidParams)
	f(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test"}}}`, 200, mcpErrInvalidParams)

	if w := mcpTestRequest(e, http.MethodPost, `{"jsonrpc":"1.0","id":7,"method":"ping"}`, nil); !strings.Contains(w.Body.String(), `"id":7,"error":{"code":-32600`) {
		t.Fatalf("valid ID not echoed: %s", w.Body.String())
	}

	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	f(body+strings.Repeat(" ", mcpMaxBodySize-len(body)), 200, 0)
	f(body+strings.Repeat(" ", mcpMaxBodySize+1-len(body)), 413, 0)
}

func TestMCPProtocolNegotiation(t *testing.T) {
	e := mcpTestServer()
	f := func(requested, want string) {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + requested + `","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
		w := mcpTestRequest(e, http.MethodPost, body, http.Header{"Mcp-Protocol-Version": {want}})
		var out struct {
			Result struct {
				Version string `json:"protocolVersion"`
			} `json:"result"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || out.Result.Version != want {
			t.Fatalf("negotiating %s: status %d: %s", requested, w.Code, w.Body.String())
		}
	}

	f("2025-11-25", "2025-11-25")
	f("2025-06-18", "2025-06-18")
	f("2025-03-26", "2025-03-26")
	f("future-version", "2025-11-25")
}

func TestMCPArgumentsBeforeDispatch(t *testing.T) {
	e := mcpTestServer()
	dispatched := 0
	e.GET("/api/subscribers/export", func(c *echo.Context) error { dispatched++; return c.String(200, "export") })
	e.GET("/api/subscribers/:id", func(c *echo.Context) error {
		dispatched++
		if c.Param("id") != "42" || c.Request().Header.Get("Authorization") != "token test:secret" {
			t.Error("lost path or authorization")
		}
		return c.JSON(200, map[string]any{"data": 42})
	})
	f := func(params string, valid bool) {
		t.Helper()
		dispatched = 0
		w := mcpTestRequest(e, http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`, http.Header{"Authorization": {"token test:secret"}})
		var out mcpResp
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if valid {
			if dispatched != 1 || out.Error != nil || !strings.Contains(w.Body.String(), `"isError":false`) {
				t.Fatalf("valid call failed: %s", w.Body.String())
			}
		} else if dispatched != 0 || out.Error == nil || out.Error.Code != mcpErrInvalidParams {
			t.Fatalf("invalid arguments accepted: %s: %s", params, w.Body.String())
		}
	}

	f(`{"name":"get_subscriber","arguments":{"id":42}}`, true)
	f(`{"name":"get_subscriber","arguments":{"id":"export"}}`, false)
	f(`{"name":"get_subscriber","arguments":{"id":1.5}}`, false)
	f(`{"name":"get_lists","arguments":null}`, false)
	f(`{"name":"get_subscriber","arguments":{}}`, false)
	f(`{"name":"get_subscriber","arguments":{"id":42,"query":"true"}}`, false)
	f(`{"name":"create_subscriber","arguments":{"email":"test@example.invalid"}}`, false)
	f(`{"name":"delete_subscribers","arguments":{"id":[42,"43"]}}`, false)
	f(`{"name":"create_subscriber","arguments":{"email":"test@example.invalid","name":"test","attribs":[]}}`, false)
	f(`{"name":"get_lists","arguments":{"minimal":true}}`, false)
	f(`{"name":"get_campaigns","arguments":{"no_body":"true"}}`, false)
}

func TestMCPToolAnnotations(t *testing.T) {
	w := mcpTestRequest(mcpTestServer(), http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil)
	var out struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Annotations struct {
					Destructive bool `json:"destructiveHint"`
				} `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	f := func(name string, destructive bool) {
		t.Helper()
		for _, tool := range out.Result.Tools {
			if tool.Name == name {
				if tool.Annotations.Destructive != destructive {
					t.Errorf("incorrect destructive hint for %s", name)
				}
				return
			}
		}
		t.Fatalf("missing tool: %s", name)
	}

	f("get_subscriber", false)
	f("create_subscriber", false)
	f("delete_subscribers", true)
	f("update_subscriber", true)
	f("blocklist_subscribers", true)
	f("manage_subscriber_lists", true)
	f("update_campaign_status", true)
}
