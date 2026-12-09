import { beforeEach, describe, expect, it } from "vitest";

import { actorOf, refundOrder } from "./refunds";
import { createZitadelResource, ZitadelApprovalPending } from "./sdk-resource";
import { getOrder, listOrders, listRefunds, RefundError, refund, resetStore } from "./store";
import { API, fakeFetch, ISSUER, RESOURCE } from "./testing";

beforeEach(resetStore);

const delegated = {
  userId: "user_1",
  clientId: "client_agent",
  act: { sub: "client_agent" },
  scopes: ["refunds.write"],
  token: "tok",
};

function zitadelAnswering(decision: Record<string, unknown>) {
  const fake = fakeFetch({
    [`POST ${API}/decisions`]: () => Response.json(decision),
    [`POST ${API}/decisions/dec_1/outcome`]: () => Response.json({}),
  });
  const zitadel = createZitadelResource({
    issuer: ISSUER,
    resource: RESOURCE,
    clientId: "c",
    clientSecret: "s",
    apiUrl: API,
    fetch: fake.fetch,
  });
  return { zitadel, calls: fake.calls };
}

describe("store", () => {
  it("seeds one order per refund rule for every user", () => {
    expect(listOrders("user_1").map((order) => order.amount)).toEqual([120, 600, 6000]);
    expect(listOrders("user_2")[0]?.userId).toBe("user_2");
  });

  it("refunds once", () => {
    listOrders("user_1");
    expect(refund("user_1", "ord_1", "me").amount).toBe(120);
    expect(getOrder("user_1", "ord_1")?.status).toBe("refunded");
    expect(() => refund("user_1", "ord_1", "me")).toThrow(RefundError);
    expect(() => refund("user_1", "ord_9", "me")).toThrow(RefundError);
  });
});

describe("refundOrder", () => {
  it("asks for refund.create with the declared context and refunds on allow", async () => {
    const { zitadel, calls } = zitadelAnswering({ decision_id: "dec_1", decision: "allow" });
    const done = await refundOrder(zitadel, delegated, "ord_1");
    expect(done).toMatchObject({ orderId: "ord_1", amount: 120, by: "client_agent for user_1" });
    expect(JSON.parse(calls[0]?.body ?? "")).toMatchObject({
      action: "refund.create",
      context: { amount: 120, currency: "USD", order_id: "ord_1" },
      resource: "order:ord_1",
    });
    expect(listRefunds("user_1")).toHaveLength(1);
  });

  it("leaves the order paid while an approval is pending", async () => {
    const { zitadel } = zitadelAnswering({
      decision_id: "dec_1",
      decision: "ask",
      approval: { url: "u" },
    });
    await expect(refundOrder(zitadel, delegated, "ord_2")).rejects.toBeInstanceOf(
      ZitadelApprovalPending,
    );
    expect(getOrder("user_1", "ord_2")?.status).toBe("paid");
  });

  it("refuses a token without refunds.write before asking Zitadel", async () => {
    const { zitadel, calls } = zitadelAnswering({ decision_id: "dec_1", decision: "allow" });
    await expect(
      refundOrder(zitadel, { ...delegated, scopes: ["orders.read"] }, "ord_1"),
    ).rejects.toBeInstanceOf(RefundError);
    expect(calls).toHaveLength(0);
  });

  it("names the user alone when nobody acts for them", () => {
    expect(actorOf({ ...delegated, act: undefined } as never)).toBe("user_1");
  });
});
