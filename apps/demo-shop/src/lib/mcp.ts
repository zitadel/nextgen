/**
 * Shop's MCP server: the tools a customer's own agent (Claude, Codex, ...)
 * uses for the user who connected it. Every call carries a token Zitadel
 * issued for Shop's API; a refund is decided by Zitadel like any other. The
 * `./mcp` glue of `@zitadel/sdk-resource` will own the auth half; until the
 * Attach lane lands it, this file does it with the stand-in.
 */
import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { z } from "zod";

import { READ_SCOPE, REFUND_SCOPE, refundOrder } from "./refunds";
import {
  ZitadelApprovalPending,
  type ZitadelCaller,
  ZitadelDenied,
  type ZitadelResource,
  ZitadelUnauthorized,
} from "./sdk-resource";
import { listOrders, RefundError } from "./store";

type ToolResult = { content: Array<{ type: "text"; text: string }>; isError?: boolean };

const text = (value: unknown, isError = false): ToolResult => ({
  content: [
    { type: "text", text: typeof value === "string" ? value : JSON.stringify(value, null, 2) },
  ],
  ...(isError ? { isError: true } : {}),
});

/** A tool's answer when Zitadel did not allow it outright: words an agent can act on. */
function refusal(error: unknown): ToolResult {
  if (error instanceof ZitadelApprovalPending) {
    return text(
      `A person must approve this refund first. Ask the user to have it approved at ${error.url}, ` +
        `then call refund_order again with decision_id "${error.decisionId}".`,
    );
  }
  if (error instanceof ZitadelDenied) {
    return text(`Refund denied by Shop's rules${error.rule ? ` (rule ${error.rule})` : ""}.`, true);
  }
  if (error instanceof RefundError) {
    return text(error.message, true);
  }
  throw error;
}

export function shopMcp(zitadel: ZitadelResource, caller: ZitadelCaller): McpServer {
  const mcp = new McpServer({ name: "shop", version: "0.0.0" });
  const missing = (scope: string): ToolResult | undefined =>
    caller.scopes.includes(scope)
      ? undefined
      : text(`This connection lacks the scope ${scope}.`, true);

  mcp.registerTool(
    "list_orders",
    {
      title: "List orders",
      description:
        "The signed-in user's orders at Shop, with their amounts and whether they were refunded.",
      inputSchema: z.object({}),
    },
    async () => missing(READ_SCOPE) ?? text({ orders: listOrders(caller.userId) }),
  );
  mcp.registerTool(
    "refund_order",
    {
      title: "Refund an order",
      description:
        "Refund one of the user's orders in full. Shop's rules decide: small refunds go through, larger ones " +
        "need a person's approval (the answer has the link), the largest are denied. To resume one that waited " +
        "for approval, pass its decision_id.",
      inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }),
    },
    async ({ order_id, decision_id }) => {
      const lacking = missing(REFUND_SCOPE);
      if (lacking) {
        return lacking;
      }
      try {
        const refund = await refundOrder(
          zitadel,
          caller,
          order_id,
          decision_id ? { decisionId: decision_id } : {},
        );
        return text({ status: "refunded", refund });
      } catch (error) {
        return refusal(error);
      }
    },
  );
  return mcp;
}

/** The `/mcp` route: 401 with the metadata header without a good token, the tools with one. */
export function mcpRoute(zitadel: ZitadelResource): (request: Request) => Promise<Response> {
  const handler = createMcpHandler((ctx) =>
    shopMcp(zitadel, ctx.authInfo?.extra?.caller as ZitadelCaller),
  );
  return async (request) => {
    let caller: ZitadelCaller;
    try {
      caller = await zitadel.verify(request);
    } catch (error) {
      if (error instanceof ZitadelUnauthorized) {
        return zitadel.unauthorized({ scope: `${READ_SCOPE} ${REFUND_SCOPE}` });
      }
      throw error;
    }
    return handler.fetch(request, {
      authInfo: {
        token: caller.token,
        clientId: caller.clientId,
        scopes: [...caller.scopes],
        resourceMetadataUrl: zitadel.metadataUrl(),
        extra: { caller },
      },
    });
  };
}
