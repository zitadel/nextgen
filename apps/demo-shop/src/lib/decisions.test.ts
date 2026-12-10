import { ZitadelApprovalPending, ZitadelDenied } from "@zitadel/sdk-resource";
import { describe, expect, it } from "vitest";

import { createDecisions } from "./decisions";
import { API, fakeFetch, RESOURCE } from "./testing";

function setup(routes: Parameters<typeof fakeFetch>[0]) {
  const fake = fakeFetch(routes);
  const zitadel = createDecisions({
    apiUrl: API,
    clientId: "client_mcp",
    clientSecret: "s3cret",
    resource: RESOURCE,
    fetch: fake.fetch,
  });
  return { zitadel, calls: fake.calls };
}

describe("decided", () => {
  const caller = {
    userId: "user_1",
    clientId: "client_agent",
    scopes: ["refunds.write"],
    token: "tok",
  };
  const answer = (body: Record<string, unknown>) => () => Response.json(body);

  it("runs on allow and reports succeeded", async () => {
    const { zitadel, calls } = setup({
      [`POST ${API}/decisions`]: answer({ decision_id: "dec_1", decision: "allow" }),
      [`POST ${API}/decisions/dec_1/outcome`]: answer({ decision_id: "dec_1", decision: "allow" }),
    });
    await expect(
      zitadel.decided(caller, "refund.create", { amount: 120 }, async () => "re_1"),
    ).resolves.toBe("re_1");
    const asked = calls.find((call) => call.url === `${API}/decisions`);
    expect(JSON.parse(asked?.body ?? "")).toEqual({
      token: "tok",
      api: RESOURCE,
      action: "refund.create",
      context: { amount: 120 },
    });
    expect(asked?.headers.get("authorization")).toBe(`Basic ${btoa("client_mcp:s3cret")}`);
    expect(JSON.parse(calls.at(-1)?.body ?? "")).toEqual({ outcome: "succeeded" });
  });

  it("reports failed when the action throws, and rethrows", async () => {
    const { zitadel, calls } = setup({
      [`POST ${API}/decisions`]: answer({ decision_id: "dec_1", decision: "allow" }),
      [`POST ${API}/decisions/dec_1/outcome`]: answer({ decision_id: "dec_1", decision: "allow" }),
    });
    await expect(
      zitadel.decided(caller, "refund.create", {}, async () => {
        throw new Error("card declined");
      }),
    ).rejects.toThrow("card declined");
    expect(JSON.parse(calls.at(-1)?.body ?? "")).toEqual({
      outcome: "failed",
      detail: { error: "card declined" },
    });
  });

  it("throws ZitadelDenied on deny and never runs", async () => {
    const { zitadel } = setup({
      [`POST ${API}/decisions`]: answer({
        decision_id: "dec_2",
        decision: "deny",
        rule: "large",
        reason: "rule",
      }),
    });
    let ran = false;
    const denied = zitadel.decided(caller, "refund.create", {}, async () => {
      ran = true;
    });
    await expect(denied).rejects.toBeInstanceOf(ZitadelDenied);
    await expect(denied).rejects.toMatchObject({ decisionId: "dec_2", rule: "large" });
    expect(ran).toBe(false);
  });

  it("throws ZitadelApprovalPending on ask, and resumes by decision id", async () => {
    let status = "pending";
    const { zitadel } = setup({
      [`POST ${API}/decisions`]: answer({
        decision_id: "dec_3",
        decision: "ask",
        approval: {
          approval_id: "apv_1",
          url: "http://zitadel.test/approvals/apv_1",
          required: 1,
          given: 0,
        },
      }),
      [`GET ${API}/decisions/dec_3`]: () =>
        Response.json({ decision_id: "dec_3", decision: "allow", status }),
      [`POST ${API}/decisions/dec_3/outcome`]: answer({}),
    });
    await expect(zitadel.decided(caller, "refund.create", {}, async () => 1)).rejects.toMatchObject(
      {
        name: "ZitadelApprovalPending",
        decisionId: "dec_3",
        url: "http://zitadel.test/approvals/apv_1",
      },
    );
    await expect(
      zitadel.decided(caller, "refund.create", {}, async () => 1, { decisionId: "dec_3" }),
    ).rejects.toBeInstanceOf(ZitadelApprovalPending);
    status = "allowed";
    await expect(
      zitadel.decided(caller, "refund.create", {}, async () => 1, { decisionId: "dec_3" }),
    ).resolves.toBe(1);
    status = "declined";
    await expect(
      zitadel.decided(caller, "refund.create", {}, async () => 1, { decisionId: "dec_3" }),
    ).rejects.toBeInstanceOf(ZitadelDenied);
  });
});
