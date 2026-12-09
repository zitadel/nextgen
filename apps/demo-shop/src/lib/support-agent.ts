/**
 * Shop's support agent, scripted: no model, the same calls every time, so the
 * story harness can tell Zitadel's decisions apart from an agent's whims.
 *
 * 1. As itself (client credentials, `orders.read`), it looks the order up
 *    with Shop's support API.
 * 2. For the signed-in user (token exchange of the user's access token), it
 *    asks Shop's API to refund the order. Shop asks Zitadel, which allows,
 *    denies or asks a person.
 * 3. A pending refund is resumed with its `decision_id` once a person approved.
 */
import type { ShopConfig } from "../config";
import { clientCredentials, exchange } from "./oauth";
import { READ_SCOPE, REFUND_SCOPE } from "./refunds";
import type { Order, Refund } from "./store";

export type SupportOutcome =
  | { readonly status: "refunded"; readonly order: Order; readonly refund: Refund }
  | {
      readonly status: "pending";
      readonly order: Order;
      readonly decisionId: string;
      readonly approvalUrl: string;
    }
  | {
      readonly status: "denied";
      readonly order: Order;
      readonly decisionId: string;
      readonly reason?: string;
    }
  | { readonly status: "refused"; readonly order?: Order; readonly error: string };

export interface SupportRequest {
  /** The user's access token, from Shop's code flow. */
  readonly userAccessToken: string;
  readonly userId: string;
  readonly orderId: string;
  /** Resume a refund that waited for a person. */
  readonly decisionId?: string;
}

export interface SupportAgentDeps {
  readonly config: Pick<ShopConfig, "issuer" | "resource" | "shopUrl" | "supportAgent">;
  readonly fetch?: typeof fetch;
}

export async function handleRefundRequest(
  deps: SupportAgentDeps,
  request: SupportRequest,
): Promise<SupportOutcome> {
  const { config } = deps;
  const doFetch = deps.fetch ?? fetch;

  const own = await clientCredentials(
    config.issuer,
    config.supportAgent,
    config.resource,
    READ_SCOPE,
    doFetch,
  );
  const lookup = await doFetch(
    `${config.shopUrl}/api/support/users/${encodeURIComponent(request.userId)}/orders`,
    { headers: { authorization: `Bearer ${own.access_token}` } },
  );
  if (!lookup.ok) {
    return { status: "refused", error: `order lookup answered ${lookup.status}` };
  }
  const orders = ((await lookup.json()) as { orders: Order[] }).orders;
  const order = orders.find((candidate) => candidate.id === request.orderId);
  if (order === undefined) {
    return { status: "refused", error: `no order ${request.orderId}` };
  }

  const delegated = await exchange(
    config.issuer,
    config.supportAgent,
    request.userAccessToken,
    config.resource,
    REFUND_SCOPE,
    doFetch,
  );
  const answer = await doFetch(`${config.shopUrl}/api/refunds`, {
    method: "POST",
    headers: {
      authorization: `Bearer ${delegated.access_token}`,
      "content-type": "application/json",
    },
    body: JSON.stringify({
      order_id: order.id,
      ...(request.decisionId ? { decision_id: request.decisionId } : {}),
    }),
  });
  const body = (await answer.json().catch(() => ({}))) as Record<string, string> & {
    refund?: Refund;
  };
  switch (answer.status) {
    case 200:
      return { status: "refunded", order, refund: body.refund as Refund };
    case 202:
      return {
        status: "pending",
        order,
        decisionId: body.decision_id ?? "",
        approvalUrl: body.approval_url ?? "",
      };
    case 403:
      return body.status === "denied"
        ? {
            status: "denied",
            order,
            decisionId: body.decision_id ?? "",
            ...(body.reason ? { reason: body.reason } : {}),
          }
        : { status: "refused", order, error: "the delegated token was refused (403)" };
    default:
      return { status: "refused", order, error: body.error ?? `refund answered ${answer.status}` };
  }
}
