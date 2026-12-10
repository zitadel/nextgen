import { protectedRoute } from "@/lib/http";
import { REFUND_SCOPE, refundOrder } from "@/lib/refunds";
import { decisions, zitadel } from "@/lib/zitadel";

/**
 * Refund one of the caller's user's orders: `{ "order_id": "ord_2" }`, and
 * `decision_id` to resume one that waited for a person. 200 with the refund,
 * 202 while an approval is pending, 403 when Zitadel denies.
 */
export function POST(request: Request) {
  return protectedRoute(zitadel, request, REFUND_SCOPE, async (caller) => {
    const body = (await request.json().catch(() => ({}))) as {
      order_id?: unknown;
      decision_id?: unknown;
    };
    if (typeof body.order_id !== "string") {
      return Response.json({ error: "order_id is required" }, { status: 400 });
    }
    const refund = await refundOrder(decisions, caller, body.order_id, {
      ...(typeof body.decision_id === "string" ? { decisionId: body.decision_id } : {}),
    });
    return Response.json({ status: "refunded", refund });
  });
}
