import type { ZitadelCaller, ZitadelDecideOptions, ZitadelResource } from "@zitadel/sdk-resource";

import { REFUND_ACTION, REFUND_SCOPE, STORE_REFUND_ACTION } from "./scopes";
import { shopperId } from "./shopper";
import { findOrder, getOrder, type Refund, RefundError, refund } from "./store";

export { READ_SCOPE, REFUND_ACTION, REFUND_SCOPE, STORE_REFUND_ACTION } from "./scopes";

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
  caller: ZitadelCaller,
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

/**
 * Refund an order of a store the caller's user runs, whoever bought it. Shop
 * keeps no list of managers: the `store_refund.create` rule asks Zitadel
 * `allowed("can_refund", "order:" + context.order_id)`, which follows the
 * order to its store and the store to its managers, and the decision records
 * the answer. The context is the same as for {@link refundOrder}.
 */
export async function refundStoreOrder(
  zitadel: Decides,
  caller: ZitadelCaller,
  orderId: string,
  options: ZitadelDecideOptions = {},
): Promise<Refund> {
  if (!caller.scopes.includes(REFUND_SCOPE)) {
    throw new RefundError(`the token lacks ${REFUND_SCOPE}`);
  }
  const order = findOrder(orderId);
  if (order === undefined) {
    throw new RefundError(`no order ${orderId}`);
  }
  return zitadel.decided(
    caller,
    STORE_REFUND_ACTION,
    { amount: order.amount, currency: order.currency, order_id: order.id },
    async (receipt) => refund(order.userId, order.id, actorOf(caller), receipt),
    options,
  );
}
