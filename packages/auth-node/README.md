# @zitadel/auth

ZITADEL authentication for Node and web runtimes. It gives you web login with PKCE, sessions, logout, API and MCP protection, and service tokens. It works with the Fetch `Request` and `Response` types.

## Install

```sh
npm install @zitadel/auth
```

The package needs Node 24, or a runtime with the Fetch API and Web Crypto. It has ES modules only.

## Supported frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Express 4 and 5 | `toNodeHandler` and `toNodeMiddleware` of `@zitadel/auth/node` | Yes |
| Plain `node:http` | `toNodeHandler` of `@zitadel/auth/node` | Yes |
| Hono 5 | `context.req.raw` is a web `Request` | Yes |
| H3 2 | `event.req` is a web `Request` | Yes |
| Other servers that give a web `Request` | `auth.routes()` and the guards take it | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Quick start

Set the variables of [Configuration](#configuration), then serve the routes of the library and protect your own.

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

## Login

`auth.routes()` serves the login and the callback. To start a login yourself, call `auth.login.start`.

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

More: [login](docs/login.md) and [web components](docs/web-components.md).

## Protect routes

A guard decides about each request. `wrap` runs your handler only if the guard agrees. A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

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

More: [guards](docs/guards.md).

### Frameworks

The tests cover Express 4 and 5, H3 2 and Hono 5. In Express, `toNodeHandler` serves the routes, and `toNodeMiddleware` puts a guard or the session middleware in front of a handler.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import { nodeContext, toNodeHandler, toNodeMiddleware } from "@zitadel/auth/node";
import express from "express";

declare const auth: ZitadelAuth;

const app = express();
app.use("/auth", toNodeHandler(auth.routes()));
app.get("/orders", toNodeMiddleware(auth.guards.login()), (req, res) => {
  res.send(nodeContext(req)?.session?.userId);
});
```

H3 takes `event.req`, and Hono takes `context.req.raw`. See [frameworks](docs/frameworks.md).

## Protect an API

`auth.resource` names one API. Its guard checks the access token.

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

On ZITADEL v4, set `audiences` to the project ID, and give the API a client secret.

More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

`ZitadelMcpEndpoint` checks the token and the rule of each tool before the MCP server sees the call.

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

A call without a token gets 401 and a pointer to the login server. A call without a needed scope or role gets 403. The [guide to secure an MCP server](docs/mcp.md) covers scopes, tool visibility, fine-grained authorization, DPoP and a production checklist.

## Sessions and logout

The default session is an encrypted cookie. A stored session keeps the data on the server.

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

`POST /auth/logout` ends the session. `POST /auth/backchannel-logout` receives the logout messages of ZITADEL, and needs stored sessions.

More: [sessions](docs/sessions.md) and [logout](docs/logout.md).

## Hosted login

A hosted session is for the login that runs in the Zitadel web components on your own page. It needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
// The logout route, the proxy under /__nextgen and the OAuth metadata.
export const routes = auth.routes();
export const home = wrap(auth.guards.login(), async (_request, { session }) => {
  return new Response(await auth.me(session)?.profile().then(JSON.stringify));
});
```

The application serves the login page itself, at `loginPath`, with the web components. Protect that page with `auth.guards.signedOut("/")`, never with the login guard, which answers 500 there.

More: [web components](docs/web-components.md).

## Permissions

`auth.can` answers `true` or `false` from the roles and scopes of the token, and `auth.canAll` is `true` only when the answer is `true` for every object. `auth.decide` and `auth.decideAll` return the whole answers.

```ts
import type { ZitadelAuth } from "@zitadel/auth";
import type { ZitadelPrincipal } from "@zitadel/auth/dialect";
import { ZitadelRole } from "@zitadel/auth/identifier";

declare const auth: ZitadelAuth;

declare const principal: ZitadelPrincipal;

const allowed = await auth.can(principal, ZitadelRole.from("admin"));
console.log(allowed);
```

For questions about actions, add a decider such as AuthZEN.

```ts
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelAuthZenDecider } from "@zitadel/auth/authzen";

const config = ZitadelAuthConfig.fromEnv(process.env);
const base = new ZitadelAuth(config);
const auth = new ZitadelAuth(config, {
  decider: new ZitadelAuthZenDecider(base, { endpoint: "https://policy.example.com" }),
});
```

More: [permission](docs/permission.md).

## Configuration

The library reads these variables with `ZitadelAuthConfig.fromEnv`. For a web login, the four variables from `ZITADEL_REDIRECT_URL` to `ZITADEL_SESSION_MAX` go together.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | Address of your ZITADEL instance. |
| `ZITADEL_CLIENT_ID` | Client ID of the application. OIDC login only. |
| `ZITADEL_CLIENT_SECRET` | Client secret. Leave it unset for a public client. An empty value is an error. |
| `ZITADEL_REDIRECT_URL` | Public address of the callback route. Web login only. |
| `ZITADEL_SECRET` | Seals the cookies. 32 bytes or more. Commas separate old secrets, and the first one encrypts. Web login only. |
| `ZITADEL_SESSION_IDLE` | Longest time between two requests, in seconds. Web login only. |
| `ZITADEL_SESSION_MAX` | Longest life of a session, in seconds. Web login only. |
| `ZITADEL_URL` | Address of your ZITADEL instance. Hosted login only. |
| `ZITADEL_PROJECT_ID` | Project of the application. It selects the hosted login when `ZITADEL_CLIENT_ID` is not set. |
| `ZITADEL_PROJECT_SECRET` | Secret of the project. Hosted login only. |

The library reads no other variable. `ZITADEL_SIGNING_KEY` in the examples is a name that your own code reads.

### `ZitadelAuthConfig`

| Option | Meaning |
| --- | --- |
| `issuer` | As `ZITADEL_ISSUER`, or `ZITADEL_URL` for the hosted login. |
| `clientId` | As `ZITADEL_CLIENT_ID`. OIDC login only. |
| `clientSecret` | As `ZITADEL_CLIENT_SECRET`. |
| `redirectUrl` | As `ZITADEL_REDIRECT_URL`. |
| `secrets` | As `ZITADEL_SECRET`, as a list. |
| `lifetime` | `idleSeconds` and `maxSeconds`. No default. |
| `scopes` | Scopes of every login, next to `openid`. Default `offline_access`. A list replaces it. |
| `defaultReturnTo` | A relative path. Default `/`. |
| `leewaySeconds` | Accepted clock difference. Default 60, at most 300. |
| `projectId` | As `ZITADEL_PROJECT_ID`. |
| `projectSecret` | As `ZITADEL_PROJECT_SECRET`. |
| `loginPath` | The login page of the hosted login. Default `/login`. |
| `signIn` | `accountName`, `flowPurpose` and `teamId` for the login page. |
| `trustForwardedHeaders` | Reads `X-Forwarded-Host`, `-Proto` and `-For`. Default off. |
| `proxyTimeoutMs` | Time limit of each call of the hosted login. Default 5000. |

### `ZitadelAuth` options

| Option | Meaning |
| --- | --- |
| `fetch` | Transport of every outgoing call. Default: `undici` with HTTP/2 when the application installs it (optional peer), else `globalThis.fetch`. |
| `timeoutMs` | Time limit of each call. Default 10000. |
| `clock` | Source of the time. |
| `random` | Source of random bytes. |
| `waitUntil` | Hands a renewal to the platform, such as `ctx.waitUntil`. |
| `clientAddress` | Returns the address of the caller. |
| `cache` | Shared cache. Default: memory of one process. |
| `locker` | Shared locker. Default: memory of one process. |
| `sessionSource` | Where sessions live. Default: the encrypted cookie. |
| `credential` | How the application proves itself. Default: from `clientSecret`. |
| `algorithms` | Signature algorithms. |
| `authorizeSteps` | Extra parameters of the login request. They cannot change `state`, `nonce`, the PKCE values, `client_id`, `redirect_uri`, `response_type`, `scope` or `request`. |
| `proofSender` | Adds a proof to each call with a token. |
| `dpop` | A signing key for ES256 or EdDSA. Token, introspection and revocation requests and `authorizedFetch` then send DPoP proofs. Not with `proofSender`. |
| `loginHooks` | Your rules at login. |
| `logoutReceivers` | Receivers by path below the auth routes. |
| `tokenVerifier` | Replaces the token checks. |
| `decider` | Answers questions that the token cannot answer. |
| `defaultGuard` | Guard of a route that names none. |
| `dialect` | ZITADEL version. Default v4. |
| `mfaAcrValues` | `acr` values that count as a second factor. Default `["mfa"]`. |
| `serverMetadata` | Fixed server metadata. Discovery is then never read. |
| `signingKeys` | Fixed public keys. Keys are then never read. |
| `allowedPrivateHosts` | Private hosts that the MCP client can call, for development. |

### Login and logout

`auth.login.start`:

| Option | Meaning |
| --- | --- |
| `returnTo` | Path to return to after login. |
| `scopes` | Extra scopes. |
| `team` | Organization of the login. |
| `loginHint` | Account name that the login page fills in. |
| `idpHint` | Identity provider to use. |
| `uiLocales` | Languages of the login page. |
| `prompt` | The OIDC `prompt` value. |
| `assurance` | Strength and age that the login must have. |
| `resources` | APIs that the tokens are for. |
| `projects` | ZITADEL v4 project of each resource. |

`auth.logout.start` takes `returnTo` and `revokeTokens`. The `POST logout` route revokes the tokens and reads `return_to`. `ZitadelLoopbackLogin.login` takes `open`, `request` and `signal`.

### Sessions

`ZitadelStoredSession` and `ZitadelCookieSession` take `sealer`, `lifetime`, `clock` and `secure`. `ZitadelStoredSession` also takes `store`. `ZitadelHostedSession` takes `projectId`, `projectSecret`, `fetch`, `clock`, `perRequestOrigin`, `trustForwardedHeaders` and `timeoutMs`.

### APIs and guards

`auth.resource`:

| Option | Meaning |
| --- | --- |
| `audiences` | Accepted `aud` values. Default: the resource address. On v4 set the project ID. |
| `issuer` | Issuer of the tokens. |
| `tokenType` | Required `typ` of the token. |
| `scopes` | The token must have all of them. |
| `roles` | The caller must have all of them in the active team. |
| `callers` | `user`, `service` or both. Default: users only. |
| `verifier` | Replaces the token checks. |
| `proofs` | Extra proofs. Each one must pass. |
| `problemDetails` | Answer with problem details (RFC 9457). |

`guards.login` takes `signIn`, and `guards.signedOut` takes the path for signed-in users. `guards.reject`, `guards.role` and `guards.scope` take `callers`, `expectation` and `problemDetails`. `guards.reject` also takes `proofs`, with the public `address` of the API and its `checkers`. `guards.role` also takes `team`. `guards.actor` takes `allowed`. `guards.role` and `guards.scope` take `problemDetails` only with `callers`, `expectation` or `proofs`. A guard refuses an option that it would not read with `config_invalid`, such as `signIn` outside the hosted mode.

`ZitadelRemoteVerifier` takes `cacheForSeconds` and `dialect`, and it needs `exp` in each introspection answer. `ZitadelHttpSignatureChecker` takes `clock`, `maxAgeSeconds` and `replay` (on by default, `false` turns it off). `ZitadelHttpSignatureSender` takes `clock` and `tag`. `ZitadelDPoPChecker` takes `algorithms`, `windowSeconds`, `nonce`, `allowBearer`, `maxProofsPerUser` (default 5000) and `clock` (see [stolen token protection](docs/stolen-token-protection.md)). `ZitadelDPoPSender` takes `clock`. `ZitadelWebhookVerifier` takes `toleranceSeconds`, `bodyLimit`, `decrypter`, `replay` (on by default, `false` turns it off) and `keys`.

### Tokens

`tokens.service` takes `scopes`, `resource`, `projects` and `credential`. `tokens.assertion` takes `scopes`, `resource` and `projects`.

### MCP

`ZitadelMcpEndpoint`:

| Option | Meaning |
| --- | --- |
| `resourceUrl` | Public address of the MCP endpoint. Required. |
| `metadataUrl` | Address of the resource metadata. |
| `verifier` | Replaces the token checks. |
| `audiences` | Accepted `aud` values. Default: `resourceUrl`. |
| `scopes` | Every call with a token needs them. |
| `callers` | Default: users only. |
| `bodyLimit` | Default 1 MiB, from 64 KiB to 16 MiB. |
| `hosts` | Accepted `Host` values. |
| `origins` | More accepted `Origin` values of browsers. The origin of `resourceUrl` is always accepted. |
| `anonymousListing` | Connect, list, and read and end a session without a token. Default true. At most 1,000 such sessions, then the least recently used one closes. |
| `visibleToEveryone` | List entries also to callers who cannot call them. Default false. |
| `rulesPerRequest` | Read the rules on every request. |
| `mfaAcrValues` | `acr` values that count as a second factor. |
| `proofs` | Extra proofs of each call. |
| `decider` | Asks a policy decision point for the COAZ questions. Give this or `authzen`. |
| `authzen` | Address of an AuthZEN decision point, with the default settings. Give this or `decider`. |
| `expressionEvaluator` | Fills mapping expressions. |

`ZitadelMcpClient` takes `appClientServers`, `registrations`, `store`, `redirectUrl`, `scopes`, `allowedIssuers`, `maxStepUps` and `serverScopes` (by default every scope of a server but the reserved `urn:zitadel:`, `team:` and `idp:` ones). A `store` of your own needs the `secrets` of the configuration, which seal its values: without them the client throws `config_invalid`.

### AuthZEN

`ZitadelAuthZenDecider` takes `endpoint`, `tokenSource`, `maxEvaluations` (default 20), `idEncoding` (`none` or `openfga`) and `timeoutMs`.

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens.

```ts
import { ZitadelAuth } from "@zitadel/auth";
import { ZitadelFakeIssuer } from "@zitadel/auth/testkit";

const issuer = await ZitadelFakeIssuer.create();
const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
const token = await issuer.token();
```

More: [testing](docs/testing.md).

## Examples

| Example | Start it |
| --- | --- |
| [`examples/web`](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/web/README.md) | `make serve`, with the mock login server. Needs Docker. |
| [`examples/hosted`](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/hosted/README.md) | `make serve`, with your own ZITADEL server |
| [`examples/api`](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/api/README.md) | `pnpm start`, with a fake login server |
| [`examples/mcp`](https://github.com/zitadel/nextgen/blob/main/packages/auth-node/examples/mcp/README.md) | `make demo`, with the mock login server and OpenFGA. Needs Docker. |
 The guides are in `docs/`, and [standards](docs/standards.md) lists the standards.

## License

MIT, see [LICENSE](LICENSE).
