/**
 * Shop's MCP server: the tools a customer's own agent (Claude, Codex, ...)
 * uses for the user who connected it. `@zitadel/sdk-resource/mcp` answers a
 * call without a good token with the 401 that sends the agent to sign in,
 * checks each tool's scope, and turns a pending or denied refund into words
 * the agent can act on, and, in a host that speaks MCP Apps, into the approval
 * view with an Approve button.
 */
import { McpServer } from "@modelcontextprotocol/server";
import type { ZitadelCaller } from "@zitadel/sdk-resource";
import type { ZitadelMcp } from "@zitadel/sdk-resource/mcp";
import { z } from "zod";

import { type Decides, READ_SCOPE, REFUND_SCOPE, refundOrder, refundStoreOrder } from "./refunds";
import { shopperId } from "./shopper";
import { listOrders, listStoreOrders, RefundError, STORES } from "./store";

type ToolResult = { content: Array<{ type: "text"; text: string }>; isError?: boolean };

const text = (value: unknown, isError = false): ToolResult => ({
  content: [
    { type: "text", text: typeof value === "string" ? value : JSON.stringify(value, null, 2) },
  ],
  ...(isError ? { isError: true } : {}),
});

/** The MCP server for one caller: the user who connected the agent. */
export function shopMcp(mcp: ZitadelMcp, decisions: Decides, caller: ZitadelCaller): McpServer {
  const server = new McpServer({ name: "shop", version: "0.0.0" });

  server.registerTool(
    "list_orders",
    {
      title: "List orders",
      description:
        "The signed-in user's orders at Shop, with their amounts and whether they were refunded.",
      inputSchema: z.object({}),
    },
    mcp.tool({ scope: READ_SCOPE }, async () => text({ orders: listOrders(shopperId(caller)) })),
  );
  server.registerTool(
    "refund_order",
    {
      title: "Refund an order",
      description:
        "Refund one of the user's orders in full. Shop's rules decide: small refunds go through, larger ones " +
        "wait for one of Shop's approvers, never the user the refund is for (the answer has the link to share " +
        "with them), the largest are denied. To resume one that waited for approval, pass its decision_id.",
      inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }),
      // A refund that waits for an approver shows the approval view in hosts that speak MCP Apps.
      _meta: mcp.approvalView,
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
  server.registerTool(
    "list_store_orders",
    {
      title: "List a store's orders",
      description: `The orders a store of Shop took, from all its customers. Stores: ${STORES.map((store) => `${store.id} (${store.name})`).join(", ")}.`,
      inputSchema: z.object({ store_id: z.string() }),
    },
    mcp.tool({ scope: READ_SCOPE }, async ({ store_id }) =>
      text({ orders: listStoreOrders(store_id) }),
    ),
  );
  server.registerTool(
    "refund_store_order",
    {
      title: "Refund an order of your store",
      description:
        "Refund, in full, an order a customer placed at a store the user runs. Zitadel decides whether the " +
        "user manages the order's store; anyone else is denied.",
      inputSchema: z.object({ order_id: z.string(), decision_id: z.string().optional() }),
      _meta: mcp.approvalView,
    },
    mcp.tool({ scope: REFUND_SCOPE }, async ({ order_id, decision_id }) => {
      try {
        const refund = await refundStoreOrder(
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
  decisions: Decides,
): ((request: Request) => Promise<Response>) =>
  mcp.handler((caller) => shopMcp(mcp, decisions, caller));
