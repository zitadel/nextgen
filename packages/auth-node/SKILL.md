---
name: zitadel-auth-node
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP protection to a Node or web runtime application with the @zitadel/auth library. Use when writing TypeScript that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth

## Rules

- Use Node 24, or a runtime with Fetch and Web Crypto. ES modules only.
- Public names start with `Zitadel`. `public-api.json` lists them for each entry.
- Never print tokens or secrets. Keep configuration in `.env`.
- On ZITADEL v4, set `audiences` to the project ID, and give the API a client secret, because access tokens are opaque. The list replaces the resource address.
- A token is a service if `sub` equals `client_id`, or `username` equals `client_id` and there is no `sid`. Otherwise it is a user if it has `auth_time`, `acr`, `amr` or `sid`, or if `aud` names the client. On Nextgen, a `delegation_id` also makes a user. A service has none of these.
- `ZitadelMemoryStore`, `ZitadelMemoryCache` and `ZitadelMemoryLocker` serve one process only.

## Getting started

Install with `npm install @zitadel/auth`. Build one `ZitadelAuth` object from the `ZITADEL_*` variables that the [README](README.md#configuration) lists. Then serve its routes.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { toNodeHandler } from "@zitadel/auth/node";
import { createServer } from "node:http";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const routes = auth.routes();
const home = wrap(auth.guards.login(), async (_request, { session }) => new Response(session?.userId));

createServer(
  toNodeHandler((request) =>
    new URL(request.url).pathname.startsWith("/auth/") ? routes(request) : home(request),
  ),
).listen(3000);
```

Details: [getting started](docs/getting-started.md).

## Login

`auth.routes()` serves login and callback. To start a login yourself, call `auth.login.start`.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelTeamId } from "@zitadel/auth/identifier";

declare const auth: ZitadelAuth;

export default async (request: Request) => {
  const { location, cookies } = await auth.login.start(
    { returnTo: "/orders", team: ZitadelTeamId.from("team-1"), loginHint: "ada@example.com" },
    { request },
  );
  const headers = new Headers({ location });
  for (const cookie of cookies) {
    headers.append("set-cookie", cookie);
  }
  return new Response(null, { status: 302, headers });
};
```

A login hook can refuse or change a session.

```ts
import { ZitadelAuth, ZitadelAuthConfig, ZitadelAuthError } from "@zitadel/auth";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env), {
  loginHooks: [
    {
      async afterLogin(session) {
        if (session.userId.startsWith("blocked-")) {
          throw new ZitadelAuthError("login_refused", {});
        }
        return session;
      },
    },
  ],
});
```

A command-line tool logs in with a local port.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelLoopbackLogin } from "@zitadel/auth/node";

declare const auth: ZitadelAuth;

const tokens = await new ZitadelLoopbackLogin(auth.login).login({
  open: (address) => console.log(`Open ${address}`),
});
console.log(tokens.expiresAt);
```

Details: [login](docs/login.md).

## Protect routes

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { ZitadelRole, ZitadelScope } from "@zitadel/auth/identifier";

declare const auth: ZitadelAuth;

export const admin = wrap(auth.guards.role(ZitadelRole.from("admin")), async (_request, { principal }) =>
  Response.json(principal),
);
export const read = auth.guards.scope(ZitadelScope.from("orders:read"));
export const pay = auth.guards.stepUp({ mfa: true, maxAgeSeconds: 300 });
```

`stepUp` asks for a stronger or newer login. Details: [guards](docs/guards.md).

In Express, mount `toNodeHandler(auth.routes())` before any body parser. Put `toNodeMiddleware(guard)` or `toNodeMiddleware(auth.middleware())` in front of a handler, and read `nodeContext(req)`. Both come from `@zitadel/auth/node`. In Fastify, pass `{ onRequest: toFastifyHook(guard) }` to a route, register `toFastifyRoutes(auth.routes(), ["/auth/*"])` for the login and logout routes, and read `fastifyContext(request)`, all from `@zitadel/auth/fastify`; Fastify is an optional peer. H3 2 takes `event.req`, and Hono takes `context.req.raw`. Details: [frameworks](docs/frameworks.md).

## Protect an API

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { ZitadelResourceUrl, ZitadelScope } from "@zitadel/auth/identifier";

declare const auth: ZitadelAuth;

const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  scopes: [ZitadelScope.from("orders:read")],
  callers: ["user", "service"],
  problemDetails: true,
});

export default wrap(orders.guard(), async (_request, { principal }) => Response.json(principal));
```

An API can also ask for signed requests.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import type { ZitadelPublicKey } from "@zitadel/auth/jose";
import { ZitadelHttpSignatureChecker } from "@zitadel/auth/proof";

declare const auth: ZitadelAuth;

declare const callerKeys: readonly ZitadelPublicKey[];

export const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  // Check the signature before any code reads the body. Multipart is refused.
  proofs: [new ZitadelHttpSignatureChecker(callerKeys)],
});
```

DPoP (RFC 9449) is the standard form of the same idea. The token is bound to a key, and every request carries a proof that is signed with that key. Read `docs/stolen-token-protection.md` before you use it.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelDPoPChecker, ZitadelReplayGuard } from "@zitadel/auth/proof";

declare const auth: ZitadelAuth;

export const orders = auth.resource(ZitadelResourceUrl.from("https://orders.example.com"), {
  proofs: [new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.cache))],
});
```

One user and client can hold 5000 unexpired proofs, set with `maxProofsPerUser`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `addWithinLimit` of `ZitadelCache` in one atomic step.

To send proofs, give the application a key for ES256 or EdDSA with the option `dpop`. Token, introspection and revocation requests then carry them.

Check the signature of a webhook call from ZITADEL.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelSecret } from "@zitadel/auth/credential";
import { ZitadelWebhookVerifier } from "@zitadel/auth/webhook";

declare const auth: ZitadelAuth;

const verifier = new ZitadelWebhookVerifier(
  ZitadelSecret.from(process.env.ZITADEL_SIGNING_KEY ?? ""),
  auth,
);

export default async (request: Request) => {
  const body = new TextDecoder().decode(await verifier.verify(request));
  return Response.json(JSON.parse(body));
};
```

To call another API, take a token from a token source.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { authorizedFetch } from "@zitadel/auth/token";

declare const auth: ZitadelAuth;

const source = auth.tokens.service({
  resource: ZitadelResourceUrl.from("https://orders.example.com"),
});
const api = authorizedFetch(source, { origins: ["https://orders.example.com"] });
await api("https://orders.example.com/orders");
```

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelScope } from "@zitadel/auth/identifier";
import { ZitadelKeyFileSigner } from "@zitadel/auth/node";

declare const auth: ZitadelAuth;

const signer = await ZitadelKeyFileSigner.open("key.json");
const source = auth.tokens.assertion(signer.subject, signer, {
  scopes: [ZitadelScope.from("openid")],
});
console.log((await source.token()).reveal().length);
```

Details: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { create, ZitadelMcpEndpoint } from "@zitadel/auth/policy";
import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";

declare const auth: ZitadelAuth;

function createServer(): McpServer {
  const server = new McpServer({ name: "todos", version: "1" });
  server.registerTool("delete_todo", { _meta: create({ roles: ["admin"] }) }, async () => ({
    content: [{ type: "text" as const, text: "deleted" }],
  }));
  return server;
}

export default new ZitadelMcpEndpoint(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from("https://mcp.example.com/mcp"),
});
```

A rule has `public`, `roles`, `scopes`, `callers`, `team`, `login` or `visibleToEveryone`. A tool without a rule needs a valid token. A browser client on another origin needs the `origins` option. A list shows only what the caller can call, unless `visibleToEveryone` is `true` in a rule or in the endpoint options. Visibility never lets a call pass. A list is one list without a cursor. A caller without a token can list, unless `anonymousListing` is `false`. It sees the `public` entries, the entries with no rule, and the entries that are visible to everyone. It can also read and end a session that was opened without a token. At most 1,000 such sessions are open at a time. One more closes the least recently used one, which then gets 404. A session opened without a token goes to the first caller with one, which ends the GET stream opened without a token. The endpoint refuses arguments whose keys differ from declared names only in letter case.

Your application can also call protected MCP servers.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { ZitadelMcpClient } from "@zitadel/auth/client";

declare const auth: ZitadelAuth;

const client = new ZitadelMcpClient(auth, {
  appClientServers: ["https://mcp.example.com"],
});
const server = ZitadelResourceUrl.from("https://mcp.example.com/mcp");
const userFetch = await client.connect(server, { owner: "ada" });
const jobFetch = await client.connectService(server);
```

The client uses the client ID and credential of your application only for the MCP server origins in `appClientServers`, and by default for none. An entry is an `https` origin, or `http` on your own machine. Another server needs one of your `registrations`, or the call fails with `server_refused`.

Without a `store`, tokens stay in the memory of the process. A store of your own needs the `secrets` of the configuration, which seal its values: without them the client throws `config_invalid`.

Details and a production checklist: [secure an MCP server](docs/mcp.md).

## Sessions and logout

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelSealer } from "@zitadel/auth/credential";
import { ZitadelMemoryStore, ZitadelStoredSession } from "@zitadel/auth/session";

const config = ZitadelAuthConfig.fromEnv(process.env);
const auth = new ZitadelAuth(config, {
  sessionSource: new ZitadelStoredSession({
    store: new ZitadelMemoryStore(),
    sealer: new ZitadelSealer(config.secrets ?? []),
    lifetime: config.lifetime ?? { idleSeconds: 3600, maxSeconds: 86_400 },
  }),
});
```

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;

export default (request: Request) =>
  auth.middleware().handle(request, async (_request, { session }) => {
    return new Response(session?.userId ?? "nobody");
  });
```

`POST /auth/logout` ends the session. `POST /auth/backchannel-logout` needs stored sessions.

Details: [sessions](docs/sessions.md), [logout](docs/logout.md) and [web components](docs/web-components.md).

## Hosted login

Use it when the login runs in the Zitadel web components on the own page of the application. It needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and no `ZITADEL_CLIENT_ID`.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
// POST /auth/logout, /__nextgen/ and the OAuth metadata of that path.
export const routes = auth.routes();
export const home = wrap(auth.guards.login(), async (_request, { session }) => {
  return new Response(session?.display ?? session?.identifier ?? session?.userId);
});
```

- The application serves the login page at `loginPath` (default `/login`). Guard it with `auth.guards.signedOut("/")`, never with the login guard.
- The signed-out guard passes a signed-in user whose query has `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`.
- The login guard sends a page load without a session to the login page, with `next`, `account_name`, `flow_purpose` and `team_id`. Set the last three with `signIn`. A page load is a `GET` or `HEAD` that accepts `text/html` with no `Authorization` header. Any other request without a session gets 401 with a `WWW-Authenticate` challenge.
- When the server cannot be asked, the guard answers 503 and keeps the cookie. Public pages still render.
- `auth.me(session)` reads the own data of the user: `profile`, `userSchema`, `sessionDetails`, `sessions`, `passkeys`, `identityLinks`, `consents`, `passwordState`, `accessTokens` and `teams`.
- The cookie is `__Host-zitadel_session_<project>`, without the prefix over http on a loopback address.
- A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.
- A hosted session names no assurance, so `guards.stepUp` refuses it.
- Behind a proxy, set `trustForwardedHeaders`, or set `redirectUrl` to fix the public address.

## Permissions

`auth.can` and `auth.canAll` answer `true` or `false`; `canAll` is `true` only when every object is allowed. `auth.decide` and `auth.decideAll` return the whole answers.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import type { ZitadelPrincipal } from "@zitadel/auth/dialect";
import { ZitadelRole } from "@zitadel/auth/identifier";

declare const auth: ZitadelAuth;

declare const principal: ZitadelPrincipal;

const allowed = await auth.can(principal, ZitadelRole.from("admin"));
console.log(allowed);
```

For questions about actions, pass your own `decider`, one that implements `ZitadelDecider`, to the `decider` option of `ZitadelAuth`.

Details: [permission](docs/permission.md).

## Errors

Each failure is a `ZitadelAuthError` with a stable `code`. The message holds no secret.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { ZitadelAuthError } from "@zitadel/auth";

declare const auth: ZitadelAuth;

try {
  await auth.ready();
} catch (error) {
  if (ZitadelAuthError.is(error, "server_unavailable")) {
    console.log("Try again later");
  }
}
```

| Code | Meaning |
| --- | --- |
| `assurance_required` | The login is not strong or recent enough |
| `callback_invalid` | The answer of the login does not match the attempt |
| `config_invalid` | A setting is wrong. `details.field` names it |
| `credential_failed` | The application cannot prove who it is |
| `issuer_mismatch` | The server names another issuer |
| `issuer_not_allowed` | The issuer is not in the allowed list |
| `login_refused` | The login did not succeed |
| `login_required` | The user must log in |
| `permission_missing` | The caller lacks a role, scope or action |
| `proof_invalid` | The request proof is wrong or missing |
| `proof_limit_reached` | One user and client sent too many proofs. The answer is 429 |
| `proof_repeated` | A proof came twice |
| `renewal_refused` | The server did not renew the session |
| `server_refused` | The server refused a request |
| `server_unavailable` | The server does not answer. Temporary |
| `session_too_large` | The session does not fit into cookies |
| `store_unavailable` | A store or cache fails |
| `token_expired` | The token is too old |
| `token_invalid` | The token is wrong |
| `try_again` | Another process does the same work. Temporary |
| `webhook_invalid` | The webhook call is wrong or old |

Details: [errors](docs/errors.md).

## Testing

```ts
import { ZitadelAuth } from "@zitadel/auth";
import { ZitadelFakeIssuer } from "@zitadel/auth/testkit";

const issuer = await ZitadelFakeIssuer.create();
const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
const token = await issuer.token();
```

```ts
import { ZitadelFakeIssuer } from "@zitadel/auth/node";

await using issuer = await ZitadelFakeIssuer.listen();
console.log(issuer.issuer);
```

Test your own parts with the contracts.

```ts
import type { ZitadelCache } from "@zitadel/auth/port";
import { cacheContract } from "@zitadel/auth/testkit";
import { it } from "vitest";

declare const createCache: () => ZitadelCache;

for (const { name, run } of cacheContract(createCache)) {
  it(name, run);
}
```

Details: [testing](docs/testing.md). Examples: in `examples/web` and `examples/mcp`, run `make serve`. `examples/web` needs Docker. `examples/api` has its steps in its README.
