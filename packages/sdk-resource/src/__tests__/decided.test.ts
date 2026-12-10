import { afterEach, describe, expect, it, vi } from "vitest";

import { ZitadelApprovalPending, ZitadelDenied } from "../errors";
import { createZitadelResource } from "../resource";
import { fakeProject } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

interface Call {
  method: string;
  path: string;
  authorization: string | null;
  body: unknown;
}

/**
 * A project whose server answers each decision call with the next of `answers`, recording the
 * calls.
 */
function setup(...answers: Record<string, unknown>[]) {
  const calls: Call[] = [];
  const project = fakeProject({
    decisions(url, init) {
      const headers = new Headers(init?.headers);
      calls.push({
        method: init?.method ?? "GET",
        path: new URL(url).pathname,
        authorization: headers.get("authorization"),
        body: init?.body === undefined ? undefined : JSON.parse(String(init.body)),
      });
      const answer = answers.shift();
      return answer ? Response.json(answer) : new Response("gone", { status: 500 });
    },
  });
  const zitadel = createZitadelResource({
    issuer: project.issuer,
    resource: project.resource,
    clientId: "cli_backend",
    clientSecret: "s3cret",
  });
  const caller = {
    userId: "user_1",
    clientId: "cli_agent",
    scopes: ["refunds.write"],
    token: project.token(),
  };
  return { zitadel, caller, calls };
}

const decision = (status: string, extra: Record<string, unknown> = {}) => ({
  decision_id: "dec_1",
  decision: status === "pending" ? "ask" : status === "denied" ? "deny" : "allow",
  status,
  reason: "rule",
  rule: "small",
  caller: { user_id: "user_1", client_id: "cli_agent" },
  // An answered decision carries its receipt; an open ask has none.
  ...(status === "pending" ? {} : { receipt: `receipt.${status}` }),
  ...extra,
});

describe("decided", () => {
  it("asks as the API's client, runs on allow, and reports success", async () => {
    const { zitadel, caller, calls } = setup(decision("allowed"), decision("succeeded"));
    const run = vi.fn(async () => "re_9");

    await expect(zitadel.decided(caller, "refund.create", { amount: 500 }, run)).resolves.toBe(
      "re_9",
    );

    expect(run).toHaveBeenCalledExactlyOnceWith("receipt.allowed");
    expect(calls).toEqual([
      {
        method: "POST",
        path: "/api/v1/decisions",
        authorization: `Basic ${btoa("cli_backend:s3cret")}`,
        body: {
          token: caller.token,
          api: expect.any(String),
          action: "refund.create",
          context: { amount: 500 },
        },
      },
      {
        method: "POST",
        path: "/api/v1/decisions/dec_1/outcome",
        authorization: `Basic ${btoa("cli_backend:s3cret")}`,
        body: { outcome: "succeeded" },
      },
    ]);
  });

  it("reports failure and rethrows when the action throws", async () => {
    const { zitadel, caller, calls } = setup(decision("allowed"), decision("failed"));
    const boom = new Error("payment provider down");

    await expect(
      zitadel.decided(caller, "refund.create", { amount: 500 }, () => Promise.reject(boom)),
    ).rejects.toBe(boom);
    expect(calls[1]?.body).toEqual({ outcome: "failed" });
  });

  it("keeps the action's result when the report is lost", async () => {
    const { zitadel, caller } = setup(decision("allowed"));
    await expect(
      zitadel.decided(caller, "refund.create", { amount: 500 }, async () => 1),
    ).resolves.toBe(1);
  });

  it("throws ZitadelDenied on deny, without running", async () => {
    const { zitadel, caller } = setup(decision("denied", { rule: "large" }));
    const run = vi.fn(async () => 1);

    const error = await zitadel
      .decided(caller, "refund.create", { amount: 6000 }, run)
      .catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ZitadelDenied);
    expect(error).toMatchObject({
      decisionId: "dec_1",
      rule: "large",
      reason: "rule",
      receipt: "receipt.denied",
    });
    expect(run).not.toHaveBeenCalled();
  });

  it("does not run an allowed decision that carries no receipt", async () => {
    const { zitadel, caller, calls } = setup(decision("allowed", { receipt: undefined }));
    const run = vi.fn(async () => 1);

    await expect(zitadel.decided(caller, "refund.create", { amount: 500 }, run)).rejects.toThrow(
      /carries no receipt/,
    );
    expect(run).not.toHaveBeenCalled();
    expect(calls).toHaveLength(1);
  });

  it("throws ZitadelApprovalPending on ask, then resumes once approved", async () => {
    const url = "https://zitadel.test/approvals/apv_1";
    const { zitadel, caller, calls } = setup(
      decision("pending", { approval: { url, required: 1, given: 0 } }),
      decision("pending", { approval: { url } }),
      decision("allowed"),
      decision("succeeded"),
    );
    const run = vi.fn(async () => "re_9");

    const pending = await zitadel
      .decided(caller, "refund.create", { amount: 600 }, run)
      .catch((e: unknown) => e);
    expect(pending).toBeInstanceOf(ZitadelApprovalPending);
    expect(pending).toMatchObject({
      decisionId: "dec_1",
      url,
      approval: {
        action: "refund.create",
        context: { amount: 600 },
        rule: "small",
        required: 1,
        given: 0,
      },
    });

    await expect(
      zitadel.decided(caller, "refund.create", { amount: 600 }, run, {
        decisionId: "dec_1",
      }),
    ).rejects.toBeInstanceOf(ZitadelApprovalPending);
    await expect(
      zitadel.decided(caller, "refund.create", { amount: 600 }, run, {
        decisionId: "dec_1",
      }),
    ).resolves.toBe("re_9");

    expect(run).toHaveBeenCalledOnce();
    expect(calls.map(({ method, path }) => `${method} ${path}`)).toEqual([
      "POST /api/v1/decisions",
      "GET /api/v1/decisions/dec_1",
      "GET /api/v1/decisions/dec_1",
      "POST /api/v1/decisions/dec_1/outcome",
    ]);
  });

  it.each(["declined", "expired", "succeeded", "unknown"])(
    "refuses to run a resumed decision that is %s",
    async (status) => {
      const { zitadel, caller } = setup(decision(status));
      const run = vi.fn(async () => 1);
      await expect(
        zitadel.decided(caller, "refund.create", {}, run, {
          decisionId: "dec_1",
        }),
      ).rejects.toBeInstanceOf(ZitadelDenied);
      expect(run).not.toHaveBeenCalled();
    },
  );

  it("refuses another caller's decision", async () => {
    const { zitadel, caller } = setup(
      decision("allowed", {
        caller: { user_id: "user_2", client_id: "cli_agent" },
      }),
    );
    const run = vi.fn(async () => 1);
    await expect(
      zitadel.decided(caller, "refund.create", {}, run, {
        decisionId: "dec_1",
      }),
    ).rejects.toMatchObject({ reason: "caller" });
    expect(run).not.toHaveBeenCalled();
  });

  it("reads where a decision stands without running anything", async () => {
    const url = "https://zitadel.test/approvals/apv_1";
    const { zitadel, caller, calls } = setup(
      decision("pending", {
        approval: { url, required: 2, given: 1 },
        expires_at: "2026-12-11T00:00:00Z",
      }),
      decision("allowed", { approval: { url, required: 2, given: 2 } }),
      decision("allowed", { caller: { user_id: "user_2", client_id: "cli_agent" } }),
    );

    await expect(zitadel.readDecision(caller, "dec_1")).resolves.toEqual({
      decisionId: "dec_1",
      status: "pending",
      url,
      rule: "small",
      required: 2,
      given: 1,
      expiresAt: "2026-12-11T00:00:00Z",
    });
    await expect(zitadel.readDecision(caller, "dec_1")).resolves.toMatchObject({
      status: "allowed",
      given: 2,
    });
    await expect(zitadel.readDecision(caller, "dec_1")).resolves.toEqual({
      decisionId: "dec_1",
      status: "denied",
    });
    expect(calls.map(({ method, path }) => `${method} ${path}`)).toEqual([
      "GET /api/v1/decisions/dec_1",
      "GET /api/v1/decisions/dec_1",
      "GET /api/v1/decisions/dec_1",
    ]);
  });

  it("never lets a decision without a user match a user", async () => {
    const clientOnly = { caller: { client_id: "cli_agent" } };
    const { zitadel, caller } = setup(
      decision("allowed", clientOnly),
      decision("allowed", clientOnly),
    );
    await expect(zitadel.readDecision(caller, "dec_1")).resolves.toEqual({
      decisionId: "dec_1",
      status: "denied",
    });
    const run = vi.fn(async () => 1);
    await expect(
      zitadel.decided(caller, "refund.create", {}, run, { decisionId: "dec_1" }),
    ).rejects.toMatchObject({ reason: "caller" });
    expect(run).not.toHaveBeenCalled();
  });

  it("matches a decision without a user only to that client acting as itself", async () => {
    const clientOnly = { caller: { client_id: "cli_agent" } };
    const { zitadel, caller } = setup(
      decision("allowed", clientOnly),
      decision("allowed", clientOnly),
      decision("allowed", { caller: { user_id: "user_1", client_id: "cli_agent" } }),
    );
    const itself = { ...caller, userId: "cli_agent" };
    await expect(zitadel.readDecision(itself, "dec_1")).resolves.toMatchObject({
      status: "allowed",
    });
    const other = { ...caller, userId: "cli_other", clientId: "cli_other" };
    await expect(zitadel.readDecision(other, "dec_1")).resolves.toEqual({
      decisionId: "dec_1",
      status: "denied",
    });
    // A client acting as itself does not match a decision that was asked for a user.
    await expect(zitadel.readDecision(itself, "dec_1")).resolves.toEqual({
      decisionId: "dec_1",
      status: "denied",
    });
  });

  it("needs the API's client", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({
      issuer: project.issuer,
      resource: project.resource,
    });
    await expect(
      zitadel.decided(
        { userId: "u", clientId: "c", scopes: [], token: "t" },
        "refund.create",
        {},
        async () => 1,
      ),
    ).rejects.toThrow(/clientId and clientSecret/);
  });
});
