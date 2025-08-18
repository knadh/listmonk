package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/labstack/echo/v5"
)

type mcpRequestKey struct{}

// MCP (Model Context Protocol) server implementing a simple stateless "Streamable HTTP"
// (JSON responses, no SSE). Each toolcall maps to an existing `/api/*` route and the tool
// calls simply execute those echo HTTP handlers directly. So, all API credentials, granular
// permissions are inherited as-is into MCP toolcalling.

const (
	mcpMaxBodySize = 1 << 20

	mcpErrParse          = -32700
	mcpErrInvalidReq     = -32600
	mcpErrMethodNotFound = -32601
	mcpErrInvalidParams  = -32602
)

var mcpProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

type mcpReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpErr         `json:"error,omitempty"`
}

type mcpErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpArg struct {
	Name string
	// JSON schema type. "[]type" is an array of type.
	Type     string
	Desc     string
	Required bool
}

type mcpTool struct {
	Name   string
	Desc   string
	Method string
	// URIs `:param` segments (from `/api/*`) that need to be filled with
	// args coming from MCP request. Eg: `/api/subscribers/:id`
	Path string
	Args []mcpArg

	Destructive bool

	// Perms to show and filter available tools (no enforcement).
	// Actual permission checks are enforced by the respective HTTP handlers.
	Perms []string
}

var (
	mcpArgID   = mcpArg{"id", "integer", "ID", true}
	mcpArgPage = []mcpArg{
		{"page", "integer", "Page number (starts at 1)", false},
		{"per_page", "integer", "Results per page", false},
	}
	mcpArgOrder = []mcpArg{
		{"order_by", "string", "Field to order by", false},
		{"order", "string", "asc|desc", false},
	}
)

var mcpTools = []mcpTool{
	{
		Name: "get_dashboard_counts", Method: http.MethodGet, Path: "/api/dashboard/counts",
		Desc: "Get aggregate counts of subscribers, lists, campaigns and messages.",
	},

	// Subscribers.
	{
		Name: "query_subscribers", Method: http.MethodGet, Path: "/api/subscribers",
		Desc:  "Search and query subscribers.",
		Perms: []string{auth.PermSubscribersGetAll, auth.PermSubscribersGet},
		Args: append(append([]mcpArg{
			{"search", "string", "Full text search on email and name", false},
			{"query", "string", "SQL expression on the subscribers table (requires subscribers:sql_query permission), eg: subscribers.attribs->>'city' = 'Bengaluru'", false},
			{"list_id", "[]integer", "Filter by list IDs", false},
			{"status", "string", "enabled|disabled|blocklisted", false},
			{"subscription_status", "string", "Subscription status on the given lists: unconfirmed|confirmed|unsubscribed", false},
		}, mcpArgPage...), mcpArgOrder...),
	},
	{
		Name: "get_subscriber", Method: http.MethodGet, Path: "/api/subscribers/:id",
		Desc:  "Get a subscriber with their attributes and list subscriptions.",
		Perms: []string{auth.PermSubscribersGetAll, auth.PermSubscribersGet},
		Args:  []mcpArg{mcpArgID},
	},
	{
		Name: "create_subscriber", Method: http.MethodPost, Path: "/api/subscribers",
		Desc:  "Create a subscriber.",
		Perms: []string{auth.PermSubscribersManage},
		Args: []mcpArg{
			{"email", "string", "E-mail", true},
			{"name", "string", "Name", true},
			{"status", "string", "enabled|blocklisted", false},
			{"lists", "[]integer", "List IDs to subscribe to", false},
			{"attribs", "object", "Arbitrary JSON attributes", false},
			{"preconfirm_subscriptions", "boolean", "Mark double opt-in subscriptions as confirmed", false},
		},
	},
	{
		Destructive: true,
		Name:        "update_subscriber", Method: http.MethodPatch, Path: "/api/subscribers/:id",
		Desc:  "Update a subscriber. Only the given fields are changed. If lists is given, it replaces all subscriptions.",
		Perms: []string{auth.PermSubscribersManage},
		Args: []mcpArg{
			mcpArgID,
			{"email", "string", "E-mail", false},
			{"name", "string", "Name", false},
			{"status", "string", "enabled|blocklisted", false},
			{"lists", "[]integer", "List IDs", false},
			{"attribs", "object", "Arbitrary JSON attributes (replaces existing attributes)", false},
			{"preconfirm_subscriptions", "boolean", "Mark double opt-in subscriptions as confirmed", false},
		},
	},
	{
		Destructive: true,
		Name:        "delete_subscribers", Method: http.MethodDelete, Path: "/api/subscribers",
		Desc:  "Permanently delete subscribers.",
		Perms: []string{auth.PermSubscribersManage},
		Args:  []mcpArg{{"id", "[]integer", "Subscriber IDs", true}},
	},
	{
		Destructive: true,
		Name:        "blocklist_subscribers", Method: http.MethodPut, Path: "/api/subscribers/blocklist",
		Desc:  "Blocklist subscribers and unsubscribe them from all lists.",
		Perms: []string{auth.PermSubscribersManage},
		Args:  []mcpArg{{"ids", "[]integer", "Subscriber IDs", true}},
	},
	{
		Destructive: true,
		Name:        "manage_subscriber_lists", Method: http.MethodPut, Path: "/api/subscribers/lists",
		Desc:  "Add, remove, or unsubscribe subscribers to/from lists.",
		Perms: []string{auth.PermSubscribersManage},
		Args: []mcpArg{
			{"ids", "[]integer", "Subscriber IDs", true},
			{"target_list_ids", "[]integer", "List IDs", true},
			{"action", "string", "add|remove|unsubscribe", true},
			{"status", "string", "Subscription status for action=add: unconfirmed|confirmed", false},
		},
	},
	{
		Name: "send_subscriber_optin", Method: http.MethodPost, Path: "/api/subscribers/:id/optin",
		Desc:  "Send a double opt-in confirmation e-mail to a subscriber for their unconfirmed lists.",
		Perms: []string{auth.PermSubscribersManage},
		Args:  []mcpArg{mcpArgID},
	},

	// Lists. List permissions are checked within the respective HTTP handlers.
	{
		Name: "get_lists", Method: http.MethodGet, Path: "/api/lists",
		Desc: "Get lists.",
		Args: append(append([]mcpArg{
			{"query", "string", "Search list names", false},
			{"tag", "[]string", "Filter by tags", false},
			{"type", "string", "public|private", false},
			{"status", "string", "active|archived", false},
			{"minimal", "boolean", "Return all lists with minimal fields (no pagination)", false},
		}, mcpArgPage...), mcpArgOrder...),
	},
	{
		Name: "get_list", Method: http.MethodGet, Path: "/api/lists/:id",
		Desc: "Get a list.",
		Args: []mcpArg{mcpArgID},
	},
	{
		Name: "create_list", Method: http.MethodPost, Path: "/api/lists",
		Desc:  "Create a list.",
		Perms: []string{auth.PermListManageAll},
		Args: []mcpArg{
			{"name", "string", "Name", true},
			{"type", "string", "public|private", true},
			{"optin", "string", "single|double", true},
			{"tags", "[]string", "Tags", false},
			{"description", "string", "Description", false},
		},
	},
	{
		Destructive: true,
		Name:        "update_list", Method: http.MethodPut, Path: "/api/lists/:id",
		Desc:  "Update a list. All fields are replaced, so send the existing values for unchanged fields.",
		Perms: []string{auth.PermListManage},
		Args: []mcpArg{
			mcpArgID,
			{"name", "string", "Name", true},
			{"type", "string", "public|private", true},
			{"optin", "string", "single|double", true},
			{"status", "string", "active|archived", false},
			{"tags", "[]string", "Tags", false},
			{"description", "string", "Description", false},
		},
	},
	{
		Destructive: true,
		Name:        "delete_list", Method: http.MethodDelete, Path: "/api/lists/:id",
		Desc:  "Permanently delete a list.",
		Perms: []string{auth.PermListManage},
		Args:  []mcpArg{mcpArgID},
	},

	// Campaigns.
	{
		Name: "get_campaigns", Method: http.MethodGet, Path: "/api/campaigns",
		Desc:  "Get campaigns.",
		Perms: []string{auth.PermCampaignsGetAll, auth.PermCampaignsGet},
		Args: append(append([]mcpArg{
			{"query", "string", "Search campaign names and subjects", false},
			{"status", "[]string", "draft|scheduled|running|paused|finished|cancelled", false},
			{"tag", "[]string", "Filter by tags", false},
			{"no_body", "boolean", "Exclude campaign bodies", false},
		}, mcpArgPage...), mcpArgOrder...),
	},
	{
		Name: "get_campaign", Method: http.MethodGet, Path: "/api/campaigns/:id",
		Desc:  "Get a campaign.",
		Perms: []string{auth.PermCampaignsGetAll, auth.PermCampaignsGet},
		Args:  []mcpArg{mcpArgID, {"no_body", "boolean", "Exclude the campaign body", false}},
	},
	{
		Name: "get_running_campaign_stats", Method: http.MethodGet, Path: "/api/campaigns/running/stats",
		Desc:  "Get sending stats of running campaigns.",
		Perms: []string{auth.PermCampaignsGetAll, auth.PermCampaignsGet},
	},
	{
		Name: "get_campaign_analytics", Method: http.MethodGet, Path: "/api/campaigns/analytics/:type",
		Desc:  "Get campaign analytics for a date range.",
		Perms: []string{auth.PermCampaignsGetAnalytics},
		Args: []mcpArg{
			{"type", "string", "views|clicks|bounces|links", true},
			{"id", "[]integer", "Campaign IDs", true},
			{"from", "string", "Start date (YYYY-MM-DD)", true},
			{"to", "string", "End date (YYYY-MM-DD)", true},
		},
	},
	{
		Name: "create_campaign", Method: http.MethodPost, Path: "/api/campaigns",
		Desc:  "Create a draft campaign.",
		Perms: []string{auth.PermCampaignsManageAll, auth.PermCampaignsManage},
		Args: []mcpArg{
			{"name", "string", "Name", true},
			{"subject", "string", "E-mail subject", true},
			{"lists", "[]integer", "List IDs to send to", true},
			{"from_email", "string", "From address, eg: Name <email@site.com>. Defaults to the global setting", false},
			{"type", "string", "regular|optin", false},
			{"content_type", "string", "richtext|html|markdown|plain|visual|mjml", false},
			{"body", "string", "Message body", false},
			{"altbody", "string", "Plain text alternative body", false},
			{"template_id", "integer", "Template ID. Defaults to the default template", false},
			{"tags", "[]string", "Tags", false},
			{"send_at", "string", "Schedule timestamp (RFC3339)", false},
			{"headers", "[]object", "E-mail headers as [{\"key\": \"value\"}]", false},
		},
	},
	{
		Destructive: true,
		Name:        "update_campaign", Method: http.MethodPut, Path: "/api/campaigns/:id",
		Desc:  "Update a draft, scheduled or paused campaign. Only the given fields are changed, except lists and media, which are always replaced.",
		Perms: []string{auth.PermCampaignsManageAll, auth.PermCampaignsManage},
		Args: []mcpArg{
			mcpArgID,
			{"lists", "[]integer", "List IDs to send to", true},
			{"media", "[]integer", "Attached media IDs. Existing attachments are removed if not sent", false},
			{"name", "string", "Name", false},
			{"subject", "string", "E-mail subject", false},
			{"from_email", "string", "From address", false},
			{"content_type", "string", "richtext|html|markdown|plain|visual|mjml", false},
			{"body", "string", "Message body", false},
			{"altbody", "string", "Plain text alternative body", false},
			{"template_id", "integer", "Template ID", false},
			{"tags", "[]string", "Tags", false},
			{"send_at", "string", "Schedule timestamp (RFC3339)", false},
		},
	},
	{
		Destructive: true,
		Name:        "update_campaign_status", Method: http.MethodPut, Path: "/api/campaigns/:id/status",
		Desc:  "Change a campaign's status. running starts sending immediately and scheduled sends at send_at.",
		Perms: []string{auth.PermCampaignsSend},
		Args:  []mcpArg{mcpArgID, {"status", "string", "scheduled|running|paused|cancelled|draft", true}},
	},
	{
		Destructive: true,
		Name:        "delete_campaign", Method: http.MethodDelete, Path: "/api/campaigns/:id",
		Desc:  "Permanently delete a campaign.",
		Perms: []string{auth.PermCampaignsManageAll, auth.PermCampaignsManage},
		Args:  []mcpArg{mcpArgID},
	},

	// Templates.
	{
		Name: "get_templates", Method: http.MethodGet, Path: "/api/templates",
		Desc:  "Get templates.",
		Perms: []string{auth.PermTemplatesGet},
		Args:  []mcpArg{{"no_body", "boolean", "Exclude template bodies", false}},
	},
	{
		Name: "get_template", Method: http.MethodGet, Path: "/api/templates/:id",
		Desc:  "Get a template.",
		Perms: []string{auth.PermTemplatesGet},
		Args:  []mcpArg{mcpArgID},
	},

	// Bounces.
	{
		Name: "get_bounces", Method: http.MethodGet, Path: "/api/bounces",
		Desc:  "Get bounce records.",
		Perms: []string{auth.PermBouncesGet},
		Args: append(append([]mcpArg{
			{"campaign_id", "integer", "Filter by campaign ID", false},
			{"source", "string", "Filter by bounce source", false},
			{"type", "string", "soft|hard|complaint", false},
		}, mcpArgPage...), mcpArgOrder...),
	},

	// Transactional.
	{
		Name: "send_tx_message", Method: http.MethodPost, Path: "/api/tx",
		Desc:  "Send a transactional message to one or more subscribers using a tx template.",
		Perms: []string{auth.PermTxSend},
		Args: []mcpArg{
			{"template_id", "integer", "Transactional template ID", true},
			{"subscriber_emails", "[]string", "Subscriber e-mails", false},
			{"subscriber_ids", "[]integer", "Subscriber IDs", false},
			{"subscriber_mode", "string", "default|fallback|external", false},
			{"data", "object", "Data available in the template as {{ .Tx.Data.* }}", false},
			{"subject", "string", "Overrides the template subject", false},
			{"from_email", "string", "From address", false},
			{"content_type", "string", "html|markdown|plain", false},
			{"messenger", "string", "Messenger. Defaults to email", false},
		},
	},
}

// mcpTransport validates transport headers for both POST and GET requests.
func (a *App) mcpTransport(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Request().Header
		if origins, present := h["Origin"]; present {
			allowed := trustedURLsToCORSOrigins(append([]string{a.urlCfg.RootURL}, a.cfg.Security.TrustedURLs...))
			// A CORS wildcard must not disable MCP's DNS rebinding protection.
			if len(origins) != 1 || origins[0] == "" || origins[0] == "*" || !slices.Contains(allowed, origins[0]) {
				return echo.NewHTTPError(http.StatusForbidden, "invalid MCP origin")
			}
		}
		if versions, present := h["Mcp-Protocol-Version"]; present {
			if len(versions) != 1 || !slices.Contains(mcpProtocolVersions, versions[0]) {
				return echo.NewHTTPError(http.StatusBadRequest, "unsupported MCP protocol version")
			}
		}
		return next(c)
	}
}

// MCP request IDs are strings or integers, never null.
func mcpValidID(id json.RawMessage) bool {
	if id[0] == '"' {
		return true
	}
	_, err := json.Number(string(id)).Int64()
	return err == nil
}

// HandleMCP handles MCP JSON requests.
func (a *App) HandleMCP(c *echo.Context) error {
	// Only allow API tokens.
	if user := auth.GetUser(c); user.Type != auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusForbidden, "MCP is only available to API users")
	}

	// Read one byte past the limit so trailing whitespace cannot bypass it.
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, mcpMaxBodySize+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "error reading MCP request")
	}
	if len(body) > mcpMaxBodySize {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "MCP request too large")
	}
	if !json.Valid(body) {
		return c.JSON(http.StatusOK, mcpResp{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpErr{mcpErrParse, "invalid JSON"}})
	}

	var req mcpReq
	if err := json.Unmarshal(body, &req); err != nil || (len(req.ID) > 0 && !mcpValidID(req.ID)) {
		return c.JSON(http.StatusOK, mcpResp{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpErr{mcpErrInvalidReq, "invalid request"}})
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return c.JSON(http.StatusOK, mcpResp{JSONRPC: "2.0", ID: req.ID, Error: &mcpErr{mcpErrInvalidReq, "invalid request"}})
	}
	if len(req.Params) > 0 && bytes.TrimSpace(req.Params)[0] != '{' {
		return c.JSON(http.StatusOK, mcpResp{JSONRPC: "2.0", ID: req.ID, Error: &mcpErr{mcpErrInvalidParams, "params must be an object"}})
	}

	// Notifications (no ID) expect no response.
	if len(req.ID) == 0 {
		return c.NoContent(http.StatusAccepted)
	}

	out, rErr := a.handleMcpReq(c, req)
	return c.JSON(http.StatusOK, mcpResp{JSONRPC: "2.0", ID: req.ID, Result: out, Error: rErr})
}

func (a *App) handleMcpReq(c *echo.Context, req mcpReq) (any, *mcpErr) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string          `json:"protocolVersion"`
			Capabilities    json.RawMessage `json:"capabilities"`
			ClientInfo      *struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.ProtocolVersion == "" ||
			len(p.Capabilities) == 0 || bytes.TrimSpace(p.Capabilities)[0] != '{' ||
			p.ClientInfo == nil || p.ClientInfo.Name == "" || p.ClientInfo.Version == "" {
			return nil, &mcpErr{mcpErrInvalidParams, "protocolVersion, capabilities and clientInfo are required"}
		}

		ver := mcpProtocolVersions[0]
		for _, v := range mcpProtocolVersions {
			if v == p.ProtocolVersion {
				ver = v
			}
		}

		return map[string]any{
			"protocolVersion": ver,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "listmonk", "version": versionString},
		}, nil

	case "ping":
		return struct{}{}, nil

	case "tools/list":
		user := auth.GetUser(c)

		out := []map[string]any{}
		for _, t := range mcpTools {
			if !mcpHasPerm(user, t.Perms) {
				continue
			}

			out = append(out, map[string]any{
				"name":        t.Name,
				"description": t.Desc,
				"inputSchema": t.makeSchema(),
				"annotations": map[string]any{
					"readOnlyHint":    t.Method == http.MethodGet,
					"destructiveHint": t.Destructive,
				},
			})
		}
		return map[string]any{"tools": out}, nil

	case "tools/call":
		var p struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &mcpErr{mcpErrInvalidParams, err.Error()}
		}
		var args map[string]any
		if len(p.Args) > 0 {
			if bytes.TrimSpace(p.Args)[0] != '{' {
				return nil, &mcpErr{mcpErrInvalidParams, "arguments must be an object"}
			}
			d := json.NewDecoder(bytes.NewReader(p.Args))
			// Preserve integer precision when forwarding arguments to the API.
			d.UseNumber()
			if err := d.Decode(&args); err != nil {
				return nil, &mcpErr{mcpErrInvalidParams, err.Error()}
			}
		}

		for _, t := range mcpTools {
			if t.Name == p.Name {
				return a.mcpCall(c, t, args)
			}
		}

		return nil, &mcpErr{mcpErrInvalidParams, "unknown tool: " + p.Name}
	}

	return nil, &mcpErr{mcpErrMethodNotFound, "unknown method: " + req.Method}
}

// mcpCall executes a "tool" by exec'ing the echo HTTP handler request directly.
func (a *App) mcpCall(c *echo.Context, t mcpTool, args map[string]any) (any, *mcpErr) {
	if args == nil {
		args = map[string]any{}
	}

	if err := t.validateArgs(args); err != nil {
		return nil, &mcpErr{mcpErrInvalidParams, err.Error()}
	}

	// Fill `:param` segments in the path from args.
	segs := strings.Split(t.Path, "/")
	for i, s := range segs {
		k, ok := strings.CutPrefix(s, ":")
		if !ok {
			continue
		}

		v, ok := args[k]
		if !ok {
			return nil, &mcpErr{mcpErrInvalidParams, "missing argument: " + k}
		}

		segs[i] = url.PathEscape(fmt.Sprint(v))
		delete(args, k)
	}
	uri := strings.Join(segs, "/")

	// Remaining args go in the query string for GET/DELETE and in the JSON body otherwise.
	var body io.Reader
	if t.Method == http.MethodGet || t.Method == http.MethodDelete {
		q := url.Values{}
		for k, v := range args {
			if vals, ok := v.([]any); ok {
				for _, v := range vals {
					q.Add(k, fmt.Sprint(v))
				}
			} else {
				q.Set(k, fmt.Sprint(v))
			}
		}

		uri += "?" + q.Encode()
	} else {
		b, err := json.Marshal(args)
		if err != nil {
			return nil, &mcpErr{mcpErrInvalidParams, err.Error()}
		}

		body = bytes.NewReader(b)
	}

	ctx := context.WithValue(c.Request().Context(), mcpRequestKey{}, true)
	r, err := http.NewRequestWithContext(ctx, t.Method, uri, body)
	if err != nil {
		return nil, &mcpErr{mcpErrInvalidParams, err.Error()}
	}

	r.RemoteAddr = net.JoinHostPort(c.RealIP(), "0")
	r.Header.Set("User-Agent", c.Request().UserAgent())
	r.Header.Set("Authorization", c.Request().Header.Get("Authorization"))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	c.Echo().ServeHTTP(w, r)

	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": w.Body.String()}},
		"isError": w.Code >= http.StatusBadRequest,
	}, nil
}

// validateArgs enforces the advertised schema before arguments reach the router.
func (t mcpTool) validateArgs(args map[string]any) error {
	for name := range args {
		if !slices.ContainsFunc(t.Args, func(a mcpArg) bool { return a.Name == name }) {
			return fmt.Errorf("unknown argument: %s", name)
		}
	}
	for _, a := range t.Args {
		v, exists := args[a.Name]
		if !exists {
			if a.Required {
				return fmt.Errorf("missing argument: %s", a.Name)
			}
			continue
		}
		if !mcpArgMatches(v, a.Type) {
			return fmt.Errorf("invalid argument %s: expected %s", a.Name, a.Type)
		}
	}
	return nil
}

func mcpArgMatches(v any, typ string) bool {
	if itemType, ok := strings.CutPrefix(typ, "[]"); ok {
		items, ok := v.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if !mcpArgMatches(item, itemType) {
				return false
			}
		}
		return true
	}
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	}
	return false
}

// makeSchema returns the JSON makeSchema of the tool's args.
func (t mcpTool) makeSchema() map[string]any {
	var (
		props = make(map[string]any, len(t.Args))
		req   = []string{}
	)
	for _, a := range t.Args {
		p := map[string]any{"type": a.Type, "description": a.Desc}
		if typ, ok := strings.CutPrefix(a.Type, "[]"); ok {
			p = map[string]any{"type": "array", "items": map[string]any{"type": typ}, "description": a.Desc}
		}
		props[a.Name] = p

		if a.Required {
			req = append(req, a.Name)
		}
	}

	return map[string]any{"type": "object", "properties": props, "required": req, "additionalProperties": false}
}

// mcpHasPerm checks if the user has any of the given permissions. No perms means no restriction.
func mcpHasPerm(u auth.User, perms []string) bool {
	if len(perms) == 0 || u.UserRole.ID == auth.SuperAdminRoleID {
		return true
	}

	// list:manage is granted per list in list roles and not in the user permission map.
	if slices.Contains(perms, auth.PermListManage) {
		if all, ids := u.GetPermittedLists(auth.PermTypeManage); all || len(ids) > 0 {
			return true
		}
	}

	return slices.ContainsFunc(perms, u.HasPerm)
}
