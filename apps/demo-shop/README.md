# demo-shop

**Shop** is the sample product of the agent-native MVP
([contracts](../../docs/design/api/agent-authority.md)). It has orders, a web
app its users sign in to, an MCP server their own agents connect to, and a
support agent that refunds orders for them. Zitadel issues every token and
decides every refund: up to $500 yes, up to $5,000 after a person approves,
above that no.

Shop also had users of its own before Zitadel arrived: a users table with
bcrypt hashes and its own password sign-in. The on-ramp
([contracts](../../docs/design/api/on-ramp.md)) brings them to Zitadel
without a new password.

The story harness ([`apps/agent-e2e`](../agent-e2e)) runs the MVP's five steps
and the on-ramp's against it.

## What is in it

| Path | What it does |
| --- | --- |
| `/`, `/account/signin` | Shop's own sign-in: email and password against [its users table](src/lib/users.ts), then a signed `shop_account` cookie ([`src/lib/account.ts`](src/lib/account.ts)). No token, so the support agent cannot act for such a user until they sign in through Zitadel. |
| `/forgot` | "Forgot password?" from `/login`: the same widget with `purpose="recovery"` runs the project's password reset flow, then sends the browser back to `/signin`. |
| `/signin`, `/callback`, `/signout` | The `web` client's authorization code flow with PKCE. The issuer sends the browser to `/login`, where the sdk-next widget signs the user in. The access token stays on the server ([contracts §2](../../docs/design/api/agent-authority.md#2-agent-identities-and-delegation)). |
| `/orders` | The user's orders. "Ask support for a refund" hands the user to the support agent. |
| `/mcp` | The MCP server: `list_orders`, `refund_order`. 401 with `resource_metadata` without a token. |
| `/.well-known/oauth-protected-resource/mcp` | Its RFC 9728 metadata. |
| `/api/orders`, `/api/refunds` | The same, over HTTP, for a user's token or a client acting for the user. |
| `/api/support/users/{id}/orders` | Any user's orders, for the support agent acting as itself. |
| [`src/lib/support-agent.ts`](src/lib/support-agent.ts) | The scripted support agent: client credentials to look the order up, token exchange to refund for the user, resume by `decision_id` after an approval. |
| [`src/lib/zitadel.ts`](src/lib/zitadel.ts) | Shop's API as [`@zitadel/sdk-resource`](../../packages/sdk-resource) protects it: token verification, the 401 and the metadata, the decision call of `decided` ([§3](../../docs/design/api/agent-authority.md#3-decisions-at-use)), and the MCP glue of `@zitadel/sdk-resource/mcp`. |

Orders live in memory, kept under Shop's own user id when the token carries
it (`appUserId`, on-ramp §2), else Zitadel's; every user starts with three:
$120, $600 and $6,000, one for each refund rule.

## Shop's own users

| id | email | password |
| --- | --- | --- |
| `u_8812` | ana@example.com | `ana-shop-2026` |
| `u_8813` | ben@example.com | `ben-shop-2026` |
| `u_8814` | cara@example.com | `cara-shop-2026` |

The passwords are a demo's and public. A deployment sets
`SHOP_SESSION_SECRET`, the key Shop signs its own session cookie with;
without it Shop uses a fixed development key.

When someone signed in with Shop's own password starts a Zitadel sign-in,
such as an agent connecting to Shop's MCP server, Shop's proxy vouches for
them ([`src/lib/vouch.ts`](src/lib/vouch.ts)) with the `web` client's
credentials, so they are not asked for a password again. Zitadel links them by
Shop's id, and tokens for Shop's API carry it as `app_sub`, which Shop reads
as `caller.appUserId`. The login config turns this on with
`"vouch": { "clients": ["web"], "create": "auto" }` on the `shop`
application ([guide](../docs/content/docs/guides/existing-users.mdx#sign-in-through-your-app)).

## Run it

1. Start the server from the repository root: `pnpm run server -- start`.
2. Create a project for Shop, with `http://localhost:3003` as its origin
   (`createProject` over MCP, or `POST /api/v1/projects`).
3. Store each client's secret as a secret variable (`setVariables`, body
   `{"SHOP_WEB_SECRET": {"value": "…", "secret": true}}`), then apply Shop's
   application with `applyLoginConfig`. Each client names its `client_id` and
   takes its secret as `"${{ SHOP_WEB_SECRET }}"`. Apply the three clients and the
   API of [contracts §1](../../docs/design/api/agent-authority.md#1-protected-apis-and-mcp-servers),
   with `identifier` `http://localhost:3003/mcp`, the `web` client's
   `redirect_uris` `["http://localhost:3003/callback"]`, and the
   `refund.create` action of §3.
4. Copy `.env.example` to `.env.local` and fill in the project id and the
   three clients' ids and secrets.
5. `turbo run dev --filter=@zitadel/demo-shop`, then open
   <http://localhost:3003>.

The story harness does steps 2 to 4 itself.

## Checks

```sh
turbo run typecheck lint test --filter=@zitadel/demo-shop
```

The unit tests cover the decisions client, the refund path, the support agent
and the MCP server against a fake Zitadel. The live behaviour is the harness's job.
