/**
 * Shop's MCP server: the tools a customer's own agent (Claude, Codex, ...)
 * uses for the user who connected it. `@zitadel/sdk-resource/mcp` answers a
 * call without a good token with the 401 that sends the agent to sign in,
 * checks each tool's scope, and turns a pending or denied refund into words
 * the agent can act on.
 */
import { McpServer } from "@modelcontextprotocol/server";
import type { ZitadelCaller } from "@zitadel/sdk-resource";
import type { ZitadelMcp } from "@zitadel/sdk-resource/mcp";
import { z } from "zod";

import type { Decisions } from "./decisions";
import { READ_SCOPE, REFUND_SCOPE, refundOrder } from "./refunds";
import { listOrders, RefundError } from "./store";

type ToolResult = { content: Array<{ type: "text"; text: string }>; isError?: boolean };

const text = (value: unknown, isError = false): ToolResult => ({
  content: [
    { type: "text", text: typeof value === "string" ? value : JSON.stringify(value, null, 2) },
  ],
  ...(isError ? { isError: true } : {}),
});

/** The MCP server for one caller: the user who connected the agent. */
export function shopMcp(mcp: ZitadelMcp, decisions: Decisions, caller: ZitadelCaller): McpServer {
  const server = new McpServer({ name: "shop", version: "0.0.0" });

  server.registerTool(
    "list_orders",
    {
      title: "List orders",
      description:
        "The signed-in user's orders at Shop, with their amounts and whether they were refunded.",
      inputSchema: z.object({}),
    },
    mcp.tool({ scope: READ_SCOPE }, async () => text({ orders: listOrders(caller.userId) })),
  );
  server.registerTool(
    "refund_order",
    {
      title: "Refund an order",
      description:
        "Refund one of the user's orders in full. Shop's rules decide: small refunds go through, larger ones " +
        "need a person's approval (the answer has the link), the largest are denied. To resume one that waited " +
        "for approval, pass its decision_id.",
      inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }),
    },
    mcp.tool({ scope: REFUND_SCOPE }, async ({ order_id, decision_id }) => {
      try {
        const refund = await refundOrder(
          decisions,
          caller,
          order_id,
          decision_id ? { decisionId: decision_id } : {},
        );
        return text({ status: "refunded", refund });
      } catch (error) {
        if (error instanceof RefundError) {
          return text(error.message, true);
        }
        throw error;
      }
    }),
  );
  return server;
}

/** The `/mcp` route: 401 with the metadata header without a good token, the tools with one. */
export const mcpRoute = (
  mcp: ZitadelMcp,
  decisions: Decisions,
): ((request: Request) => Promise<Response>) =>
  mcp.handler((caller) => shopMcp(mcp, decisions, caller));
