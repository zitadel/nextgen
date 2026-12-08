import type { SetupServer } from "msw/node";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";

import type { ZitadelClient } from "@/lib/backend";
import { AuthAttemptService } from "@/lib/backend/services/auth-attempt";
import { answering, type Reply, refusal, projectOf } from "@tests/helpers/api-answers";

const ORIGIN = "http://localhost:8080";

describe("AuthAttemptService.open", () => {
  it("answers the attempt the server opened", async ({ server, client }) => {
    answering(server, "createAuthAttempt", { attempt_id: "att_1" });

    await expect(
      new AuthAttemptService(client, ORIGIN, { projectId: "proj_1" }).open(),
    ).resolves.toBe("att_1");
  });

  it("names the origin the attempt is made from", async ({ server, client }) => {
    const opened = answering(server, "createAuthAttempt", { attempt_id: "att_1" });

    await new AuthAttemptService(client, ORIGIN, { projectId: "proj_1" }).open();

    expect(
      opened.map(({ body, headers, url }) => {
        return [body, headers.get("origin"), projectOf(url)];
      }),
    ).toEqual([[{}, ORIGIN, "proj_1"]]);
  });
});

describe("AuthAttemptService.prove", () => {
  /**
   * An attempt whose challenge is issued, and whose proof is answered by `verify`.
   *
   * @param server - The MSW server that answers the attempt's requests.
   * @param client - The client the service sends through.
   * @param verify - What the server answers the proof with.
   * @returns The service, ready to prove the attempt.
   */
  function proving(
    server: SetupServer,
    client: ZitadelClient,
    verify: Reply<"verifyAuthAttemptChallenge">,
  ): AuthAttemptService {
    answering(server, "createAuthAttemptChallenge", { challenge_id: "chl_1" });
    answering(server, "verifyAuthAttemptChallenge", verify);
    return new AuthAttemptService(client, ORIGIN, { projectId: "proj_1" });
  }

  it("answers a proof the server accepted", async ({ server, client }) => {
    await expect(
      proving(server, client, { attempt_id: "att_1" }).prove("att_1", "password", {
        password: "hunter2",
      }),
    ).resolves.toEqual({ outcome: "proved" });
  });

  it("issues the challenge for the factor and answers that same challenge", async ({
    server,
    client,
  }) => {
    const issued = answering(server, "createAuthAttemptChallenge", { challenge_id: "chl_1" });
    const verified = answering(server, "verifyAuthAttemptChallenge", { attempt_id: "att_1" });

    await new AuthAttemptService(client, ORIGIN, { projectId: "proj_1" }).prove(
      "att_1",
      "identifier",
      {
        login_name: "ada@acme.com",
      },
    );

    expect(
      issued.map(({ params, body, headers }) => {
        return [params.attempt_id, body, headers.get("origin")];
      }),
    ).toEqual([["att_1", { method: "identifier" }, ORIGIN]]);
    expect(
      verified.map(({ params, body, headers }) => {
        return [params.attempt_id, params.challenge_id, body, headers.get("origin")];
      }),
    ).toEqual([["att_1", "chl_1", { login_name: "ada@acme.com" }, ORIGIN]]);
  });

  it("answers a rejected proof as an outcome, carrying the server's failure", async ({
    server,
    client,
  }) => {
    await expect(
      proving(server, client, refusal(401, "att.proof_rejected")).prove("att_1", "password", {
        password: "wrong",
      }),
    ).resolves.toMatchObject({
      outcome: "rejected",
      cause: { status: 401, body: { code: "att.proof_rejected" } },
    });
  });

  it("raises any failure that is not a rejected proof", async ({ server, client }) => {
    expect(
      await rejectionOf(() =>
        proving(server, client, refusal(500, "internal")).prove("att_1", "password", {
          password: "hunter2",
        }),
      ),
    ).toMatchObject({ status: 500 });
  });
});

describe("AuthAttemptService.handoff", () => {
  it("answers the one-time token the attempt ended with", async ({ server, client }) => {
    const handedOff = answering(server, "createAuthAttemptHandoff", { handoff_token: "ho_1" });

    await expect(
      new AuthAttemptService(client, ORIGIN, { projectId: "proj_1" }).handoff("att_1"),
    ).resolves.toBe("ho_1");
    expect(
      handedOff.map(({ params, headers }) => {
        return [params.attempt_id, headers.get("origin")];
      }),
    ).toEqual([["att_1", ORIGIN]]);
  });
});

describe("AuthAttemptService on the platform", () => {
  it("opens, proves and hands off at the platform's own paths", async ({ server, client }) => {
    const opened = answering(server, "createPlatformAuthAttempt", { attempt_id: "att_1" });
    const issued = answering(server, "createPlatformAuthAttemptChallenge", {
      challenge_id: "chl_1",
    });
    const verified = answering(server, "verifyPlatformAuthAttemptChallenge", {
      attempt_id: "att_1",
    });
    const handedOff = answering(server, "createPlatformAuthAttemptHandoff", {
      handoff_token: "ho_1",
    });
    const attempts = new AuthAttemptService(client, ORIGIN, { platform: true });

    const attemptId = await attempts.open();
    await expect(
      attempts.prove(attemptId, "identifier", { login_name: "ada@acme.com" }),
    ).resolves.toEqual({ outcome: "proved" });
    await expect(attempts.handoff(attemptId)).resolves.toBe("ho_1");

    expect(
      [opened, issued, verified, handedOff].map((requests) => {
        return requests.map(({ url, headers }) => {
          return [new URL(url).pathname, headers.get("origin")];
        });
      }),
    ).toEqual([
      [["/api/v1/platform/auth_attempts", ORIGIN]],
      [["/api/v1/platform/auth_attempts/att_1/challenges", ORIGIN]],
      [["/api/v1/platform/auth_attempts/att_1/challenges/chl_1/verify", ORIGIN]],
      [["/api/v1/platform/auth_attempts/att_1/handoff", ORIGIN]],
    ]);
  });
});
