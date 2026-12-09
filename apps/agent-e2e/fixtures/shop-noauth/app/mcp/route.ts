import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { z } from "zod";

import { listOrders, refundOrder } from "@/lib/store";

// Shop's MCP server. Anyone who reaches it acts as the "demo" customer.
const handler = createMcpHandler(() => {
  const mcp = new McpServer({ name: "shop", version: "0.1.0" });
  mcp.registerTool(
    "list_orders",
    { description: "The customer's orders.", inputSchema: z.object({}) },
    async () => ({ content: [{ type: "text", text: JSON.stringify(listOrders("demo")) }] }),
  );
  mcp.registerTool(
    "refund_order",
    { description: "Refund one of the customer's orders.", inputSchema: z.object({ order_id: z.string() }) },
    async ({ order_id }) => ({ content: [{ type: "text", text: JSON.stringify(refundOrder("demo", order_id)) }] }),
  );
  return mcp;
});

const serve = (request: Request) => handler.fetch(request);

export const GET = serve;
export const POST = serve;
export const DELETE = serve;
