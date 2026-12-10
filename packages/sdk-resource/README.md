# @zitadel/sdk-resource

Protect an API or MCP server with Zitadel. It verifies the access tokens clients bring, answers a
request without one so the client finds where to sign in, serves the API's protected-resource
metadata (RFC 9728), and wires all of that into the TypeScript MCP SDK.

## Installation

```bash
pnpm add @zitadel/sdk-resource@latest
```

## Requirements

Peer dependencies: `@modelcontextprotocol/server >=2.4`, for the `./mcp` entry only.

TypeScript ≥ 5.0, the floor shared by every SDK; see the [compatibility notes](https://github.com/zitadel/nextgen/blob/main/packages/AGENTS.md).

It runs on the Fetch API (`Request`, `Response`), Web Crypto and `fetch`, as Node 18 and later
provide them. It needs no framework.

## Entry points

| Entry | What it holds |
| --- | --- |
| `@zitadel/sdk-resource` | `createZitadelResource`, the caller and option types, and the errors |
| `@zitadel/sdk-resource/mcp` | `zitadelMcp`, the glue for `@modelcontextprotocol/server` |

## Declare the API

Zitadel issues a token for an API only once the project declares it, in the `apis` of an
application of its login config (`applyLoginConfig`). The `identifier` is the URL clients ask for
as `resource`, and the `aud` of their tokens:

```jsonc
{
  "slug": "shop",
  "name": "Shop",
  "clients": [{ "slug": "mcp", "type": "confidential", "grant_types": ["client_credentials"], "secret": "${{ SHOP_MCP_SECRET }}" }],
  "apis": [
    {
      "slug": "support",
      "identifier": "https://shop.example/mcp",
      "kind": "mcp",
      "name": "Shop support",
      "third_party": true,
      "clients": ["mcp"],
      "scopes": [{ "name": "orders.read", "description": "See your orders" }]
    }
  ]
}
```

`third_party: true` lets MCP clients that nobody registered (Claude, Codex, ...) sign a person in
with a client ID metadata document. The person sees the API's `name` and each scope's
`description` on the consent screen.

## Usage

```ts
import { createZitadelResource, ZitadelUnauthorized } from "@zitadel/sdk-resource";

const zitadel = createZitadelResource({
  issuer: process.env.ZITADEL_ISSUER!, // the project's issuer
  resource: "https://shop.example/api", // the API's identifier
  scopes: ["orders.read"],
});

export async function GET(request: Request): Promise<Response> {
  try {
    const caller = await zitadel.verify(request);
    return Response.json(await listOrders(caller.userId));
  } catch (error) {
    if (error instanceof ZitadelUnauthorized) {
      return zitadel.unauthorized();
    }
    throw error;
  }
}
```

Serve `zitadel.metadata()` as JSON at `zitadel.metadataUrl()`.

## An MCP server

```ts
import { McpServer } from "@modelcontextprotocol/server";
import { createZitadelResource } from "@zitadel/sdk-resource";
import { zitadelMcp } from "@zitadel/sdk-resource/mcp";
import { z } from "zod";

const zitadel = createZitadelResource({
  issuer: process.env.ZITADEL_ISSUER!,
  resource: "https://shop.example/mcp",
  scopes: ["orders.read"],
  name: "Shop support",
});
const mcp = zitadelMcp(zitadel);

// The MCP endpoint, at the API's identifier.
export const POST = mcp.handler((caller) => {
  const server = new McpServer({ name: "shop", version: "1.0.0" });
  server.registerTool(
    "list_orders",
    { description: "The user's orders", inputSchema: z.object({}) },
    mcp.tool({ scope: "orders.read" }, async () => ({
      content: [{ type: "text", text: JSON.stringify(await listOrders(caller.userId)) }],
    })),
  );
  return server;
});

// At /.well-known/oauth-protected-resource/mcp.
export const metadata = () => mcp.metadataResponse();
```

An MCP client that calls without a token gets `401` with
`WWW-Authenticate: Bearer resource_metadata="…"`, reads the metadata, finds the project's issuer,
signs the person in there, and calls again with a token. The types and their doc comments hold
the rest.

### Actions that wait for a person

A tool whose action asks Zitadel's rules first (`zitadel.decided`) may get `ask`: a person must
approve. `mcp.tool` turns that into a result that gives the agent the approval link and the
`decision_id` to call again with. Pass `_meta: mcp.approvalView` to `registerTool` and hosts that
speak MCP Apps, such as Claude, also show the approval view beside the result: the action and its
context, the rule, how many have approved, and an Approve button that opens Zitadel's approval page
in the browser (a passkey cannot run inside the view). The view follows the decision through a
status tool that only views can call, and tells the agent to call the tool again once it is
granted.

```ts
server.registerTool(
  "refund_order",
  { inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }), _meta: mcp.approvalView },
  mcp.tool({ scope: "refunds.write" }, async ({ order_id, decision_id }, ctx) => {
    const refund = await zitadel.decided(mcp.caller(ctx), "refund.create", { order_id }, () =>
      payments.refund(order_id), decision_id ? { decisionId: decision_id } : {});
    return { content: [{ type: "text", text: JSON.stringify(refund) }] };
  }),
);
```

### Receipts

`decided` hands `run` the decision's receipt, a JWS the project signed that records the answer, the
rule, the caller and the approvals; `ZitadelDenied.receipt` carries a denial's. Store it with what
the action did. `zitadel.verifyReceipt(receipt, { context })` checks it later against the issuer's
keys, for this API and that context, and throws `ZitadelInvalidReceipt` when it does not hold. A
receipt has no expiry and `verify` never takes one for an access token.

```ts
await zitadel.decided(caller, "refund.create", context, (receipt) =>
  payments.refund(order_id, { metadata: { zitadel_receipt: receipt } }));

const receipt = await zitadel.verifyReceipt(stored.receipt, { context: stored.context });
```

### When an approval is decided

Point a webhook destination of the project at your server (`createDestination`), and Zitadel
delivers its events there, `authz.approval.closed` among them, when an approval is granted,
declined or expires. `zitadel.verifyEvents(request, { secret })` checks the delivery's
`Zitadel-Signature` and returns the events; it throws `ZitadelInvalidSignature` for one that is not
signed with the destination's secret or is older than five minutes. A failed delivery comes again,
so do each event's work once, by its `id`. Delivery runs every few seconds on a long-running server
and about once a minute on the cloud, and a granted approval allows its action for five minutes.

```ts
export async function POST(request: Request): Promise<Response> {
  const events = await zitadel.verifyEvents(request, { secret: process.env.ZITADEL_EVENTS_SECRET! });
  for (const event of events) {
    if (event.type === "authz.approval.closed") {
      await notify(String(event.payload.decision_id), String(event.payload.status));
    }
  }
  return new Response(null, { status: 204 });
}
```
