+++
title = "MCP"
weight = 270
+++

# MCP

listmonk has a built-in [Model Context Protocol](https://modelcontextprotocol.io) (MCP) server at `/api/mcp` that lets AI agents and tools manage subscribers, lists, campaigns, templates, bounces, and transactional messages. The server exposes 26 tools covering these operations; it does not expose every `/api/*` endpoint. Template changes, media, imports, settings, and user management are not exposed. They work automatically with API users created in **Users** and inherit their [permissions](@/docs/apis/apis.md#permissions).

## Setup

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Limit the agent's permissions</strong>

An agent can do everything that the API user's permissions allow, including destructive actions. Assign relevant permissions carefully.

</div>

1. Create a *User role* with the permissions an AI agent should have.
2. Create an API user (**Users → New**, type: API) with the roles and copy its token.
3. Add the MCP server to the agent with the `Authorization: token api_user:token` header.

The tools listed to the agent are filtered by the API user's permissions.

## AI agents

Instructions for connecting listmonk MCP to various AI agents. Replace the example domain, `api_user` and `token` with your instance's domain, API username and token.

### Claude Code

```shell
claude mcp add --transport http listmonk https://listmonk.yoursite.com/api/mcp \
  --header "Authorization: token api_user:token"
```

### Codex {#codex-codexconfigtoml}

Add this entry to `~/.codex/config.toml`.

```toml
[mcp_servers.listmonk]
url = "https://listmonk.yoursite.com/api/mcp"
http_headers = { "Authorization" = "token api_user:token" }
```

### OpenCode

```shell
opencode mcp add listmonk --url https://listmonk.yoursite.com/api/mcp \
  --header "Authorization=token api_user:token"
```

### Pi

```shell
pi mcp add listmonk --url https://listmonk.yoursite.com/api/mcp \
  --header "Authorization=token api_user:token"
```

### Generic JSON config

```json
{
  "mcpServers": {
    "listmonk": {
      "type": "http",
      "url": "https://listmonk.yoursite.com/api/mcp",
      "headers": {
        "Authorization": "token api_user:token"
      }
    }
  }
}
```

## Request limits

- **Origin** — Requests with an `Origin` header must match the origin of `app.root_url` or an explicit URL in `security.trusted_urls`. The `*` CORS wildcard does not permit arbitrary origins for MCP. Non-browser clients may omit `Origin`.
- **Protocol versions** — The server supports protocol versions `2025-11-25`, `2025-06-18`, and `2025-03-26`.
- **Payload** — Requests are limited to 1 MiB and tool arguments must match the advertised schema.
