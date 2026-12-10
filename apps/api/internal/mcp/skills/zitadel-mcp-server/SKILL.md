---
name: zitadel-mcp-server
description: >-
  Protect an MCP server (or an HTTP API) with Zitadel, so that MCP clients
  such as Claude or Codex sign a person in, ask for consent and call its
  tools with a token: declare the API in the login config with
  applyLoginConfig, then wire @zitadel/sdk-resource into the server. Use it
  whenever the user asks to add auth, sign-in or OAuth to an MCP server or
  an API that agents call.
---

# Protect an MCP server

An MCP client finds out how to sign in from the server itself: a call
without a token gets `401` with `WWW-Authenticate: Bearer
resource_metadata="…"`, the metadata names the project's issuer, and the
client signs the person in there, asks for the API's scopes, and calls again
with a token whose `aud` is the server's URL. Zitadel issues that token only
for an API the project declares, and `@zitadel/sdk-resource` checks it on
every call.

```mermaid
sequenceDiagram
  participant C as Claude
  participant S as Shop MCP server
  participant Z as Zitadel (Shop's issuer)
  participant P as Customer
  C->>S: tools/call, no token
  S-->>C: 401, WWW-Authenticate: Bearer resource_metadata="…"
  C->>S: GET /.well-known/oauth-protected-resource/mcp
  S-->>C: resource, authorization_servers, scopes_supported
  C->>Z: authorize with resource and scope
  Z->>P: sign in, then consent with the scope descriptions
  P-->>Z: approve
  Z-->>C: authorization code
  C->>Z: token request with the code and resource
  Z-->>C: access token (typ at+jwt, aud = the API's identifier)
  C->>S: tools/call, Authorization: Bearer <token>
  S->>S: verify signature, iss, aud, expiry and scope
  S-->>C: tool result
```

## 1. Sign-in first

The issuer sends the person to the app's own sign-in page, so the app needs
one: follow `skill://zitadel-nextjs/SKILL.md` to its end (project, origin,
proxy, login page). Behind the SDK's proxy the project's issuer is the app's
origin, then `/__nextgen/oauth/`, then the project id, such as
`http://localhost:3000/__nextgen/oauth/proj_…`.

## 2. Declare the API

`apis` live on an application of the login config; read
`skill://zitadel-login-config/SKILL.md` for how to apply. Pick:

- `identifier`: the MCP endpoint's full URL, such as
  `http://localhost:3000/mcp`. It is the `resource` clients ask for and the
  `aud` of their tokens, so it must be the URL they call. `https` in
  production; `http` only on `localhost`.
- `scopes`: one per kind of access, each with the `description` the person
  reads on the consent screen ("See your orders"). Not `openid`, `profile`,
  `email` or `offline_access`.
- `third_party: true`, so MCP clients that nobody registered (Claude, Codex,
  ...) may ask for it. Without it only the application's own first-party
  clients may.
- `access_token_lifetime`: `5m` unless the user asks; at most `1h`.

An application of the login config needs a client. Store its secret first
with `setVariables` (`secret: true`), never in the document:

```json
{"project_id": "proj_…",
 "body": {"expected_version": "rel_…", "message": "protect the MCP server",
  "set": {
   "oauth": {"enabled": true},
   "applications": [{
    "slug": "shop", "name": "Shop",
    "clients": [{"slug": "mcp", "client_id": "shop-mcp", "type": "confidential",
                 "grant_types": ["client_credentials"],
                 "secret": "${{ SHOP_MCP_SECRET }}"}],
    "apis": [{
     "slug": "support", "identifier": "http://localhost:3000/mcp", "kind": "mcp",
     "name": "Shop support", "third_party": true, "clients": ["mcp"],
     "scopes": [{"name": "orders.read", "description": "See your orders"},
                {"name": "refunds.write", "description": "Refund your orders"}]}]}]}}}
```

A refusal names the field. An `identifier` another application of the
project declares is refused; so is an `apis` on an application registered
on its own.

## 3. Wire the server

```bash
npm install @zitadel/sdk-resource @modelcontextprotocol/server zod
```

`@zitadel/sdk-resource` is not on npm yet. If the install fails with
`404`, tell the user so; inside the Zitadel repository depend on it as
`"@zitadel/sdk-resource": "workspace:*"`.

`.env.local`:

```bash
ZITADEL_ISSUER=http://localhost:3000/__nextgen/oauth/<project id>
```

`lib/zitadel.ts`, created once and shared:

```ts
import { createZitadelResource } from "@zitadel/sdk-resource";
import { zitadelMcp } from "@zitadel/sdk-resource/mcp";

export const zitadel = createZitadelResource({
  issuer: process.env.ZITADEL_ISSUER!,
  resource: "http://localhost:3000/mcp", // the API's identifier
  scopes: ["orders.read", "refunds.write"],
  name: "Shop support",
});
export const mcp = zitadelMcp(zitadel);
```

`app/mcp/route.ts`, the MCP endpoint at the identifier:

```ts
import { McpServer } from "@modelcontextprotocol/server";
import { z } from "zod";
import { mcp } from "@/lib/zitadel";

const handler = mcp.handler((caller) => {
  const server = new McpServer({ name: "shop", version: "1.0.0" });
  server.registerTool(
    "list_orders",
    { description: "The signed-in user's orders", inputSchema: z.object({}) },
    mcp.tool({ scope: "orders.read" }, async () => ({
      content: [{ type: "text", text: JSON.stringify(await listOrders(caller.userId)) }],
    })),
  );
  return server;
});
export { handler as GET, handler as POST, handler as DELETE };
```

`app/.well-known/oauth-protected-resource/mcp/route.ts`, the metadata
(RFC 9728), at the identifier's path below
`/.well-known/oauth-protected-resource`:

```ts
import { mcp } from "@/lib/zitadel";

export const GET = () => mcp.metadataResponse();
```

`caller.userId` is the person the client acts for; scope each tool's data to
it. `mcp.tool({ scope })` refuses a call whose token lacks the scope. A tool
whose action can wait for a person's approval (`zitadel.decided` answers
`ask`) passes `_meta: mcp.approvalView` to `registerTool`: Claude then shows
the approval with an Approve button that opens Zitadel's approval page, and
tells the agent to call again with the `decision_id` once it is granted. For an
HTTP API without MCP, call `zitadel.verify(request)` in each handler and
answer a `ZitadelUnauthorized` with `zitadel.unauthorized()`; a missing
scope with `zitadel.unauthorized({ error: "insufficient_scope", scope })`
(`403`). A call that needs a limit or a person's approval, such as a large
refund, goes through `zitadel.decided(caller, action, context, run)`, with
the API's `actions` and rules declared in the login config: the
`zitadel-login-config` skill's `references/decisions.md` has the rules,
approvers and the flow.

## 4. Check it

1. `curl -i -X POST http://localhost:3000/mcp` answers `401` with
   `resource_metadata`, and that URL answers JSON whose
   `authorization_servers` is the issuer.
2. `claude mcp add --transport http shop http://localhost:3000/mcp`, then
   `/mcp` in Claude Code: the browser opens the app's sign-in page, then the
   consent screen with the API's name and scope descriptions; after
   approving, the tools are listed and `list_orders` answers.
3. A tool that answers "lacks the scope" means the person did not grant it;
   `invalid_target` at sign-in means the client asked for a `resource` that
   is not the `identifier`, and `invalid_scope` a scope the API does not
   define.

## 5. Let an agent act for the user

A backend agent of the same app (a support agent, say) gets its own
token from the issuer's `token_endpoint`, `<issuer>/token`, with a
confidential client of the same application:

- **As itself**: give the client `"grant_types": ["client_credentials"]`
  and post `grant_type=client_credentials`, `resource=<identifier>`,
  `scope=<scopes>` with HTTP Basic. The token's `sub` is the client; use it
  for work that belongs to nobody.
- **For the signed-in user**: give it
  `urn:ietf:params:oauth:grant-type:token-exchange` and post that
  `grant_type` with `subject_token=<the user's access token>`,
  `subject_token_type=urn:ietf:params:oauth:token-type:access_token`,
  `resource` and `scope`. The user's token must come from a client of the
  same application, through the code flow; its scopes cap the new one. The
  new token has `sub` = the user, `act.sub` = the agent's client, and a
  `delegation_id`; it ends with the user's session. In a tool,
  `caller.act` names the agent and `caller.userId` the user.

Every token for a user stands under a delegation. `listDelegations`
(filter by `user_id`, `client_id`, `type`, `active`) shows them;
`revokeDelegation` ends one, its children and every token under them.
Confirm with the user before revoking. `skill://zitadel-who-allowed/SKILL.md`
traces an action back to its delegation. For Claude signing a company's
people in without a sign-in page (Enterprise Managed Auth), read
`skill://zitadel-team-sso/SKILL.md`.

## 6. Sign in users your app already has

When the app has its own users (its own login, or another provider), the
person should not sign in twice. The app's server vouches for whoever is
signed in to the app: while the sign-in flow runs on the app's sign-in page,
it tells Zitadel the app's own user id, and Zitadel signs in the user linked
to it, or creates and links one. A third-party client such as Claude still
gets the consent screen.

```mermaid
sequenceDiagram
  participant C as Claude
  participant M as Shop MCP server
  participant Z as Zitadel (Shop's issuer)
  participant P as Shop sign-in page
  participant S as Shop server (SDK)
  C->>M: tools/call, no token
  M-->>C: 401 with resource_metadata
  C->>Z: authorize with resource and scope
  Z->>P: browser to Shop's sign-in page
  P->>S: POST /flows (widget, through the SDK proxy)
  S->>Z: createFlow
  Z-->>S: flow and its cookie
  S->>S: who is signed in to Shop? (Shop's own session)
  S->>Z: vouchFlow with the flow cookie, HTTP Basic as client web
  Z->>Z: find app:shop link for the id, or create and link a user
  Z-->>S: consent step, vouch {user_id, created}
  S-->>P: consent step
  P->>Z: accept
  Z-->>C: authorization code, then a token with app_sub
  C->>M: tools/call with the token
  M->>M: caller.appUserId is Shop's id of the user
```

1. In the login config, give the application `vouch`: `clients` (slugs of
   its `confidential` clients that may vouch), `create` (`auto` creates a
   user the app vouches for with no link yet; `link_only` signs in only
   users already linked, and answers `404 vouch.user_unknown` otherwise),
   optionally `schema` (the `objectType` of a user schema of the project
   that a created user follows; the flow's by default; one the project does
   not have is refused with `400 release.unresolved_reference`). Only an
   application of the login config vouches.
2. In the app's server, give the SDK's sign-in proxy a `vouch` callback
   that returns the app's signed-in user, `{ id, email?, emailVerified?,
   name? }`, or
   `null`, and the vouching client's credentials, `clientId` and
   `clientSecret` (defaults `ZITADEL_CLIENT_ID` and
   `ZITADEL_CLIENT_SECRET`; keep the secret in the server's environment):

   ```ts
   // the options of the SDK's proxy: zitadelMiddleware, createZitadelHandle, …
   {
     vouch: async (request) => {
       const me = await getSessionUser(request); // the app's own session
       return me ? { id: me.id, email: me.email, name: me.name } : null;
     },
   }
   ```

   `emailVerified: true` records the email as the user's verified email
   when it is the user's email attribute in Zitadel.

   The proxy then vouches on the widget's own `POST /flows` from the app's
   pages; for `null`, an unknown user under `link_only`, a taken email or
   any failure the person signs in as usual. With the Nuxt module, answer
   the `zitadel:vouch` Nitro hook in a server plugin instead
   (`answer.user = …`) and set `NUXT_ZITADEL_CLIENT_ID` and
   `NUXT_ZITADEL_CLIENT_SECRET`. `id` is required (at most 255 bytes);
   `email` and `name` fill the schema's `email` and `name` when a user is
   created, and are ignored otherwise. Without a server SDK, call
   `POST /api/v1/flows/{flow_id}/vouch` yourself with HTTP Basic as the
   client, the browser's `_zflow_{flow_id}` cookie and
   `{"user": {"id": "…"}}`, and hand the browser the answer and its
   `Set-Cookie`.
3. In the MCP server, `caller.appUserId` is the app's id of the user (the
   token's `app_sub`) on tokens for this application's APIs; `caller.userId`
   stays Zitadel's, which decisions compare.

Answers to expect: `409 vouch.email_taken` when another user holds the email
(vouching never merges accounts: let the person sign in as usual), `404
flow.not_found` for a flow that is finished, is not a sign-in or sign-up,
started off the project's origins, or was called without its cookie, `403
vouch.not_allowed` for a client `vouch.clients` does not name, `401
vouch.client_unauthorized` for a wrong secret (the SDK logs these two on
the app's server log). A vouch signs in and nothing more: an approval still
needs a fresh passkey or SSO sign-in, and a vouch stands for one credential
only: a login config that asks for a second one answers with the step that
asks for it. The user's identity links (`listUserIdentityLinks`) show the link with `source`
`app:<application slug>`.
