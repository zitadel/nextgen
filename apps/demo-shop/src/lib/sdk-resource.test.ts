import { describe, expect, it } from "vitest";

import {
  createZitadelResource,
  ZitadelApprovalPending,
  ZitadelDenied,
  ZitadelUnauthorized,
} from "./sdk-resource";
import { API, claims, fakeFetch, ISSUER, RESOURCE, signer } from "./testing";

const bearer = (token: string) =>
  new Request(RESOURCE, { headers: { authorization: `Bearer ${token}` } });

async function setup(routes: Parameters<typeof fakeFetch>[0] = {}) {
  const keys = await signer();
  const fake = fakeFetch({ [`GET ${ISSUER}/jwks`]: () => Response.json(keys.jwks), ...routes });
  const zitadel = createZitadelResource({
    issuer: ISSUER,
    resource: RESOURCE,
    clientId: "client_mcp",
    clientSecret: "s3cret",
    apiUrl: API,
    otherIssuers: ["http://zitadel.test/oauth/proj_1"],
    fetch: fake.fetch,
  });
  return { keys, zitadel, calls: fake.calls };
}

describe("verify", () => {
  it("returns the caller of a good token, act and delegation included", async () => {
    const { keys, zitadel } = await setup();
    const token = await keys.sign(
      claims({ client_id: "client_agent", act: { sub: "client_agent" }, delegation_id: "dlg_1" }),
    );
    await expect(zitadel.verify(bearer(token))).resolves.toEqual({
      userId: "user_1",
      clientId: "client_agent",
      act: { sub: "client_agent" },
      delegationId: "dlg_1",
      scopes: ["orders.read", "refunds.write"],
      token,
    });
  });

  it("accepts a client credentials token from the public issuer", async () => {
    const { keys, zitadel } = await setup();
    const token = await keys.sign(
      claims({ iss: "http://zitadel.test/oauth/proj_1", sub: "client_agent" }),
    );
    await expect(zitadel.verify(bearer(token))).resolves.toMatchObject({ userId: "client_agent" });
  });

  it.each([
    ["another audience", claims({ aud: "https://other.test" }), {}],
    ["another issuer", claims({ iss: "https://evil.test" }), {}],
    ["an expired token", claims({ exp: 1 }), {}],
    ["an id token", claims(), { typ: "JWT" }],
  ])("refuses %s", async (_, body, header) => {
    const { keys, zitadel } = await setup();
    await expect(zitadel.verify(bearer(await keys.sign(body, header)))).rejects.toBeInstanceOf(
      ZitadelUnauthorized,
    );
  });

  it("refuses a token signed by another key", async () => {
    const { zitadel } = await setup();
    const other = await signer();
    await expect(zitadel.verify(bearer(await other.sign(claims())))).rejects.toBeInstanceOf(
      ZitadelUnauthorized,
    );
  });

  it("refuses a request without a bearer token", async () => {
    const { zitadel } = await setup();
    await expect(zitadel.verify(new Request(RESOURCE))).rejects.toBeInstanceOf(ZitadelUnauthorized);
  });
});

describe("unauthorized and metadata", () => {
  it("points the challenge at the RFC 9728 metadata", async () => {
    const { zitadel } = await setup();
    const response = zitadel.unauthorized({ scope: "refunds.write" });
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toBe(
      'Bearer resource_metadata="http://shop.test/.well-known/oauth-protected-resource/mcp", scope="refunds.write"',
    );
    expect(zitadel.metadata()).toEqual({
      resource: RESOURCE,
      authorization_servers: [ISSUER],
      bearer_methods_supported: ["header"],
    });
  });
});

describe("decided", () => {
  const caller = {
    userId: "user_1",
    clientId: "client_agent",
    scopes: ["refunds.write"],
    token: "tok",
  };
  const answer = (body: Record<string, unknown>) => () => Response.json(body);

  it("runs on allow and reports succeeded", async () => {
    const { zitadel, calls } = await setup({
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
    const { zitadel, calls } = await setup({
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
    const { zitadel } = await setup({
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
    const { zitadel } = await setup({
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
