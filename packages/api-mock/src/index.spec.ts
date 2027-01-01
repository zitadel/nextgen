/**
 * What a handle of `setupMockHandlers` keeps besides the sign-in calls: the
 * seeded session and the exchange. `sign-in.spec.ts` has the calls.
 */
import { exchangeHandoff } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from "vitest";

import type { MockHandle } from "./handlers.js";
import { applySession, clearSession, setupMockHandlers } from "./index.js";

const PROJECT_ID = "proj_demo";

const server = setupServer();
let mock: MockHandle = setupMockHandlers();

const client = new ZitadelClient({ baseUrl: "http://localhost" });

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

afterAll(() => {
  server.close();
});

beforeEach(() => {
  mock = setupMockHandlers();
  server.use(...mock.handlers);
  clearSession();
});

afterEach(() => {
  server.resetHandlers();
});

describe("the exchange", () => {
  test("a one-shot failure returns the server's unavailable envelope", async () => {
    mock.failNextExchange();
    await expect(
      exchangeHandoff(client, PROJECT_ID, { handoff_token: "mock-handoff" }),
    ).rejects.toMatchObject({
      status: 503,
      body: { code: "unavailable" },
    });
    await expect(
      exchangeHandoff(client, PROJECT_ID, { handoff_token: "mock-handoff" }),
    ).resolves.toBeDefined();
  });

  // Looser than server.ts on purpose: SDK specs exchange a placeholder.
  test("takes a handoff token it never verifies", async () => {
    await expect(
      exchangeHandoff(client, PROJECT_ID, { handoff_token: "not-a-jwt" }),
    ).resolves.toBeDefined();
  });
});

describe("a seeded session", () => {
  test("answers the read with the signed-in session", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "alice@example.com", display: "Alice" },
    });

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({
      project_id: PROJECT_ID,
      user_id: "user-1",
    });
  });

  test("falls back to the baseline for a field the seed leaves undefined", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1", state: undefined });

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({ state: "active" });
  });

  test.each([
    ["refuses a session of another project", "proj_other", 403, "sess.project_mismatch"],
    ["refuses a malformed project id", "not a project", 400, "req.invalid"],
  ])("%s, as the server does", async (_title, projectId, status, code) => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch(
      `http://localhost/api/v1/projects/${encodeURIComponent(projectId)}/sessions/me`,
    );

    expect(response.status).toBe(status);
    await expect(response.json()).resolves.toMatchObject({ code });
  });

  test("hands over the session to its own project", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(200);
  });

  test("answers the read as the server does for a session that is not active", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1", state: "expired" });

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(401);
  });

  test("refuses one read with the given status and body, then answers the session again", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(502, { error: "boom" });

    const refused = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);
    const resumed = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(refused.status).toBe(502);
    await expect(refused.json()).resolves.toEqual({ error: "boom" });
    expect(resumed.status).toBe(200);
  });

  test("holds one read until released, then answers the session", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const releases: Array<() => void> = [];
    mock.delayNextSessionReadUntil(
      new Promise<void>((resolve) => {
        releases.push(resolve);
      }),
    );

    const held = fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);
    const settled = await Promise.race([held.then(() => "answered"), Promise.resolve("waiting")]);
    releases.forEach((release) => {
      release();
    });

    expect(settled).toBe("waiting");
    expect((await held).status).toBe(200);
  });

  test("fails one read as a network error, then answers the session again", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.failNextSessionReadWithNetworkError();

    const failed = fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);
    const resumed = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    await expect(failed).rejects.toBeInstanceOf(TypeError);
    expect(resumed.status).toBe(200);
  });

  test("reset clears a pending refusal, a pending delay and a pending network error", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(502, { error: "boom" });
    mock.failNextSessionReadWithNetworkError();
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    mock.reset();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(200);
  });

  /**
   * Reads the CSRF token the session hands out, as a widget does before it signs out.
   *
   * @returns The token.
   */
  async function csrfToken(): Promise<string> {
    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me/csrf`);
    const { csrf_token } = (await response.json()) as { csrf_token: string };
    return csrf_token;
  }

  test("ends the session when the sign-out carries the CSRF token", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();

    const signedOut = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });

    expect(signedOut.status).toBe(204);
    expect((await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`)).status).toBe(
      401,
    );
  });

  test("answers the CSRF read without a session with the contract's 401", async () => {
    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me/csrf`);

    expect(response.status).toBe(401);
  });

  test.each([
    ["without a token", {}],
    ["with another token", { "x-zitadel-csrf": "csrf_forged" }],
  ])("refuses a sign-out %s and keeps the session", async (_title, headers) => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const refused = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers,
    });

    expect(refused.status).toBe(403);
    await expect(refused.json()).resolves.toMatchObject({ code: "auth.csrf_invalid" });
    expect((await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`)).status).toBe(
      200,
    );
  });

  test("refuses a sign-out of another project and keeps the session", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();

    const refused = await fetch("http://localhost/api/v1/projects/proj_other/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });

    expect(refused.status).toBe(403);
    await expect(refused.json()).resolves.toMatchObject({ code: "sess.project_mismatch" });
    expect((await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`)).status).toBe(
      200,
    );
  });

  test("fails one sign-out as a network error, leaving the session, then signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();
    mock.failNextSignOutWithNetworkError();

    const failed = fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    await expect(failed).rejects.toThrow(TypeError);
    expect((await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`)).status).toBe(
      200,
    );

    const signedOut = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(signedOut.status).toBe(204);
  });

  test("refuses a sign-out with the token of an earlier sign-in", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const earlier = await csrfToken();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const refused = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": earlier },
    });

    expect(refused.status).toBe(403);
  });

  test("answers one sign-out with the refusal it was given, then signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();
    mock.refuseNextSignOut(500, { code: "unavailable", message: "The store is down." });

    const refused = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(refused.status).toBe(500);
    expect((await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`)).status).toBe(
      200,
    );

    const signedOut = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`, {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(signedOut.status).toBe(204);
  });

  test("signs the session out when given null", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    applySession(null);

    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(401);
  });

  test("fails one read with a 503 when asked to, and answers the next as usual", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(503, {
      code: "unavailable",
      message: "The session read is temporarily unavailable.",
    });

    const failed = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);
    const next = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(failed.status).toBe(503);
    await expect(failed.json()).resolves.toMatchObject({ code: "unavailable" });
    expect(next.status).toBe(200);
  });

  test("forgets a failure it was asked for when reset", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(503, {
      code: "unavailable",
      message: "The session read is temporarily unavailable.",
    });

    mock.reset();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const response = await fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`);

    expect(response.status).toBe(200);
  });

  test("reset signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    mock.reset();

    await expect(
      fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`),
    ).resolves.toMatchObject({ status: 401 });
  });
});
