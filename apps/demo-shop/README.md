# demo-shop

**Shop** is the sample product of the agent-native MVP
([contracts](../../docs/design/api/agent-authority.md)). It has orders, a web
app its users sign in to, an MCP server their own agents connect to, and a
support agent that refunds orders for them. Zitadel issues every token and
decides every refund: up to $500 yes, up to $5,000 after a person approves,
above that no.

The story harness ([`apps/agent-e2e`](../agent-e2e)) runs the MVP's five steps
against it.

## What is in it

| Path | What it does |
| --- | --- |
| `/signin`, `/callback`, `/signout` | The `web` client's authorization code flow with PKCE. The issuer sends the browser to `/login`, where the sdk-next widget signs the user in. The access token stays on the server ([contracts §2](../../docs/design/api/agent-authority.md#2-agent-identities-and-delegation)). |
| `/orders` | The user's orders. "Ask support for a refund" hands the user to the support agent. |
| `/mcp` | The MCP server: `list_orders`, `refund_order`. 401 with `resource_metadata` without a token. |
| `/.well-known/oauth-protected-resource/mcp` | Its RFC 9728 metadata. |
| `/api/orders`, `/api/refunds` | The same, over HTTP, for a user's token or a client acting for the user. |
| `/api/support/users/{id}/orders` | Any user's orders, for the support agent acting as itself. |
| [`src/lib/support-agent.ts`](src/lib/support-agent.ts) | The scripted support agent: client credentials to look the order up, token exchange to refund for the user, resume by `decision_id` after an approval. |
| [`src/lib/zitadel.ts`](src/lib/zitadel.ts) | Shop's API as [`@zitadel/sdk-resource`](../../packages/sdk-resource) protects it: token verification, the 401 and the metadata, and the MCP glue of `@zitadel/sdk-resource/mcp`. |
| [`src/lib/decisions.ts`](src/lib/decisions.ts) | Asks Zitadel's decision API ([§3](../../docs/design/api/agent-authority.md#3-decisions-at-use)) and throws the package's errors. It stands in for the package's `decided` until the Decisions lane fills that in. |

Orders live in memory; every user starts with three: $120, $600 and $6,000,
one for each refund rule.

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
