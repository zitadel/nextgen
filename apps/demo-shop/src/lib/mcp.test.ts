import { beforeEach, describe, expect, it } from "vitest";

import { mcpRoute } from "./mcp";
import { createZitadelResource } from "./sdk-resource";
import { resetStore } from "./store";
import { API, claims, fakeFetch, ISSUER, RESOURCE, signer } from "./testing";

beforeEach(resetStore);

async function setup(decision: Record<string, unknown>) {
  const keys = await signer();
  const fake = fakeFetch({
    [`GET ${ISSUER}/jwks`]: () => Response.json(keys.jwks),
    [`POST ${API}/decisions`]: () => Response.json(decision),
    [`POST ${API}/decisions/dec_1/outcome`]: () => Response.json({}),
  });
  const zitadel = createZitadelResource({
    issuer: ISSUER,
    resource: RESOURCE,
    clientId: "c",
    clientSecret: "s",
    apiUrl: API,
    fetch: fake.fetch,
  });
  return {
    serve: mcpRoute(zitadel),
    token: await keys.sign(claims({ client_id: "client_claude" })),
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
    const { serve, token } = await setup({ decision_id: "dec_1", decision: "allow" });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_1" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(JSON.parse(content[0]?.text ?? "")).toMatchObject({
      status: "refunded",
      refund: { orderId: "ord_1" },
    });
  });

  it("tells the agent a person must approve, with the link and the decision id", async () => {
    const { serve, token } = await setup({
      decision_id: "dec_1",
      decision: "ask",
      approval: { url: "http://zitadel.test/approvals/apv_1" },
    });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_2" })),
    );
    const content = result.content as Array<{ text: string }>;
    expect(result.isError).toBeUndefined();
    expect(content[0]?.text).toContain("http://zitadel.test/approvals/apv_1");
    expect(content[0]?.text).toContain('decision_id "dec_1"');
  });

  it("reports a deny as a tool error", async () => {
    const { serve, token } = await setup({ decision_id: "dec_1", decision: "deny", rule: "large" });
    const result = await resultOf(
      await serve(callTool(token, "refund_order", { order_id: "ord_3" })),
    );
    expect(result.isError).toBe(true);
  });
});
