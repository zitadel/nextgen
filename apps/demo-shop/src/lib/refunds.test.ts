import { createZitadelResource, ZitadelApprovalPending } from "@zitadel/sdk-resource";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { actorOf, refundOrder } from "./refunds";
import { getOrder, listOrders, listRefunds, RefundError, refund, resetStore } from "./store";
import { API, BACK_CHANNEL, fakeFetch, ISSUER, ISSUER_METADATA, RESOURCE } from "./testing";

beforeEach(resetStore);
afterEach(() => {
  vi.unstubAllGlobals();
});

const delegated = {
  userId: "user_1",
  clientId: "client_agent",
  act: { sub: "client_agent" },
  scopes: ["refunds.write"],
  token: "tok",
};

function zitadelAnswering(decision: Record<string, unknown>) {
  const fake = fakeFetch({
    [`GET ${ISSUER_METADATA}`]: () =>
      Response.json({ issuer: ISSUER, jwks_uri: `${BACK_CHANNEL}/jwks` }),
    [`POST ${API}/decisions`]: () => Response.json(decision),
    [`POST ${API}/decisions/dec_1/outcome`]: () => Response.json({}),
  });
  // The SDK asks with the global fetch.
  vi.stubGlobal("fetch", fake.fetch);
  const zitadel = createZitadelResource({
    issuer: ISSUER,
    resource: RESOURCE,
    clientId: "c",
    clientSecret: "s",
  });
  const decisionCalls = () => fake.calls.filter((call) => call.url.startsWith(`${API}/decisions`));
  return { zitadel, calls: decisionCalls };
}

describe("store", () => {
  it("seeds one order per refund rule for every user", () => {
    expect(listOrders("user_1").map((order) => order.amount)).toEqual([120, 600, 6000]);
    expect(listOrders("user_2")[0]?.userId).toBe("user_2");
  });

  it("refunds once", () => {
    listOrders("user_1");
    expect(refund("user_1", "ord_1", "me", "receipt").amount).toBe(120);
    expect(getOrder("user_1", "ord_1")?.status).toBe("refunded");
    expect(() => refund("user_1", "ord_1", "me", "receipt")).toThrow(RefundError);
    expect(() => refund("user_1", "ord_9", "me", "receipt")).toThrow(RefundError);
  });

  it("gives refunds ids that a fresh process does not repeat", () => {
    listOrders("user_1");
    const first = refund("user_1", "ord_1", "me", "receipt").id;
    resetStore();
    listOrders("user_1");
    const second = refund("user_1", "ord_2", "me", "receipt").id;
    expect(first).toMatch(/^re_[0-9a-f]{16}$/);
    expect(second).not.toBe(first);
  });
});

describe("refundOrder", () => {
  it("asks for refund.create with the declared context and refunds on allow", async () => {
    const { zitadel, calls } = zitadelAnswering({
      decision_id: "dec_1",
      status: "allowed",
      receipt: "receipt.dec_1",
    });
    const done = await refundOrder(zitadel, delegated, "ord_1");
    expect(done).toMatchObject({
      orderId: "ord_1",
      amount: 120,
      by: "client_agent for user_1",
      receipt: "receipt.dec_1",
    });
    expect(JSON.parse(calls()[0]?.body ?? "")).toMatchObject({
      api: RESOURCE,
      action: "refund.create",
      context: { amount: 120, currency: "USD", order_id: "ord_1" },
    });
    expect(calls()[1]?.url).toBe(`${API}/decisions/dec_1/outcome`);
    expect(listRefunds("user_1")).toHaveLength(1);
  });

  it("refunds the order Shop keeps under its own id when Zitadel knows it", async () => {
    const { zitadel, calls } = zitadelAnswering({
      decision_id: "dec_1",
      status: "allowed",
      receipt: "receipt.dec_1",
    });
    const done = await refundOrder(zitadel, { ...delegated, appUserId: "u_8812" }, "ord_1");
    expect(done.userId).toBe("u_8812");
    expect(getOrder("u_8812", "ord_1")?.status).toBe("refunded");
    expect(listOrders("user_1").every((order) => order.status === "paid")).toBe(true);
    // The decision is still about Zitadel's user: the SDK sends the token, not Shop's id.
    expect(calls()[0]?.body).not.toContain("u_8812");
  });

  it("leaves the order paid while an approval is pending", async () => {
    const { zitadel } = zitadelAnswering({
      decision_id: "dec_1",
      status: "pending",
      approval: { url: "u" },
    });
    await expect(refundOrder(zitadel, delegated, "ord_2")).rejects.toBeInstanceOf(
      ZitadelApprovalPending,
    );
    expect(getOrder("user_1", "ord_2")?.status).toBe("paid");
  });

  it("refuses a token without refunds.write before asking Zitadel", async () => {
    const { zitadel, calls } = zitadelAnswering({
      decision_id: "dec_1",
      status: "allowed",
      receipt: "receipt.dec_1",
    });
    await expect(
      refundOrder(zitadel, { ...delegated, scopes: ["orders.read"] }, "ord_1"),
    ).rejects.toBeInstanceOf(RefundError);
    expect(calls()).toHaveLength(0);
  });

  it("names the user alone when nobody acts for them", () => {
    expect(actorOf({ ...delegated, act: undefined } as never)).toBe("user_1");
  });
});
