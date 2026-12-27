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

A rule has `public`, `roles`, `scopes`, `callers`, `team`, `login`, or `visibleToEveryone`. A tool without a rule needs a valid token. `caller(context)` gives the user inside a tool. A role counts only in the active team of the caller, so a caller without a team has no role. The role guard and the protected resource follow the same rule.

To let a policy decision point allow or refuse a tool, put `coaz(...)` in its `_meta` and set the `coaz` option of the gate. A mapping without the `coaz` option gives 500, so that the tool never runs unchecked.

## What the gate does

By default the list methods show only what the caller can call. A caller without a token can list. It sees the `public` entries, the entries with no rule and no mapping, and the entries that are visible to everyone. An entry that needs only one more scope or a stronger login stays in the list, so the client learns how to get it. With `coaz`, the gate asks the decision point about each listed entry of a caller with a token, except templates and mappings that read arguments.

You decide who sees an entry. The `visibleToEveryone` option of the gate sets it for all entries, default `false`. `visibleToEveryone` in a rule overrides it for one tool, prompt or resource. An entry that is visible to everyone is listed also to a caller who cannot call it. A resource that templates also match is listed this way only when each of these rules allows it. `public` stands alone, so it takes no `visibleToEveryone`. Visibility never lets a call pass.

```ts
import { rule } from "@zitadel/auth/mcp";

rule({ roles: ["admin"], visibleToEveryone: true });
```

Set `anonymousListing` to `false` to refuse each list without a token.

The gate filters every list that leaves the server, also one that a stream replays after `Last-Event-ID` or that answers another request. It reads all pages and returns them as one list without a cursor. A server with more than 100 pages gets the error -32603, and so does a list that the gate cannot read.

A call needs a token for each entry that is not `public` or has a mapping. A caller without a token can also read and end a session that was opened without a token, unless `anonymousListing` is `false`. At most 1,000 such sessions are open at a time. One more closes the least recently used one, which then gets 404. A session without use for 30 minutes no longer counts. An entry that the gate does not know reads the rules of the server again, at most once per second.

A resource template serves an address only as a handler reads it: without dot or empty segments, backslash, fragment, needless percent encoding or upper case scheme. An address that differs from a single resource only in its query, its trailing slash, a user before the host, or a dot after the host is refused. The gate answers 400 to a key that repeats or differs from a protocol key, or from a declared argument, only in its letter case.

A server that keeps sessions, and answers a list only inside one, is asked for its rules in the session of the caller, after the gate has checked that the caller owns it.

A browser request must come from an allowed `Origin`, else it gets 403. The origin of `resourceUrl` is always allowed. Set `origins` for web clients on other origins. A default port (`:443` or `:80`) counts as no port, also in the `Host` header. The gate answers the CORS preflight of an allowed origin and adds the CORS headers, so your application adds none. The preflight allows each `Mcp-Param-*` header that the browser asks for.

One `subscriptions/listen` call can name 19 resources at most. A server session belongs to the caller who opened it. Anybody else gets 404. A session that was opened without a token goes to the first caller who sends a token, so a client can log in without a new session. That also ends the GET stream that was opened without a token. After that, each other caller gets 404, also one without a token. Several servers need a shared cache and a shared locker for this.

## Bound tokens

A gate can ask for a DPoP proof on each request with a token. See [stolen token protection](./stolen-token-protection.md).

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelMcpGate, type ZitadelMcpHandler } from "@zitadel/auth/mcp";
import { ZitadelDPoPChecker, ZitadelReplayGuard } from "@zitadel/auth/proof";

declare const auth: ZitadelAuth;
declare const handler: ZitadelMcpHandler;

const replay = new ZitadelReplayGuard(auth.services.cache);
export const gate = new ZitadelMcpGate(auth, handler, {
  resourceUrl: ZitadelResourceUrl.from("https://api.example.com/mcp"),
  proofs: [new ZitadelDPoPChecker(replay, { allowBearer: true })],
});
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `{ proof: "dpop" }`. To require it for every request, leave out `allowBearer` and set `anonymousListing: false`. The gate refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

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

## Scopes that a server asks for

The server names scopes in its metadata and in its challenges. The client drops the reserved `urn:zitadel:`, `team:` and `idp:` ones, which give access to ZITADEL and to other projects, or choose the team and the login. If you set `serverScopes`, the client takes only the listed scopes from a server, also a reserved one, and an empty list takes none. The option does not limit `scopes`. The library does not check the audience of the token that the login server gives.

The client refuses private network addresses. `allowedPrivateHosts` of the auth options lists exceptions. If you set your own `fetch`, the client checks the name before the call only.
