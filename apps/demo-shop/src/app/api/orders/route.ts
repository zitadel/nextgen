import { protectedRoute } from "@/lib/http";
import { READ_SCOPE } from "@/lib/refunds";
import { shopperId } from "@/lib/shopper";
import { listOrders } from "@/lib/store";
import { zitadel } from "@/lib/zitadel";

/** The caller's user's orders: for the user's own token, or a client acting for them. */
export function GET(request: Request) {
  return protectedRoute(zitadel, request, READ_SCOPE, async (caller) =>
    Response.json({ orders: listOrders(shopperId(caller)) }),
  );
}
