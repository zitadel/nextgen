# MCP

## Secure an MCP server

An MCP server (Model Context Protocol, a tool server for AI agents) must know who calls before it runs a tool. `ZitadelMcpEndpoint` stands in front of the official MCP server. It checks the token and the rule of each tool, and only then passes the call on. The endpoint also serves the metadata document (RFC 9728) that tells a client where to log in.

## What you need

- A ZITADEL issuer and an application for your MCP server.
- The variable `ZITADEL_ISSUER`. `ZITADEL_CLIENT_ID` and `ZITADEL_CLIENT_SECRET` are needed only for the calls that log in or use the client, such as a token for another server. A server that only checks tokens needs no client ID.
- The public address of the MCP endpoint. It must use HTTPS, except on `localhost`.
- The packages `@zitadel/auth` and `@modelcontextprotocol/server`.

## Add authentication

Wrap the handler of the MCP server with the endpoint. This server listens on `http://localhost:3000/mcp`.

```ts
import { createServer as createHttpServer } from "node:http";
import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { caller, create, ZitadelMcpEndpoint } from "@zitadel/auth/policy";
import { toNodeHandler } from "@zitadel/auth/node";

function createServer(): McpServer {
  const server = new McpServer({ name: "todos", version: "1" });
  server.registerTool("whoami", { description: "Says who you are." }, (ctx) => ({
    content: [{ type: "text" as const, text: caller(ctx)?.id ?? "" }],
  }));
  server.registerTool(
    "delete_todo",
    { _meta: create({ roles: ["admin"], scopes: ["todos:write"] }) },
    async () => ({ content: [{ type: "text" as const, text: "deleted" }] }),
  );
  return server;
}

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const endpoint = new ZitadelMcpEndpoint(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from("http://localhost:3000/mcp"),
});

createHttpServer(toNodeHandler(endpoint.fetch)).listen(3000, "localhost");
```

A token must name the server in its `aud` claim. By default the endpoint accepts the `resourceUrl` there. On ZITADEL v4, set `audiences` to the project ID. The list replaces the resource address. Every token for a shared audience works at each server that accepts it, so the endpoint logs a warning.

`caller(ctx)` gives the user inside a tool.

## Require scopes per tool

Put `create(...)` in the `_meta` of a tool, prompt or resource. A rule has `public`, `roles`, `scopes`, `callers`, `team`, `login`, `proof` or `visibleToEveryone`.

- A tool without a rule needs a valid token.
- `scopes` need all of the listed scopes. A missing scope gives 403 with `error="insufficient_scope"`, so the client can ask for it.
- `roles` need all of them. A role counts only in the active team of the caller, so a caller without a team has no role.
- `login` asks for a strong or recent login, for example `{ mfa: true }`. A weaker login gives 401.
- `callers` defaults to users only. Set it to let services call.
- `public` needs no token, and it stands alone.

The endpoint option `scopes` lists scopes that every call with a token needs.

## Ask the user for consent

When a call fails with `consent_required`, the error carries `consentUrl` and `consentCause`. Return `endpoint.askConsent(ctx, error)` from the tool. A client with URL mode gets the link as an elicitation; a client without it gets a text without a link. The link must be `https` on the origin of the login server or on an origin listed in `consentOrigins` of the endpoint. The library never fetches it. Retrying the call after consent works. The consent page of the login server must check that the signed-in user is the one who made the call.

## Control who sees each tool

By default the list methods show only what the caller can call. A caller without a token can list. It sees the `public` entries, the entries with no rule and no mapping, and the entries that are visible to everyone. An entry that needs only one more scope or a stronger login stays in the list, so the client learns how to get it. With `coaz`, the endpoint asks the decision point about each listed entry of a caller with a token, except templates and mappings that read arguments.

You decide who sees an entry. The `visibleToEveryone` option of the endpoint sets it for all entries, default `false`. `visibleToEveryone` in a rule overrides it for one tool, prompt or resource. An entry that is visible to everyone is listed also to a caller who cannot call it. A resource that templates also match is listed this way only when each of these rules allows it. `public` stands alone, so it takes no `visibleToEveryone`. Visibility never lets a call pass.

```ts
import { create } from "@zitadel/auth/policy";

create({ roles: ["admin"], visibleToEveryone: true });
```

Set `anonymousListing` to `false` to refuse each list without a token.

The endpoint filters every list that leaves the server, also one that a stream replays after `Last-Event-ID` or that answers another request. It reads all pages and returns them as one list without a cursor. A server with more than 100 pages gets the error -32603, and so does a list that the endpoint cannot read.

A resource template serves an address only as a handler reads it: without dot or empty segments, backslash, fragment, needless percent encoding or upper case scheme. An address that differs from a single resource only in its query, its trailing slash, a user before the host, or a dot after the host is refused. The endpoint answers 400 to a key that repeats or differs from a protocol key, or from a declared argument, only in its letter case.

## Fine-grained authorization

A role or a scope cannot say who owns one list. For that, ask a policy decision point (a service that answers allow or deny). The library speaks the OpenID AuthZEN Authorization API, and `coaz(...)` maps a tool call to an AuthZEN question (the COAZ binding for MCP). OpenFGA works through its AuthZEN API.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { arg, coaz, ZitadelMcpEndpoint, type ZitadelMcpHandler } from "@zitadel/auth/policy";

declare const auth: ZitadelAuth;
declare const handler: ZitadelMcpHandler;

// Put this in the _meta of the tool.
export const onList = coaz("can_delete_todo", "list", arg("listId"));

export const endpoint = new ZitadelMcpEndpoint(auth, handler, {
  resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
  authzen: "https://policy.example.com",
});
```

The subject is always the caller. The `authzen` option builds the decider with the default settings. OpenFGA needs `idEncoding: "openfga"`, so build a `ZitadelAuthZenDecider` yourself and pass it as `decider`. Give `decider` or `authzen`, never both, and an empty address is refused. A refusal is HTTP 200 with a JSON-RPC error with the code -32001, not 403. A decision point that does not answer refuses the call with -32603. A tool with `coaz(...)` on an endpoint without a `decider` or `authzen` option gives 500, so it never runs unchecked.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

The endpoint only checks what the mapping names. If the mapping names a list, the tool must still make sure that the to-do is in that list. See [the to-do example](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/mcp/README.md).

## Sender-bound tokens (DPoP)

An endpoint can ask for a DPoP proof on each request with a token. See [stolen token protection](./stolen-token-protection.md).

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelMcpEndpoint, type ZitadelMcpHandler } from "@zitadel/auth/policy";
import { ZitadelDPoPChecker, ZitadelReplayGuard } from "@zitadel/auth/proof";

declare const auth: ZitadelAuth;
declare const handler: ZitadelMcpHandler;

const replay = new ZitadelReplayGuard(auth.cache);
export const endpoint = new ZitadelMcpEndpoint(auth, handler, {
  resourceUrl: ZitadelResourceUrl.from("https://api.example.com/mcp"),
  proofs: [new ZitadelDPoPChecker(replay, { allowBearer: true })],
});
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `{ proof: "dpop" }`. To require it for every request, leave out `allowBearer` and set `anonymousListing: false`. The endpoint refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions, origins and browser clients

A browser request must come from an allowed `Origin`, else it gets 403. The origin of `resourceUrl` is always allowed. Set `origins` for web clients on other origins. A default port (`:443` or `:80`) counts as no port, also in the `Host` header. The endpoint answers the CORS preflight of an allowed origin and adds the CORS headers, so your application adds none. The preflight allows each `Mcp-Param-*` header that the browser asks for.

A call needs a token for each entry that is not `public` or has a mapping. A caller without a token can also read and end a session that was opened without a token, unless `anonymousListing` is `false`. At most 1,000 such sessions are open at a time. One more closes the least recently used one, which then gets 404. A session without use for 30 minutes no longer counts. An entry that the endpoint does not know reads the rules of the server again, at most once per second.

A server that keeps sessions, and answers a list only inside one, is asked for its rules in the session of the caller, after the endpoint has checked that the caller owns it.

One `subscriptions/listen` call can name 19 resources at most. A server session belongs to the caller who opened it. Anybody else gets 404. A session that was opened without a token goes to the first caller who sends a token, so a client can log in without a new session. That also ends the GET stream that was opened without a token. After that, each other caller gets 404, also one without a token. Several servers need a shared cache and a shared locker for this.

## Try it

Start the server of [Add authentication](#add-authentication). These calls need no token.

```sh
curl -i http://localhost:3000/.well-known/oauth-protected-resource/mcp
```

The answer is 200 with the issuer and the scope `todos:write`.

```sh
curl -i http://localhost:3000/mcp -H "content-type: application/json" -H "accept: application/json, text/event-stream" -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_todo","arguments":{}}}'
```

The answer is 401. The `WWW-Authenticate` header names the scope and the metadata document.

```sh
curl -i http://localhost:3000/mcp -H "origin: https://other.example" -H "content-type: application/json" -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

The answer is 403, because the origin is not allowed.

With a token, send `-H "authorization: Bearer $TOKEN"`. A token without the role gets 403. A token with the role but without the scope gets 403 with `insufficient_scope`. A wrong or expired token gets 401 with `invalid_token`.

## Production checklist

- Serve the endpoint over HTTPS, and set `resourceUrl` to the address that clients use.
- Accept only tokens made for this server. Avoid a shared `audiences` value where you can.
- Give each tool that changes data a rule.
- With more than one server, give `ZitadelAuth` a shared `cache` and a shared `locker`.
- Set `origins` only to the web clients that you trust.
- Set `anonymousListing: false` if the names of your tools are secret.
- Require DPoP for tools where a stolen token does real harm.
- Keep the client secret out of the code.
- Add a rate limit in front of the server. The endpoint does not have one.

## Connect to a protected server

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelMcpClient } from "@zitadel/auth/client";

const client = new ZitadelMcpClient(auth, {
  appClientServers: ["https://mcp.example.com"],
});
const server = ZitadelResourceUrl.from("https://mcp.example.com/mcp");
const userFetch = await client.connect(server, { owner: "ada" });
const jobFetch = await client.connectService(server);
```

The client uses the client ID and credential of your application only for the MCP server origins in `appClientServers`, and by default for none. An entry is an `https` origin, or `http` on your own machine. Another server needs one of your `registrations`, or the call fails with `server_refused`.

Without a `store`, tokens stay in the memory of the process. A store of your own needs the `secrets` of the configuration, which seal its values: without them the client throws `config_invalid`.

`connect` needs a login of the user first. It fails with `login_required` and the address to open. Call `client.finish` with the address the browser returns to.

## Scopes that a server asks for

The server names scopes in its metadata and in its challenges. The client drops the reserved `urn:zitadel:`, `team:` and `idp:` ones, which give access to ZITADEL and to other projects, or choose the team and the login. If you set `serverScopes`, the client takes only the listed scopes from a server, also a reserved one, and an empty list takes none. The option does not limit `scopes`. The library does not check the audience of the token that the login server gives.

The client refuses private network addresses. `allowedPrivateHosts` of the auth options lists exceptions. If you set your own `fetch`, the MCP client checks the name before the call, but your transport connects on its own. It must check the address that it connects to, and it must not follow redirects.
