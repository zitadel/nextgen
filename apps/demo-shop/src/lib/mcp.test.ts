import { createZitadelResource } from "@zitadel/sdk-resource";
import { zitadelMcp } from "@zitadel/sdk-resource/mcp";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mcpRoute } from "./mcp";
import { resetStore } from "./store";
import {
  API,
  BACK_CHANNEL,
  claims,
  fakeFetch,
  ISSUER,
  ISSUER_METADATA,
  RESOURCE,
  type Signer,
  signer,
} from "./testing";

beforeEach(resetStore);
afterEach(() => {
  vi.unstubAllGlobals();
});

// One key for the file: the SDK caches the JWKS by its URL.
let keys: Signer | undefined;

async function setup(decision: Record<string, unknown>, tokenClaims: Record<string, unknown> = {}) {
  keys ??= await signer();
  const served = keys;
  const fake = fakeFetch({
    [`GET ${ISSUER_METADATA}`]: () =>
      Response.json({ issuer: ISSUER, jwks_uri: `${BACK_CHANNEL}/jwks` }),
    [`GET ${BACK_CHANNEL}/jwks`]: () => Response.json(served.jwks),
    [`POST ${API}/decisions`]: () => Response.json(decision),
    [`POST ${API}/decisions/dec_1/outcome`]: () => Response.json({}),
  });
  // The SDK reads the issuer's metadata and keys with the global fetch.
  vi.stubGlobal("fetch", fake.fetch);
  const zitadel = createZitadelResource({
    issuer: ISSUER,
    resource: RESOURCE,
    clientId: "c",
    clientSecret: "s",
  });
  return {
    serve: mcpRoute(zitadelMcp(zitadel), zitadel),
    token: await served.sign(claims({ client_id: "client_claude", ...tokenClaims })),
  };
}

const rpc = (token: string | undefined, id: number, method: string, params: unknown = {}) =>
  new Request(RESOURCE, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      accept: "application/json, text/event-stream",
      "mcp-protocol-version": "2025-06-18",
      ...(token ? { authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({ jsonrpc: "2.0", id, method, params }),
  });

/** The JSON-RPC result of a response, whether it came as JSON or as one SSE event. */
async function resultOf(response: Response): Promise<Record<string, unknown>> {
  const text = await response.text();
  const data = text.startsWith("{")
    ? text
    : (text
        .split("\n")
        .find((line) => line.startsWith("data:"))
        ?.slice(5) ?? "");
  return (JSON.parse(data) as { result: Record<string, unknown> }).result;
}

const callTool = (token: string, name: string, args: unknown) =>
  rpc(token, 2, "tools/call", { name, arguments: args });

describe("Shop's MCP server", () => {
  it("challenges a call without a token with the metadata URL", async () => {
    const { serve } = await setup({});
    const response = await serve(rpc(undefined, 1, "tools/list"));
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toContain(
      'resource_metadata="http://shop.test/.well-known/oauth-protected-resource/mcp"',
    );
  });

  it("lists the user's orders", async () => {
    const { serve, token } = await setup({});
    const result = await resultOf(await serve(callTool(token, "list_orders", {})));
    const content = result.content as Array<{ text: string }>;
    expect(JSON.parse(content[0]?.text ?? "").orders).toHaveLength(3);
  });

  it("refunds when Zitadel allows", async () => {
    const { serve, token } = await setup({
      decision_id: "dec_1",
      status: "allowed",
      receipt: "receipt.dec_1",
    });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_user_1_1" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(JSON.parse(content[0]?.text ?? "")).toMatchObject({
      status: "refunded",
      refund: { orderId: "ord_user_1_1" },
    });
  });

  it("tells the agent a person must approve, with the link and the decision id", async () => {
    const { serve, token } = await setup({
      decision_id: "dec_1",
      status: "pending",
      approval: { url: "http://zitadel.test/approvals/apv_1" },
    });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_user_1_2" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(result.isError).toBeUndefined();
    expect(content[0]?.text).toContain("http://zitadel.test/approvals/apv_1");
    expect(content[0]?.text).toContain('decision_id "dec_1"');
    expect(result.structuredContent).toMatchObject({
      approval: {
        decision_id: "dec_1",
        status: "pending",
        action: "refund.create",
        context: { order_id: "ord_user_1_2" },
      },
    });
  });

  it("links the refund to the approval view", async () => {
    const { serve, token } = await setup({});
    const result = await resultOf(await serve(rpc(token, 1, "tools/list")));
    const tools = result.tools as Array<{ name: string; _meta?: { ui?: unknown } }>;
    expect(tools.find((tool) => tool.name === "refund_order")?._meta?.ui).toEqual({
      resourceUri: "ui://zitadel/approval",
    });
  });

  it("reports a deny as a tool error", async () => {
    const { serve, token } = await setup({ decision_id: "dec_1", status: "denied", rule: "large" });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_user_1_3" })),
    );
    expect(result.isError).toBe(true);
  });

  it("accepts a client credentials token that names the back-channel issuer", async () => {
    const { serve, token } = await setup({}, { iss: BACK_CHANNEL });
    const result = await resultOf(await serve(callTool(token, "list_orders", {})));
    expect(result.isError).toBeUndefined();
  });

  it("refuses a refund to a connection without refunds.write, and names the scope", async () => {
    const { serve, token } = await setup(
      { decision_id: "dec_1", status: "allowed", receipt: "receipt.dec_1" },
      { scope: "orders.read" },
    );
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_user_1_1" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(result.isError).toBe(true);
    expect(content[0]?.text).toContain("refunds.write");
  });

  it("lists a store's orders and refunds one when Zitadel allows the store's manager", async () => {
    const { serve, token } = await setup({
      decision_id: "dec_1",
      status: "allowed",
      receipt: "receipt.dec_1",
    });
    const listed = await resultOf(
      await serve(callTool(token, "list_store_orders", { store_id: "s1" })),
    );
    const orders = JSON.parse((listed.content as Array<{ text: string }>)[0]?.text ?? "").orders;
    expect(orders.map((order: { id: string }) => order.id)).toContain("ord_8812_2");
    const result = await resultOf(
      await serve(callTool(token, "refund_store_order", { order_id: "ord_8812_2" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(JSON.parse(content[0]?.text ?? "")).toMatchObject({
      status: "refunded",
      refund: { orderId: "ord_8812_2", userId: "u_8812" },
    });
  });

  it("reports a denied store refund as a tool error", async () => {
    const { serve, token } = await setup({
      decision_id: "dec_1",
      status: "denied",
      rule: "not_manager",
    });
    const result = await resultOf(
      await serve(callTool(token, "refund_store_order", { order_id: "ord_8812_3" })),
    );
    expect(result.isError).toBe(true);
  });
});
