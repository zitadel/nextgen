import { afterEach, describe, expect, it, vi } from "vitest";

import { ZitadelInvalidReceipt, ZitadelUnauthorized } from "../errors";
import { contextSha256 } from "../receipt";
import { createZitadelResource } from "../resource";
import { fakeProject, withToken } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

// The test vector the server's Go tests share (apps/api/internal/service/decision_receipt_test.go):
// both sides must write a context as the same RFC 8785 bytes, and number formatting and key order
// are where implementations drift.
const VECTOR_CONTEXT = `{"order_id":"ord_42","amount":600.5,"currency":"USD","approved":true,"tiny":0.000001,"huge":1e21,"small":1e-7,"note":"café ☕ \\"q\\"\\n\\u0001","€":1,"a":2,"😀":3,"～":4}`;
const VECTOR_SHA256 = "C0IZmaQUhPIuzGB0rhqW0OqTc9SAiJJl9gpE-BO4Xe4";

const context = { order_id: "ord_42", amount: 600, currency: "USD" };

/**
 * A project and a receipt it signed for its API, as the server signs one: `typ`
 * `decision-receipt+jwt`, the back-channel issuer, no `exp`.
 */
async function signedReceipt(claims: Record<string, unknown> = {}, foreign = false) {
  const project = fakeProject();
  const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });
  const receipt = project.token(
    {
      iss: project.backChannel,
      aud: project.resource,
      jti: "dec_1",
      action: "refund.create",
      decision: "allow",
      rule: "medium",
      reason: "rule",
      caller: {
        user_id: "user_1",
        client_id: "cli_agent",
        act: { sub: "cli_agent" },
        delegation_id: "dlg_1",
      },
      context_sha256: await contextSha256(context),
      approvals: [
        { approver_id: "user_9", answer: "approve", method: "passkey", answered_at: 1_796_870_000 },
      ],
      iat: 1_796_870_000,
      valid_until: 1_796_870_600,
      sub: undefined,
      client_id: undefined,
      scope: undefined,
      exp: undefined,
      ...claims,
    },
    { typ: "decision-receipt+jwt" },
    foreign,
  );
  return { project, zitadel, receipt };
}

describe("contextSha256", () => {
  it("hashes the shared vector as the server does", async () => {
    expect(await contextSha256(JSON.parse(VECTOR_CONTEXT))).toBe(VECTOR_SHA256);
  });

  it("does not depend on key order", async () => {
    expect(await contextSha256({ b: 1, a: "x" })).toBe(await contextSha256({ a: "x", b: 1 }));
  });

  it("refuses a number JSON cannot hold", async () => {
    await expect(contextSha256({ amount: Number.NaN })).rejects.toThrow(TypeError);
  });
});

describe("verifyReceipt", () => {
  it("reads a receipt the project signed for this API, long after it was answered", async () => {
    const { zitadel, receipt } = await signedReceipt();

    await expect(zitadel.verifyReceipt(receipt, { context })).resolves.toEqual({
      decisionId: "dec_1",
      issuer: expect.stringContaining("/oauth/proj_"),
      api: expect.stringContaining("/mcp"),
      action: "refund.create",
      decision: "allow",
      reason: "rule",
      rule: "medium",
      caller: {
        userId: "user_1",
        clientId: "cli_agent",
        act: { sub: "cli_agent" },
        delegationId: "dlg_1",
      },
      contextSha256: await contextSha256(context),
      approvals: [
        {
          approverId: "user_9",
          answer: "approve",
          method: "passkey",
          answeredAt: new Date(1_796_870_000_000),
        },
      ],
      issuedAt: new Date(1_796_870_000_000),
      validUntil: new Date(1_796_870_600_000),
    });
  });

  it("refuses a receipt that records another context", async () => {
    const { zitadel, receipt } = await signedReceipt();
    await expect(
      zitadel.verifyReceipt(receipt, { context: { ...context, amount: 6000 } }),
    ).rejects.toThrow(new ZitadelInvalidReceipt("the receipt records another context"));
  });

  it.each([
    ["another key", {}, true],
    ["another API", { aud: "https://other.test/api" }, false],
    ["another issuer", { iss: "https://evil.test/oauth/proj_1" }, false],
    ["no decision", { decision: undefined }, false],
  ])("refuses a receipt signed with %s", async (_, claims, foreign) => {
    const { zitadel, receipt } = await signedReceipt(claims, foreign);
    await expect(zitadel.verifyReceipt(receipt)).rejects.toBeInstanceOf(ZitadelInvalidReceipt);
  });

  it("refuses an access token as a receipt", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });
    await expect(zitadel.verifyReceipt(project.token())).rejects.toBeInstanceOf(
      ZitadelInvalidReceipt,
    );
  });

  it("is never taken as an access token", async () => {
    const { project, zitadel, receipt } = await signedReceipt({
      // Even with every claim a token carries, the typ keeps it out.
      sub: "user_1",
      client_id: "cli_agent",
      exp: Math.floor(Date.now() / 1000) + 120,
    });
    await expect(zitadel.verify(withToken(project.resource, receipt))).rejects.toBeInstanceOf(
      ZitadelUnauthorized,
    );
  });
});
