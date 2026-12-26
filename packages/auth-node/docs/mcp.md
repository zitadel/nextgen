# MCP

## Protect a server

`ZitadelMcpGate` checks the token and the rule of each tool before the official MCP server sees the call.

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { rule, ZitadelMcpGate } from "@zitadel/auth/mcp";

function createServer(): McpServer {
  const server = new McpServer({ name: "todos", version: "1" });
  server.registerTool("delete_todo", { _meta: rule({ roles: ["admin"] }) }, async () => ({
    content: [{ type: "text" as const, text: "deleted" }],
  }));
  return server;
}

export default new ZitadelMcpGate(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
});
```

A rule has `public`, `roles`, `scopes`, `permission`, `team`, or `login`. A tool without a rule needs a valid token. `caller(context)` gives the user inside a tool.

## Connect to a protected server

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelMcpClient } from "@zitadel/auth/mcp";

const client = new ZitadelMcpClient(auth);
const server = ZitadelResourceUrl.from("https://mcp.example.com/mcp");
const userFetch = await client.connect(server, { owner: "ada" });
const jobFetch = await client.connectService(server);
```

`connect` needs a login of the user first. It fails with `login_required` and the address to open. Call `client.finish` with the address the browser returns to.

The client refuses private network addresses. `allowedPrivateHosts` of the auth options lists exceptions. If you set your own `fetch`, the client checks the name before the call only.
