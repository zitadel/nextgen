import type { ZitadelCaller, ZitadelDecideOptions, ZitadelResource } from "@zitadel/sdk-resource";

import { REFUND_ACTION, REFUND_SCOPE } from "./scopes";
import { type ShopCaller, shopperId } from "./shopper";
import { getOrder, type Refund, RefundError, refund } from "./store";

export { READ_SCOPE, REFUND_ACTION, REFUND_SCOPE } from "./scopes";

/** What a refund needs of Shop's API as Zitadel protects it: its decisions. */
export type Decides = Pick<ZitadelResource, "decided">;

/** Who did it, as the refund records it: the client, and the user it acted for. */
export const actorOf = (caller: ZitadelCaller): string =>
  caller.act ? `${caller.clientId} for ${caller.userId}` : caller.userId;

/**
 * Refund one of the caller's user's orders, once Zitadel decides it may. The
 * decision context is exactly what the `refund.create` action declares
 * (amount, currency, order_id), so the rules see the amount. The refund keeps
 * the decision's receipt as proof of who allowed it.
 */
export async function refundOrder(
  zitadel: Decides,
  caller: ShopCaller,
  orderId: string,
  options: ZitadelDecideOptions = {},
): Promise<Refund> {
  if (!caller.scopes.includes(REFUND_SCOPE)) {
    throw new RefundError(`the token lacks ${REFUND_SCOPE}`);
  }
  const shopper = shopperId(caller);
  const order = getOrder(shopper, orderId);
  if (order === undefined) {
    throw new RefundError(`no order ${orderId}`);
  }
  return zitadel.decided(
    caller,
    REFUND_ACTION,
    { amount: order.amount, currency: order.currency, order_id: order.id },
    async (receipt) => refund(shopper, order.id, actorOf(caller), receipt),
    options,
  );
}
