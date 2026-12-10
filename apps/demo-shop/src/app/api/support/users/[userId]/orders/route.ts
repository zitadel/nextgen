import { config } from "@/config";
import { protectedRoute } from "@/lib/http";
import { READ_SCOPE } from "@/lib/refunds";
import { listOrders } from "@/lib/store";
import { zitadel } from "@/lib/zitadel";

/**
 * Any user's orders, for Shop's support agent acting as itself (a client
 * credentials token: `sub` is the client, no `act`). Nobody else.
 */
export function GET(request: Request, { params }: { params: Promise<{ userId: string }> }) {
  return protectedRoute(zitadel, request, READ_SCOPE, async (caller) => {
    const asItself = caller.act === undefined && caller.userId === caller.clientId;
    if (!asItself || caller.clientId !== config.supportAgent.clientId) {
      return Response.json({ error: "only the support agent, as itself" }, { status: 403 });
    }
    const { userId } = await params;
    return Response.json({ orders: listOrders(userId) });
  });
}
