import { describe, expect, it } from "vitest";

import { ACCESS_TOKEN_TYPE, TOKEN_EXCHANGE } from "./oauth";
import { handleRefundRequest } from "./support-agent";
import { fakeFetch, ISSUER, RESOURCE } from "./testing";

const SHOP = "http://shop.test";
const config = {
  issuer: ISSUER,
  resource: RESOURCE,
  shopUrl: SHOP,
  supportAgent: { clientId: "client_agent", clientSecret: "s3cret" },
};
const order = {
  id: "ord_2",
  userId: "user_1",
  storeId: "s1",
  item: "x",
  amount: 600,
  currency: "USD",
  status: "paid",
};

function shop(refundAnswer: () => Response) {
  return fakeFetch({
    [`POST ${ISSUER}/token`]: ({ body }) => {
      const params = new URLSearchParams(body);
      return Response.json({
        access_token: params.get("grant_type") === TOKEN_EXCHANGE ? "delegated" : "own",
        token_type: "Bearer",
      });
    },
    [`GET ${SHOP}/api/support/users/user_1/orders`]: () => Response.json({ orders: [order] }),
    [`POST ${SHOP}/api/refunds`]: refundAnswer,
  });
}

const ask = { userAccessToken: "user-token", userId: "user_1", orderId: "ord_2" };

describe("the support agent", () => {
  it("looks up as itself, then refunds for the user through a token exchange", async () => {
    const fake = shop(() =>
      Response.json({ status: "refunded", refund: { id: "re_1", amount: 600 } }),
    );
    const outcome = await handleRefundRequest({ config, fetch: fake.fetch }, ask);
    expect(outcome).toMatchObject({ status: "refunded", refund: { id: "re_1" } });

    const [own, lookup, exchanged, refund] = fake.calls;
    expect(Object.fromEntries(new URLSearchParams(own?.body))).toEqual({
      grant_type: "client_credentials",
      resource: RESOURCE,
      scope: "orders.read",
    });
    expect(own?.headers.get("authorization")).toBe(`Basic ${btoa("client_agent:s3cret")}`);
    expect(lookup?.headers.get("authorization")).toBe("Bearer own");
    expect(Object.fromEntries(new URLSearchParams(exchanged?.body))).toEqual({
      grant_type: TOKEN_EXCHANGE,
      subject_token: "user-token",
      subject_token_type: ACCESS_TOKEN_TYPE,
      resource: RESOURCE,
      scope: "refunds.write",
    });
    expect(refund?.headers.get("authorization")).toBe("Bearer delegated");
    expect(JSON.parse(refund?.body ?? "")).toEqual({ order_id: "ord_2" });
  });

  it("passes a pending approval on, and resumes it by decision id", async () => {
    const fake = shop(() =>
      Response.json(
        { status: "pending", decision_id: "dec_1", approval_url: "http://z/approvals/apv_1" },
        { status: 202 },
      ),
    );
    await expect(handleRefundRequest({ config, fetch: fake.fetch }, ask)).resolves.toMatchObject({
      status: "pending",
      decisionId: "dec_1",
      approvalUrl: "http://z/approvals/apv_1",
    });
    await handleRefundRequest({ config, fetch: fake.fetch }, { ...ask, decisionId: "dec_1" });
    expect(JSON.parse(fake.calls.at(-1)?.body ?? "")).toEqual({
      order_id: "ord_2",
      decision_id: "dec_1",
    });
  });

  it("reports a deny", async () => {
    const fake = shop(() =>
      Response.json({ status: "denied", decision_id: "dec_2", reason: "rule" }, { status: 403 }),
    );
    await expect(handleRefundRequest({ config, fetch: fake.fetch }, ask)).resolves.toMatchObject({
      status: "denied",
      decisionId: "dec_2",
    });
  });

  it("refuses an order the user does not have", async () => {
    const fake = shop(() => Response.json({}));
    await expect(
      handleRefundRequest({ config, fetch: fake.fetch }, { ...ask, orderId: "ord_9" }),
    ).resolves.toMatchObject({ status: "refused" });
  });

  it("surfaces a refused exchange as an OAuth error", async () => {
    const fake = fakeFetch({
      [`POST ${ISSUER}/token`]: ({ body }) =>
        new URLSearchParams(body).get("grant_type") === TOKEN_EXCHANGE
          ? Response.json(
              { error: "invalid_grant", error_description: "delegation revoked" },
              { status: 400 },
            )
          : Response.json({ access_token: "own", token_type: "Bearer" }),
      [`GET ${SHOP}/api/support/users/user_1/orders`]: () => Response.json({ orders: [order] }),
    });
    await expect(handleRefundRequest({ config, fetch: fake.fetch }, ask)).rejects.toThrow(
      "invalid_grant: delegation revoked (400)",
    );
  });
});
