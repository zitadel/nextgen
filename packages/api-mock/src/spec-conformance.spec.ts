/**
 * Spec-conformance test for the api-mock.
 *
 * It boots the real Express mock server and drives every route over HTTP.
 * Every answer to an operation of the OpenAPI spec goes through
 * `conformantFetch` (`src/__tests__/mock-routes.ts`), which fails the request
 * when the answer breaks the contract (`src/__tests__/spec-contract.ts`): a
 * status the operation does not declare, a success body orval's zod refuses,
 * or an error body outside the operation's declared error set. That proves a
 * code is one the operation declares, not that it is the right one, and every
 * operation's `default` lets any error status through.
 *
 * The last describe reads the routes off the handlers themselves and fails a
 * route that is neither a spec operation nor listed in
 * `src/__tests__/spec-exceptions.ts`, a server route with no success answer,
 * and an in-process route with no answer at all. Only answers through this
 * file's `fetch` count, so a new handler needs its tests here.
 */
import type { Server } from "node:http";

import { API_PREFIX } from "@zitadel/api/runtime/base-url";
import { setupServer } from "msw/node";
import { getDefaultHumanUserSchema } from "@zitadel/config/defaults";
import { afterAll, afterEach, beforeAll, describe, expect, test, vi } from "vitest";

import {
  IN_PROCESS_ORIGIN,
  conformantFetch,
  mockRoutes,
  observations,
  routeKey,
} from "./__tests__/mock-routes.js";
import { OUT_OF_SPEC_ROUTES } from "./__tests__/spec-exceptions.js";
import { specOperations } from "./__tests__/spec-contract.js";
import { signHandoffToken } from "./crypto.js";
import { PASSWORD_FIELD } from "./fixtures/login.js";
import { setupMockHandlers } from "./handlers.js";
import {
  acceptInvitation,
  expireInvitation,
  expireClaimChallenge,
  expireClaimWindow,
  deactivateUser,
  ownProject,
  snapshotPlatformStore,
} from "./platform-handlers.js";
import { PLATFORM_PROJECT_ID, createMockApp, csrfTokenFor, startMockServer } from "./server.js";
import { applySession, clearSession, currentSession, csrfTokenOf } from "./session.js";

/**
 * Every request below goes through the contract: an answer to a spec
 * operation that breaks it throws (`src/__tests__/spec-contract.ts`), and the
 * last describe proves every route was exercised.
 */
const fetch = conformantFetch;

const PORT = 4456;
const BASE = `http://localhost:${PORT}`;
/** Where the mock serves the API, as the server does: under `/api/v1` (ADR 077). */
const API = `${BASE}/api/v1`;
let server: Server;

beforeAll(async () => {
  server = startMockServer(PORT);
  await new Promise<void>((resolve) => {
    if (server.listening) {
      resolve();
    } else {
      server.once("listening", () => resolve());
    }
  });
});

afterAll(async () => {
  await new Promise<void>((resolve) => {
    server.closeAllConnections();
    server.close(() => resolve());
  });
});

/**
 * The `zitadel_session` cookie of a session belonging to `project`, active
 * with a verified factor.
 */
async function sessionCookie(project: string): Promise<string> {
  const handoff = await signHandoffToken({ sub: project, iss: BASE });
  const exchange = await fetch(`${API}/projects/${project}/sessions/exchange`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ handoff_token: handoff }),
  });
  const setCookie = exchange.headers.getSetCookie().find((c) => c.startsWith("zitadel_session="));
  return setCookie?.split(";")[0] ?? "";
}

/**
 * Helper: a valid flow-definition body that satisfies the spec's
 * `flow-definition.yaml` required fields. Used by the flow_definitions
 * tests so the response (which inlines this body) passes zod validation.
 */
function validFlowDefinitionBody(): Record<string, unknown> {
  return {
    name: "login-flow",
    user_schema:
      "https://raw.githubusercontent.com/zitadel/nextgen/refs/heads/main/apps/api/api/openapi/endpoints/schemas/user-schema.yaml",
    // Per `flow-definition.yaml`, `purposes` is an object mapping each
    // purpose name to its entry-point step (must match a `name` in `steps`).
    // The shape must satisfy the definition-time validator the mock now
    // mirrors: every action wires a transition, every non-terminal step can
    // reach a terminal step.
    purposes: { login: "identifier" },
    steps: [
      {
        name: "identifier",
        fields: ["email"],
        actions: [{ name: "submit", kind: "submit", text_key: "submit", primary: true }],
        transitions: { submit: { target: "done" } },
      },
      { name: "done", complete: "show" },
    ],
  };
}

describe("api-mock spec conformance — sessions, projects, schemas and flow definitions", () => {
  test("POST /sessions/exchange exchanges a handoff token", async () => {
    const handoff = await signHandoffToken({ sub: "proj_test", iss: BASE });
    const res = await fetch(`${API}/projects/proj_test/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    expect(res.status).toBe(200);
  });

  test("GET /sessions/me resolves a display for the known demo identities", async () => {
    const handoff = await signHandoffToken({ sub: "ada@example.com", iss: BASE });
    const exchange = await fetch(`${API}/projects/proj_me_display/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    expect(exchange.status).toBe(200);
    const cookie = exchange.headers
      .getSetCookie()
      .find((c) => c.startsWith("zitadel_session="))
      ?.split(";")[0];

    const res = await fetch(`${API}/projects/proj_me_display/sessions/me`, {
      headers: { cookie: cookie ?? "" },
    });
    expect(res.status).toBe(200);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.user).toMatchObject({
      identifier: "ada@example.com",
      identifier_property: "email",
      display: "Ada Lovelace",
    });
  });

  // Mirrors the server on loopback http (ADR 083): it sets zitadel_session,
  // reads it and the canonical name the SDK proxies send upstream, the
  // canonical one first, and reads no session cookie from before ADR 083.
  test("GET /sessions/me reads the session under both of its names, and no old one", async () => {
    const pair = await sessionCookie("proj_me_names");
    const token = pair.slice(pair.indexOf("=") + 1);
    expect(pair).toBe(`zitadel_session=${token}`);

    for (const [cookie, status] of [
      [`zitadel_session=${token}`, 200],
      [`__Host-zitadel_session=${token}`, 200],
      [`zitadel_session=deadbeef; __Host-zitadel_session=${token}`, 200],
      [`__nextgen_session=${token}`, 401],
      [`__nextgen_session_proj_me_names=${token}`, 401],
    ] as const) {
      const res = await fetch(`${API}/projects/proj_me_names/sessions/me`, { headers: { cookie } });
      expect({ cookie, status: res.status }).toEqual({ cookie, status });
    }
  });

  // Mirrors the server: a read that names a project refuses a session of any
  // other project, and serves its own as before.
  test("GET /sessions/me with project_id refuses a session of another project", async () => {
    const handoff = await signHandoffToken({ sub: "app-user@example.com", iss: BASE });
    const exchange = await fetch(`${API}/projects/proj_me_app/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    expect(exchange.status).toBe(200);
    const cookie = exchange.headers
      .getSetCookie()
      .find((c) => c.startsWith("zitadel_session="))
      ?.split(";")[0];

    const refused = await fetch(`${API}/projects/proj_me_other/sessions/me`, {
      headers: { cookie: cookie ?? "" },
    });
    expect(refused.status).toBe(403);
    expect(await refused.json()).toMatchObject({ code: "sess.project_mismatch" });

    const served = await fetch(`${API}/projects/proj_me_app/sessions/me`, {
      headers: { cookie: cookie ?? "" },
    });
    expect(served.status).toBe(200);
    expect(await served.json()).toMatchObject({ project_id: "proj_me_app" });

    // Like the server, a project_id outside the project-id pattern is a bad
    // request, not a verdict on the session.
    for (const invalid of ["proj%20me", "proj.me"]) {
      const rejected = await fetch(`${API}/projects/${invalid}/sessions/me`, {
        headers: { cookie: cookie ?? "" },
      });
      expect(rejected.status).toBe(400);
    }
  });

  // Mirrors the server: the CSRF token read and sign-out hold the session to
  // the project they name the way the read does, and a refused sign-out leaves
  // the session and its cookie alone.
  test("GET /sessions/me/csrf and DELETE /sessions/me refuse a session of another project", async () => {
    const cookie = await sessionCookie("proj_me_signout");
    const headers = { cookie };
    // Sign-out is a write: it carries the session's CSRF token, which is
    // checked before the project hold and the parameter, as on the server.
    const signOutHeaders = { cookie, "x-zitadel-csrf": csrfTokenFor(cookie.split("=")[1] ?? "") };

    const refusedToken = await fetch(`${API}/projects/proj_me_other/sessions/me/csrf`, {
      headers,
    });
    expect(refusedToken.status).toBe(403);
    expect(refusedToken.headers.get("cache-control")).toBe("private, no-store");
    expect(await refusedToken.json()).toMatchObject({ code: "sess.project_mismatch" });

    const refusedSignOut = await fetch(`${API}/projects/proj_me_other/sessions/me`, {
      method: "DELETE",
      headers: signOutHeaders,
    });
    expect(refusedSignOut.status).toBe(403);
    expect(await refusedSignOut.json()).toMatchObject({ code: "sess.project_mismatch" });
    expect(refusedSignOut.headers.getSetCookie()).toEqual([]);

    // A path project_id that is no project id is a bad request. The server
    // authenticates first, so without a cookie the answer is the 401.
    for (const invalid of ["proj%20me", "proj.me"]) {
      const rejectedToken = await fetch(`${API}/projects/${invalid}/sessions/me/csrf`, { headers });
      expect(rejectedToken.status).toBe(400);
      const rejectedSignOut = await fetch(`${API}/projects/${invalid}/sessions/me`, {
        method: "DELETE",
        headers: signOutHeaders,
      });
      expect(rejectedSignOut.status).toBe(400);
      const forgedSignOut = await fetch(`${API}/projects/${invalid}/sessions/me`, {
        method: "DELETE",
        headers,
      });
      expect(forgedSignOut.status).toBe(403);
      expect((await fetch(`${API}/projects/${invalid}/sessions/me/csrf`)).status).toBe(401);
      expect(
        (await fetch(`${API}/projects/${invalid}/sessions/me`, { method: "DELETE" })).status,
      ).toBe(401);
    }

    // The refusals ended nothing: its own project still gets its token and
    // signs it out.
    const token = await fetch(`${API}/projects/proj_me_signout/sessions/me/csrf`, {
      headers,
    });
    expect(token.status).toBe(200);
    expect(await token.json()).toEqual({ csrf_token: csrfTokenFor(cookie.split("=")[1] ?? "") });

    const signedOut = await fetch(`${API}/projects/proj_me_signout/sessions/me`, {
      method: "DELETE",
      headers: signOutHeaders,
    });
    expect(signedOut.status).toBe(204);
    expect(signedOut.headers.getSetCookie().some((c) => /^zitadel_session=;/.test(c))).toBe(true);
  });

  test("GET /sessions/me answers the session with a user ref", async () => {
    const handoff = await signHandoffToken({ sub: "me@example.com", iss: BASE });
    const exchange = await fetch(`${API}/projects/proj_me/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    expect(exchange.status).toBe(200);
    const cookie = exchange.headers
      .getSetCookie()
      .find((c) => c.startsWith("zitadel_session="))
      ?.split(";")[0];
    expect(cookie).toBeDefined();

    const res = await fetch(`${API}/projects/proj_me/sessions/me`, {
      headers: { cookie: cookie ?? "" },
    });
    expect(res.status).toBe(200);
    const body = (await res.json()) as Record<string, unknown>;
    // The identity contract (ADR 058): the ref carries the sign-in email as
    // the designated identifier; the mock, like the shipped default schema,
    // designates no display properties.
    expect(body.user).toMatchObject({
      user_id: body.user_id,
      identifier: "me@example.com",
      identifier_property: "email",
    });
    expect(body.user).not.toHaveProperty("display");
  });

  test("POST /sessions/exchange with a malformed project_id returns 400", async () => {
    const handoff = await signHandoffToken({ sub: "proj_test", iss: BASE });
    const res = await fetch(`${API}/projects/proj.test/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    expect(res.status).toBe(400);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("req.invalid");
  });

  // The server cannot tell a replayed token from one it never issued (it
  // deletes the attempt on exchange), so it refuses both, and an expired one,
  // with the same 400 (internal/api/integration_test/session_exchange_test.go).
  describe("POST /sessions/exchange refuses a handoff token it will not exchange", () => {
    const exchange = (handoffToken: string) =>
      fetch(`${API}/projects/proj_refused/sessions/exchange`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ handoff_token: handoffToken }),
      });
    const expectRefused = async (res: Response) => {
      expect(res.status).toBe(400);
      const body = (await res.json()) as Record<string, unknown>;
      expect(body.code).toBe("sess.invalid_handoff_token");
    };

    test("a replay of an exchanged token", async () => {
      const handoff = await signHandoffToken({ sub: "proj_refused", iss: BASE });
      expect((await exchange(handoff)).status).toBe(200);
      await expectRefused(await exchange(handoff));
    });

    test("a token it never issued", async () => {
      await expectRefused(await exchange("handoff_never_issued"));
    });

    test("an expired token", async () => {
      // Signed two minutes ago, so its 60-second lifetime is over.
      vi.useFakeTimers({ toFake: ["Date"] });
      let handoff: string;
      try {
        vi.setSystemTime(Date.now() - 120_000);
        handoff = await signHandoffToken({ sub: "proj_refused", iss: BASE });
      } finally {
        vi.useRealTimers();
      }
      await expectRefused(await exchange(handoff));
    });
  });

  test("DELETE /sessions/me revokes an active session and clears the cookie", async () => {
    const handoff = await signHandoffToken({ sub: "proj_revoke", iss: BASE });
    const exchange = await fetch(`${API}/projects/proj_revoke/sessions/exchange`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ handoff_token: handoff }),
    });
    const setCookie = exchange.headers.getSetCookie().find((c) => c.startsWith("zitadel_session="));
    expect(setCookie).toBeDefined();
    const sessionCookie = setCookie?.split(";")[0] ?? "";

    // Session is reachable before revocation.
    const before = await fetch(`${API}/projects/proj_revoke/sessions/me`, {
      headers: { cookie: sessionCookie },
    });
    expect(before.status).toBe(200);

    // Without the session's CSRF token, sign-out is refused and ends nothing.
    const forged = await fetch(`${API}/projects/proj_revoke/sessions/me`, {
      method: "DELETE",
      headers: { cookie: sessionCookie },
    });
    expect(forged.status).toBe(403);
    expect(await forged.json()).toMatchObject({ code: "auth.csrf_invalid" });
    expect(forged.headers.getSetCookie()).toEqual([]);

    const revoke = await fetch(`${API}/projects/proj_revoke/sessions/me`, {
      method: "DELETE",
      headers: {
        cookie: sessionCookie,
        "x-zitadel-csrf": csrfTokenFor(sessionCookie.split("=")[1] ?? ""),
      },
    });
    expect(revoke.status).toBe(204);
    expect(revoke.headers.getSetCookie().some((c) => /^zitadel_session=;/.test(c))).toBe(true);

    // Session is gone after revocation.
    const after = await fetch(`${API}/projects/proj_revoke/sessions/me`, {
      headers: { cookie: sessionCookie },
    });
    expect(after.status).toBe(401);
  });

  test("derives the CSRF token exactly as the Go server does", () => {
    // Pinned on both sides (internal/api/csrf_internal_test.go TestCSRFTokenVector).
    expect(csrfTokenFor("parity-cookie")).toBe("Rstk677ADwP3NGbLdczBjYCLA5EIxtRtrm-oX7QcYh8");
  });

  test("GET /sessions/me/csrf without a session answers a 401 that is not stored", async () => {
    const res = await fetch(`${API}/projects/proj_test/sessions/me/csrf`);
    expect(res.status).toBe(401);
    expect(res.headers.get("cache-control")).toBe("private, no-store");
  });

  test("a cross-origin preflight allows the X-Zitadel-CSRF header", async () => {
    const res = await fetch(`${API}/projects/proj_test/users`, {
      method: "OPTIONS",
      headers: {
        origin: "http://localhost:4200",
        "access-control-request-method": "POST",
        "access-control-request-headers": "content-type, x-zitadel-csrf",
      },
    });
    expect(res.status).toBe(204);
    const allowed = (res.headers.get("access-control-allow-headers") ?? "").toLowerCase();
    expect(allowed).toContain("x-zitadel-csrf");
  });

  test("DELETE /sessions/me without a session cookie returns 401", async () => {
    const res = await fetch(`${API}/projects/proj_test/sessions/me`, { method: "DELETE" });
    expect(res.status).toBe(401);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.unauthorized");
  });

  // The server's token gate refuses a cookie whose token record is gone (never
  // issued, revoked) or expired before the handler runs, so it answers 401
  // whatever project the request names.
  test("DELETE /sessions/me with an unknown session token returns 401", async () => {
    const res = await fetch(`${API}/projects/proj_test/sessions/me`, {
      method: "DELETE",
      headers: { cookie: "zitadel_session=deadbeefdeadbeef" },
    });
    expect(res.status).toBe(401);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.unauthorized");
  });

  test("an expired session answers 401, not the project mismatch, on sign-out and the CSRF read", async () => {
    const cookie = await sessionCookie("proj_me_expired");
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      // Past the mock's one-hour session lifetime.
      vi.setSystemTime(Date.now() + 2 * 3_600_000);
      for (const route of [
        { path: "/projects/proj_me_other/sessions/me", method: "DELETE" },
        { path: "/projects/proj_me_other/sessions/me/csrf", method: "GET" },
      ]) {
        const res = await fetch(`${API}${route.path}`, {
          method: route.method,
          headers: { cookie },
        });
        expect(res.status).toBe(401);
        expect(await res.json()).toMatchObject({ code: "auth.unauthorized" });
      }
    } finally {
      vi.useRealTimers();
    }
  });

  test("GET /console/runtime.json names the project the console signs into", async () => {
    // Not in the OpenAPI spec: the Go server serves it from its root mux
    // (Console ADR 0004 §3). The console's mock dev loop boots on it, so the
    // path and its fields are the contract. The platform project, so a
    // console session can complete a claim (see the claim lifecycle below),
    // and OAuth on, so the console shows the issuers a release serves.
    const res = await fetch(`${BASE}/console/runtime.json`);
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({
      mode: "standalone",
      console_project_id: PLATFORM_PROJECT_ID,
      oauth_enabled: true,
    });
  });

  test("POST /projects returns the spec-defined project shape", async () => {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        name: "conformance-app",
        origins: [{ pattern: "http://localhost:3000", kind: "preview" }],
        seed_defaults: false,
      }),
    });
    expect(res.status).toBe(201);
    const body = await res.json();
    expect(body).toMatchObject({
      name: "conformance-app",
      origins: [{ pattern: "http://localhost:3000", kind: "preview" }],
    });
  });

  test("GET /projects/:id reads a created project back", async () => {
    const create = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        name: "conformance-app",
        origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
      }),
    });
    const { id } = (await create.json()) as { id: string };
    const res = await fetch(`${API}/projects/${id}`);
    expect(res.status).toBe(200);
    const body = await res.json();
    expect(body).toMatchObject({
      origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
    });
  });

  test("POST /projects/:id/origins adds a pattern and is idempotent for the same kind", async () => {
    const create = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name: "origins-app", seed_defaults: false }),
    });
    const { id } = (await create.json()) as { id: string };

    const first = await fetch(`${API}/projects/${id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ pattern: "https://app.example.com", kind: "primary" }),
    });
    expect(first.status).toBe(201);
    const firstBody = await first.json();
    expect(firstBody).toEqual({ pattern: "https://app.example.com", kind: "primary" });
    expect(firstBody).not.toHaveProperty("check");
    expect(firstBody).not.toHaveProperty("warning");

    const again = await fetch(`${API}/projects/${id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ pattern: "https://app.example.com", kind: "primary" }),
    });
    expect(again.status).toBe(201);
    expect(await again.json()).toEqual({ pattern: "https://app.example.com", kind: "primary" });

    const conflict = await fetch(`${API}/projects/${id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ pattern: "https://app.example.com", kind: "preview" }),
    });
    expect(conflict.status).toBe(409);
    const conflictBody = (await conflict.json()) as Record<string, unknown>;
    expect(conflictBody.code).toBe("origin.kind_conflict");
  });

  test("POST /projects/:id/origins/remove is idempotent 204", async () => {
    const create = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        name: "origins-remove-app",
        origins: [{ pattern: "https://preview.example.com", kind: "preview" }],
        seed_defaults: false,
      }),
    });
    const { id } = (await create.json()) as { id: string };

    const remove = await fetch(`${API}/projects/${id}/origins/remove`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ pattern: "https://preview.example.com" }),
    });
    expect(remove.status).toBe(204);

    const again = await fetch(`${API}/projects/${id}/origins/remove`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ pattern: "https://preview.example.com" }),
    });
    expect(again.status).toBe(204);

    const get = await fetch(`${API}/projects/${id}`);
    const body = await get.json();
    expect(body.origins).toEqual([]);
  });

  test("GET /projects/:id on unknown id returns spec-compliant error envelope", async () => {
    const res = await fetch(`${API}/projects/proj-does-not-exist`);
    expect(res.status).toBe(404);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("proj.not_found");
    expect(typeof body.message).toBe("string");
  });

  test("POST /schemas returns 201 with the stored schema", async () => {
    const res = await fetch(`${API}/projects/proj_conformance/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
        objectType: "conformance",
        // Mirrors the server's designation rule (ADR 058 §1): password
        // requires a designated project-unique identifier.
        "x-identifier": "email",
        "x-auth-methods": { password: { enabled: true } },
        properties: { email: { type: "string", format: "email", "x-unique": "project" } },
      }),
    });
    expect(res.status).toBe(201);
    const body = (await res.json()) as Record<string, unknown>;
    expect(typeof body.id).toBe("string");
    expect((body.id as string).startsWith("sch_")).toBe(true);
    expect(body.schema).toMatchObject({ kind: "user-schema", objectType: "conformance" });
    expect(typeof (body.metadata as Record<string, unknown>).created_at).toBe("string");
  });

  test("GET /schemas/:schema_id looks up by id without project_id", async () => {
    const create = await fetch(`${API}/projects/proj_schema_owner/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
        objectType: "conformance",
        // Mirrors the server's designation rule (ADR 058 §1): password
        // requires a designated project-unique identifier.
        "x-identifier": "email",
        "x-auth-methods": { password: { enabled: true } },
        properties: { email: { type: "string", format: "email", "x-unique": "project" } },
      }),
    });
    const { id } = (await create.json()) as { id: string };

    // Flat-by-id: OpenAPI dropped the project_id query; ownership is an
    // authz concern on the real server (RSI + Check).
    const missing = await fetch(`${API}/projects/proj_schema_owner/schemas/sch_does_not_exist`);
    expect(missing.status).toBe(404);

    const ownerGet = await fetch(`${API}/projects/proj_schema_owner/schemas/${id}`);
    expect(ownerGet.status).toBe(200);
  });

  test("a schema keeps its id across revisions, read and listed by revision id", async () => {
    type Published = { id: string; revision_id: string };
    const base = `${API}/projects/proj_schema_revisions/schemas`;
    const publish = async (title: string) => {
      const res = await fetch(base, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          title,
          kind: "user-schema",
          metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
          objectType: "revisions",
          "x-auth-methods": { passkey: { enabled: true } },
          properties: { givenName: { type: "string" } },
        }),
      });
      expect(res.status).toBe(201);
      return (await res.json()) as Published;
    };
    const first = await publish("v1");
    const second = await publish("v2");
    expect(second.id).toBe(first.id);
    expect(second.revision_id).not.toBe(first.revision_id);

    const read = (await (await fetch(`${base}/${first.id}`)).json()) as Published;
    expect(read.revision_id).toBe(second.revision_id);
    const listed = (await (await fetch(base)).json()) as { schemas: Published[] };
    expect(listed.schemas.map((entry) => entry.revision_id)).toEqual([second.revision_id]);

    const revisions = (await (await fetch(`${base}/${first.id}/revisions`)).json()) as {
      revisions: Published[];
    };
    expect(revisions.revisions.map((entry) => entry.revision_id)).toEqual([
      second.revision_id,
      first.revision_id,
    ]);
    const older = await fetch(`${base}/revisions/${first.revision_id}`);
    expect(older.status).toBe(200);
    expect(((await older.json()) as Published).id).toBe(first.id);
    expect((await fetch(`${base}/revisions/sch_unknown`)).status).toBe(404);
    // The schema's own id names no revision.
    expect((await fetch(`${base}/revisions/${first.id}`)).status).toBe(404);
  });

  test("GET /schemas/:schema_id round-trips the raw uploaded document inside the envelope (no zod re-shaping)", async () => {
    // The real server persists the uploaded JSON Schema bytes verbatim, and
    // schema documents legitimately carry fields the request zod strips
    // (title, description). The mock must do the same,
    // serving the document under `schema` in the {id, schema, metadata}
    // envelope.
    const doc = {
      kind: "user-schema",
      metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
      objectType: "conformance",
      "x-auth-methods": { password: { enabled: true } },
      title: "CustomTitle",
      description: "Kept verbatim",
    };
    const create = await fetch(`${API}/projects/proj_schema_raw/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(doc),
    });
    const { id } = (await create.json()) as { id: string };

    const res = await fetch(`${API}/projects/proj_schema_raw/schemas/${id}`);
    expect(res.status).toBe(200);
    const body = (await res.json()) as {
      id: string;
      schema: unknown;
      metadata: { created_at: string };
    };
    expect(body.id).toBe(id);
    expect(body.schema).toEqual(doc);
    expect(typeof body.metadata.created_at).toBe("string");
  });

  test("GET /schemas lists envelopes carrying the full document", async () => {
    const doc = {
      kind: "user-schema",
      metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
      objectType: "conformance-list",
      "x-auth-methods": { password: { enabled: true } },
    };
    const create = await fetch(`${API}/projects/proj_schema_list/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(doc),
    });
    const { id } = (await create.json()) as { id: string };

    const res = await fetch(`${API}/projects/proj_schema_list/schemas`);
    expect(res.status).toBe(200);
    const body = (await res.json()) as {
      schemas: Array<{ id: string; schema: unknown; metadata: { created_at: string } }>;
    };
    const row = body.schemas.find((entry) => entry.id === id);
    expect(row?.schema).toEqual(doc);
    expect(typeof row?.metadata.created_at).toBe("string");
  });

  test("GET /schemas adds metadata.in_use only when expanded", async () => {
    const create = await fetch(`${API}/projects/proj_schema_in_use/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://nextgen.com/api/schemas/user-schema.json",
        objectType: "conformance-in-use",
        "x-auth-methods": { password: { enabled: true } },
      }),
    });
    const { id } = (await create.json()) as { id: string };
    const metadataOf = async (query: string) => {
      const res = await fetch(`${API}/projects/proj_schema_in_use/schemas${query}`);
      expect(res.status).toBe(200);
      const body = (await res.json()) as {
        schemas: Array<{ id: string; metadata: Record<string, unknown> }>;
      };
      return body.schemas.find((entry) => entry.id === id)?.metadata;
    };

    expect(await metadataOf("")).not.toHaveProperty("in_use");
    expect(await metadataOf("?expand=in_use")).toMatchObject({ in_use: false });
  });

  test("GET /schemas pages with limit and next_page_token", async () => {
    // The consumer suites replace this handler with local MSW handlers, so
    // the mock's own slicing, token emission and continuation are only
    // proven here.
    for (let i = 0; i < 5; i += 1) {
      const create = await fetch(`${API}/projects/proj_schema_paging/schemas`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          kind: "user-schema",
          metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
          objectType: `paging-${i}`,
          "x-auth-methods": { password: { enabled: true } },
        }),
      });
      expect(create.status).toBe(201);
    }

    // The whole set fits in the default limit of 20: no token.
    const full = await fetch(`${API}/projects/proj_schema_paging/schemas`);
    expect(full.status).toBe(200);
    const fullBody = (await full.json()) as {
      schemas: Array<{ id: string }>;
      next_page_token?: string | null;
    };
    expect(fullBody.schemas).toHaveLength(5);
    expect(fullBody.next_page_token ?? undefined).toBeUndefined();
    const wantIds = fullBody.schemas.map((row) => row.id);

    // A limit-2 walk covers the same rows in the same order, exactly once;
    // every page before the end carries a token, the last does not.
    const gotIds: string[] = [];
    let token: string | undefined;
    for (const wantSize of [2, 2, 1]) {
      const url = new URL(`${API}/projects/proj_schema_paging/schemas`);
      url.searchParams.set("limit", "2");
      if (token !== undefined) url.searchParams.set("page_token", token);
      const page = await fetch(url);
      expect(page.status).toBe(200);
      const body = (await page.json()) as {
        schemas: Array<{ id: string }>;
        next_page_token?: string | null;
      };
      expect(body.schemas).toHaveLength(wantSize);
      gotIds.push(...body.schemas.map((row) => row.id));
      token = body.next_page_token ?? undefined;
    }
    expect(token).toBeUndefined();
    expect(gotIds).toEqual(wantIds);

    // A token the mock never minted is rejected, like the real server.
    const bad = await fetch(`${API}/projects/proj_schema_paging/schemas?page_token=not-a-cursor`);
    expect(bad.status).toBe(400);
    expect(((await bad.json()) as { code: string }).code).toBe("req.invalid");

    // An out-of-range limit is rejected by the generated query schema, not
    // silently clamped.
    const oversized = await fetch(`${API}/projects/proj_schema_paging/schemas?limit=101`);
    expect(oversized.status).toBe(400);
  });

  test("POST /schemas refuses a key the user meta-schema does not allow, as the server does", async () => {
    const res = await fetch(`${API}/projects/proj_conformance/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
        objectType: "conformance",
        "x-auth-methods": { password: { enabled: true } },
        properties: { firstName: { type: "string", minimumLength: 3 } },
      }),
    });
    expect(res.status).toBe(400);
    const body = (await res.json()) as { code: string; details: { issues: unknown[] } };
    expect(body.code).toBe("sch.invalid_request");
    expect(body.details.issues).toContainEqual(
      expect.objectContaining({ path: "properties.firstName", key: "minimumLength" }),
    );
  });

  test("POST /schemas with invalid kind returns spec-compliant 400 envelope", async () => {
    const res = await fetch(`${API}/projects/proj_conformance/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ kind: "not-a-real-kind" }),
    });
    expect(res.status).toBe(400);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("sch.invalid_request");
  });

  test("POST /flow_definitions answers 201 with the flow-definition envelope", async () => {
    const res = await fetch(`${API}/projects/proj_conformance/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        flow_definition: validFlowDefinitionBody(),
      }),
    });
    expect(res.status).toBe(201);
  });

  test.each(["id", "revision_id"] as const)(
    "POST /flow_definitions stores a schema's %s as the objectType it names",
    async (key) => {
      const schema = await fetch(`${API}/projects/proj_conformance_handle/schemas`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          kind: "user-schema",
          metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
          objectType: "conformance-handle",
          "x-auth-methods": { passkey: { enabled: true } },
          properties: { email: { type: "string", format: "email", "x-unique": "project" } },
        }),
      });
      const published = (await schema.json()) as { id: string; revision_id: string };

      const res = await fetch(`${API}/projects/proj_conformance_handle/flow_definitions`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          flow_definition: { ...validFlowDefinitionBody(), user_schema: published[key] },
        }),
      });
      expect(res.status).toBe(201);
      const body = (await res.json()) as { flow_definition: { user_schema: string } };
      expect(body.flow_definition.user_schema).toBe("conformance-handle");
    },
  );

  test("POST /flow_definitions rejects an invalid definition with the server's flowdef.invalid envelope", async () => {
    const flowDefinition = validFlowDefinitionBody();
    // A transition to a step the definition does not have — the exact class
    // of definition the real server rejects at apply time.
    flowDefinition.steps = [
      {
        name: "identifier",
        fields: ["email"],
        actions: [{ name: "submit", kind: "submit", text_key: "submit", primary: true }],
        transitions: { submit: { target: "missing" } },
      },
      { name: "done", complete: "show" },
    ];
    const res = await fetch(`${API}/projects/proj_conformance/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ flow_definition: flowDefinition }),
    });
    expect(res.status).toBe(400);
    const body = (await res.json()) as {
      code: string;
      message: string;
      details: { details: string };
    };
    expect(body.code).toBe("flowdef.invalid");
    expect(body.message).toBe("flow definition: invalid");
    expect(body.details.details).toContain('targets unknown step "missing"');
  });

  test("POST /flow_definitions refuses sso_providers on a schema that does not enable sso, as the server does", async () => {
    const schema = await fetch(`${API}/projects/proj_conformance_sso/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
        objectType: "conformance-sso",
        "x-auth-methods": { passkey: { enabled: true } },
        properties: { email: { type: "string", format: "email", "x-unique": "project" } },
      }),
    });
    const { id } = (await schema.json()) as { id: string };
    const flowDefinition = validFlowDefinitionBody();
    flowDefinition.user_schema = id;
    flowDefinition.steps = [
      {
        name: "identifier",
        fields: ["email"],
        sso_providers: ["google"],
        actions: [{ name: "submit", kind: "submit", text_key: "submit", primary: true }],
        transitions: { submit: { target: "done" }, sso_authenticated: { target: "done" } },
      },
      { name: "done", complete: "show" },
    ];

    const res = await fetch(`${API}/projects/proj_conformance_sso/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ flow_definition: flowDefinition }),
    });

    expect(res.status).toBe(400);
    const body = (await res.json()) as { code: string; details: { details: string } };
    expect(body.code).toBe("flowdef.invalid");
    expect(body.details.details).toBe(
      'step "identifier": offers sso_providers but "sso" is not an enabled authentication method',
    );
  });

  test("POST /flow_definitions refuses a key the definition does not have, as the server does", async () => {
    const res = await fetch(`${API}/projects/proj_conformance/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        flow_definition: { ...validFlowDefinitionBody(), status: "active" },
      }),
    });
    expect(res.status).toBe(400);
    expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
  });

  test("POST /flow_definitions with a repeated name publishes a revision of the same flow definition", async () => {
    type Published = { id: string; revision_id: string };
    const publish = async () => {
      const res = await fetch(`${API}/projects/proj_conformance_revisions/flow_definitions`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          flow_definition: validFlowDefinitionBody(),
        }),
      });
      expect(res.status).toBe(201);
      return (await res.json()) as Published;
    };
    const first = await publish();
    const second = await publish();
    expect(second.id).toBe(first.id);
    expect(second.revision_id).not.toBe(first.revision_id);

    const base = `${API}/projects/proj_conformance_revisions/flow_definitions`;
    // The list and the read answer the flow definition at its newest revision.
    const listed = (await (await fetch(`${base}?name=login-flow`)).json()) as {
      flow_definitions: Published[];
    };
    expect(listed.flow_definitions.map((entry) => entry.revision_id)).toEqual([second.revision_id]);
    const read = (await (await fetch(`${base}/${first.id}`)).json()) as Published;
    expect(read.revision_id).toBe(second.revision_id);

    // The revisions are listed newest first, and each is read by its revision id.
    const revisions = (await (await fetch(`${base}/${first.id}/revisions`)).json()) as {
      revisions: Published[];
    };
    expect(revisions.revisions.map((entry) => entry.revision_id)).toEqual([
      second.revision_id,
      first.revision_id,
    ]);
    const older = await fetch(`${base}/revisions/${first.revision_id}`);
    expect(older.status).toBe(200);
    expect(((await older.json()) as Published).id).toBe(first.id);
    expect((await fetch(`${base}/revisions/flowdef_unknown`)).status).toBe(404);
    // The flow's own id names no revision.
    expect((await fetch(`${base}/revisions/${first.id}`)).status).toBe(404);

    const none = await fetch(`${base}?name=no-such-flow`);
    expect(((await none.json()) as { flow_definitions: unknown[] }).flow_definitions).toEqual([]);
  });

  test("GET /flow_definitions lists each flow definition once and honours purpose", async () => {
    const publish = async (overrides: Record<string, unknown>) => {
      const res = await fetch(`${API}/projects/proj_conformance_latest/flow_definitions`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          flow_definition: { ...validFlowDefinitionBody(), ...overrides },
        }),
      });
      expect(res.status).toBe(201);
      return ((await res.json()) as { revision_id: string }).revision_id;
    };
    await publish({ name: "latest-login" });
    const loginV2 = await publish({ name: "latest-login" });
    const registerV1 = await publish({
      name: "latest-register",
      purposes: { register: "identifier" },
    });

    const list = async (params: string) => {
      const res = await fetch(`${API}/projects/proj_conformance_latest/flow_definitions${params}`);
      expect(res.status).toBe(200);
      const body = (await res.json()) as { flow_definitions: { revision_id: string }[] };
      return body.flow_definitions.map((entry) => entry.revision_id);
    };

    expect(await list("")).toEqual([registerV1, loginV2]);
    // The purpose filter applies to the newest revisions.
    expect(await list("?purpose=register")).toEqual([registerV1]);
    expect(await list("?purpose=login")).toEqual([loginV2]);
  });

  test("GET /flow_definitions lists the project's definitions", async () => {
    // Ensure at least one entry exists so the list is non-trivial.
    const create = await fetch(`${API}/projects/proj_conformance_list/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        flow_definition: validFlowDefinitionBody(),
      }),
    });
    const { id } = (await create.json()) as { id: string };
    // Spec: `ListFlowDefinitionsQueryParams` requires `project_id`.
    const res = await fetch(`${API}/projects/proj_conformance_list/flow_definitions`);
    expect(res.status).toBe(200);
    const body = await res.json();

    // Both read endpoints describe a flow definition the same way (#939), so
    // the row and the by-id document must be the same object.
    const row = (body as { flow_definitions: { id: string }[] }).flow_definitions.find(
      (entry) => entry.id === id,
    );
    const detail = await (
      await fetch(`${API}/projects/proj_conformance_list/flow_definitions/${id}`)
    ).json();
    expect(row).toEqual(detail);
  });

  test("GET /flow_definitions/:flow_definition_id reads a definition back", async () => {
    const create = await fetch(`${API}/projects/proj_conformance_get/flow_definitions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        flow_definition: validFlowDefinitionBody(),
      }),
    });
    const { id } = (await create.json()) as { id: string };
    const res = await fetch(`${API}/projects/proj_conformance_get/flow_definitions/${id}`);
    expect(res.status).toBe(200);
  });
});

describe("api-mock claim lifecycle — init / status / complete conformance", () => {
  async function createProject(name: string): Promise<{ id: string; projectSecret: string }> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    const body = (await res.json()) as { id: string; project_secret: string };
    return { id: body.id, projectSecret: body.project_secret };
  }

  async function createProjectClaim(projectId: string, secret: string): Promise<Response> {
    return fetch(`${API}/projects/${projectId}/claim/init`, {
      method: "POST",
      headers: { authorization: `Bearer ${secret}` },
    });
  }

  async function claimStatus(
    projectId: string,
    challengeId: string,
    secret: string,
  ): Promise<Response> {
    return fetch(
      `${API}/projects/${projectId}/claim/status?challenge_id=${encodeURIComponent(challengeId)}`,
      { headers: { authorization: `Bearer ${secret}` } },
    );
  }

  // The claim page runs in the platform project, so an eligible claim session
  // uses PLATFORM_PROJECT_ID; passing a customer project yields an ineligible
  // one.
  const platformSessionCookie = () => sessionCookie(PLATFORM_PROJECT_ID);

  /**
   * The headers a cookie-authenticated claim/complete sends: the cookie plus
   * the session's CSRF token from GET /projects/{project}/sessions/me/csrf
   * (ADR 053 §5), read in the project the session belongs to.
   */
  async function claimHeaders(
    cookie: string,
    sessionProject = PLATFORM_PROJECT_ID,
  ): Promise<Record<string, string>> {
    const me = await fetch(`${API}/projects/${sessionProject}/sessions/me/csrf`, {
      headers: { cookie },
    });
    const token = me.ok ? (((await me.json()) as { csrf_token?: string }).csrf_token ?? "") : "";
    return { "content-type": "application/json", cookie, "x-zitadel-csrf": token };
  }

  test("POST /projects/:id/claim/init returns 201 with a claim challenge", async () => {
    const project = await createProject("claim-init");
    const res = await createProjectClaim(project.id, project.projectSecret);
    expect(res.status).toBe(201);
    // orval emits no `*Response` zod for a 201 body — validate structurally,
    // mirroring the POST /projects test above.
    const body = (await res.json()) as Record<string, unknown>;
    expect(typeof body.challenge_id).toBe("string");
    expect(() => new URL(body.claim_url as string)).not.toThrow();
    expect(new Date(body.expires_at as string).getTime()).toBeGreaterThan(Date.now());
  });

  test("the store snapshot exposes minted challenge ids", async () => {
    // A test driving the mock over HTTP (the CLI suite) never sees the init
    // response body, so the snapshot is its only route to the id the
    // completion and expiry mutators take.
    const project = await createProject("claim-snapshot");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    expect(snapshotPlatformStore().claimChallengeIds).toContain(challenge_id);
  });

  test("GET /projects/:id/claim/status is pending before completion", async () => {
    const project = await createProject("claim-status-pending");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const res = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(res.status).toBe(200);
    const body = await res.json();
    const parsed = body as Record<string, unknown>;
    expect(parsed.status).toBe("pending");
    expect(parsed.team_id).toBeUndefined();
    expect(parsed.claimed_at).toBeUndefined();
    expect(parsed.dashboard_url).toBeUndefined();
  });

  test("GET /projects/:id/claim/status with a foreign project secret returns 403", async () => {
    const project = await createProject("claim-status-owner");
    const other = await createProject("claim-status-foreign");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const res = await claimStatus(project.id, challenge_id, other.projectSecret);
    expect(res.status).toBe(403);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("proj.permission_denied");
  });

  test("full flow: init → complete with session cookie → status completed", async () => {
    const project = await createProject("claim-full-flow");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const cookie = await platformSessionCookie();
    const complete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(complete.status).toBe(200);
    const completeBody = await complete.json();
    const completed = completeBody as Record<string, unknown>;
    expect(completed.project_id).toBe(project.id);
    expect(typeof completed.team_id).toBe("string");
    expect(typeof completed.claimed_at).toBe("string");

    const status = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(status.status).toBe(200);
    const statusBody = await status.json();
    const parsed = statusBody as Record<string, unknown>;
    expect(parsed.status).toBe("completed");
    expect(typeof parsed.team_id).toBe("string");
    expect(typeof parsed.claimed_at).toBe("string");
    expect(() => new URL(parsed.dashboard_url as string)).not.toThrow();
  });

  test("POST /projects/:id/claim/init returns 409 once the project is claimed", async () => {
    const project = await createProject("claim-already-claimed");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    const cookie = await platformSessionCookie();
    await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });

    const res = await createProjectClaim(project.id, project.projectSecret);
    expect(res.status).toBe(409);
    const body = (await res.json()) as { code: string; details: Record<string, unknown> };
    expect(body.code).toBe("proj.already_claimed");
    expect(typeof body.details.team_id).toBe("string");
    expect(() => new URL(body.details.dashboard_url as string)).not.toThrow();
  });

  test("an expired challenge makes status and complete return 410", async () => {
    const project = await createProject("claim-expired");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    expireClaimChallenge(challenge_id);

    const status = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(status.status).toBe(410);
    const statusBody = (await status.json()) as Record<string, unknown>;
    expect(statusBody.code).toBe("proj.claim_expired");

    const cookie = await platformSessionCookie();
    const complete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(complete.status).toBe(410);
    const completeBody = (await complete.json()) as Record<string, unknown>;
    expect(completeBody.code).toBe("proj.claim_expired");
  });

  test("a closed claim window makes init and complete return 410 claim_window_expired", async () => {
    const project = await createProject("claim-window-expired");
    // Mint the challenge while the window is open, then close it: complete
    // must refuse even a live challenge once the project is too old.
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    expireClaimWindow(project.id);

    const reinit = await createProjectClaim(project.id, project.projectSecret);
    expect(reinit.status).toBe(410);
    const reinitBody = (await reinit.json()) as Record<string, unknown>;
    expect(reinitBody.code).toBe("proj.claim_window_expired");

    // The poll must learn the same final refusal, not the retryable
    // challenge expiry, so a CLI mid-poll stops suggesting a fresh claim.
    const status = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(status.status).toBe(410);
    const statusBody = (await status.json()) as Record<string, unknown>;
    expect(statusBody.code).toBe("proj.claim_window_expired");

    const cookie = await platformSessionCookie();
    const complete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(complete.status).toBe(410);
    const completeBody = (await complete.json()) as Record<string, unknown>;
    expect(completeBody.code).toBe("proj.claim_window_expired");

    // Both expired at once: the final window refusal must win over the
    // retryable challenge expiry, on status and complete alike.
    expireClaimChallenge(challenge_id);
    const bothStatus = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(bothStatus.status).toBe(410);
    expect(((await bothStatus.json()) as Record<string, unknown>).code).toBe(
      "proj.claim_window_expired",
    );
    const bothComplete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(bothComplete.status).toBe(410);
    expect(((await bothComplete.json()) as Record<string, unknown>).code).toBe(
      "proj.claim_window_expired",
    );
  });

  test("POST /projects/:id/claim/complete without a session cookie returns 401", async () => {
    const project = await createProject("claim-complete-no-cookie");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const res = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ challenge_id }),
    });
    expect(res.status).toBe(401);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.unauthorized");
  });

  test("POST /projects/:id/claim/complete without the CSRF token returns 403", async () => {
    const project = await createProject("claim-complete-no-csrf");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const cookie = await platformSessionCookie();
    const res = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: { "content-type": "application/json", cookie },
      body: JSON.stringify({ challenge_id }),
    });
    expect(res.status).toBe(403);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.csrf_invalid");
  });

  test("POST /projects/:id/claim/complete with an unknown challenge returns 404", async () => {
    const project = await createProject("claim-complete-unknown");
    const cookie = await platformSessionCookie();
    const res = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id: "ch_doesnotexist" }),
    });
    expect(res.status).toBe(404);
  });

  test("POST /projects/:id/claim/complete without challenge_id returns 400", async () => {
    const project = await createProject("claim-complete-missing-id");
    const cookie = await platformSessionCookie();
    const res = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({}),
    });
    expect(res.status).toBe(400);
  });

  test("POST /projects/:id/claim/init with another project's secret returns 404", async () => {
    const project = await createProject("claim-init-owner");
    const other = await createProject("claim-init-foreign");
    const res = await createProjectClaim(project.id, other.projectSecret);
    expect(res.status).toBe(404);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("proj.not_found");
  });

  test("GET /projects/:id/claim/status without a bearer token returns 401", async () => {
    const project = await createProject("claim-status-no-bearer");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const res = await fetch(
      `${API}/projects/${project.id}/claim/status?challenge_id=${encodeURIComponent(challenge_id)}`,
    );
    expect(res.status).toBe(401);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.unauthorized");
  });

  test("POST /projects/:id/claim/complete with a customer-project session returns 401", async () => {
    const project = await createProject("claim-complete-ineligible");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    // A session for the customer project, not the platform project, must not
    // be able to claim (ADR 046 §2).
    const cookie = await sessionCookie(project.id);
    const res = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie, project.id),
      body: JSON.stringify({ challenge_id }),
    });
    expect(res.status).toBe(401);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.code).toBe("auth.unauthorized");
  });

  test("POST /projects/:id/claim/complete on a mismatched project returns 404", async () => {
    const project = await createProject("claim-complete-path-a");
    const other = await createProject("claim-complete-path-b");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };

    const cookie = await platformSessionCookie();
    const res = await fetch(`${API}/projects/${other.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(res.status).toBe(404);
  });

  test("a claim challenge is single-use: a second completion returns 409", async () => {
    const project = await createProject("claim-single-use");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    const cookie = await platformSessionCookie();
    const url = `${API}/projects/${project.id}/claim/complete`;
    const body = JSON.stringify({ challenge_id });
    const headers = await claimHeaders(cookie);

    const first = await fetch(url, { method: "POST", headers, body });
    expect(first.status).toBe(200);

    const second = await fetch(url, { method: "POST", headers, body });
    expect(second.status).toBe(409);
    const secondBody = (await second.json()) as { code: string; details: Record<string, unknown> };
    expect(secondBody.code).toBe("proj.already_claimed");
    expect(typeof secondBody.details.team_id).toBe("string");
    expect(() => new URL(secondBody.details.dashboard_url as string)).not.toThrow();
  });

  // Mirrors the server: the role assignment is the claim source of truth, so a claim
  // that landed stays reported as completed even after its challenge's TTL.
  test("a completed claim stays completed on status past challenge expiry", async () => {
    const project = await createProject("claim-completed-expired");
    const init = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    const cookie = await platformSessionCookie();
    const complete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id }),
    });
    expect(complete.status).toBe(200);

    expireClaimChallenge(challenge_id);
    const status = await claimStatus(project.id, challenge_id, project.projectSecret);
    expect(status.status).toBe(200);
    const statusBody = (await status.json()) as Record<string, unknown>;
    expect(statusBody.status).toBe("completed");
    expect(typeof statusBody.team_id).toBe("string");
  });

  // The role assignment, not the polled challenge, is the truth: a poll on a pending
  // challenge whose project was claimed through ANOTHER challenge reports
  // completed with the owning team, even once the claim window has closed —
  // never a false "can no longer be claimed" verdict.
  test("a pending challenge on a project claimed elsewhere reports completed", async () => {
    const project = await createProject("claim-cross-challenge-status");
    const first = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id: polled } = (await first.json()) as { challenge_id: string };
    const second = await createProjectClaim(project.id, project.projectSecret);
    const { challenge_id: winner } = (await second.json()) as { challenge_id: string };

    const cookie = await platformSessionCookie();
    const complete = await fetch(`${API}/projects/${project.id}/claim/complete`, {
      method: "POST",
      headers: await claimHeaders(cookie),
      body: JSON.stringify({ challenge_id: winner }),
    });
    expect(complete.status).toBe(200);
    expireClaimWindow(project.id);

    const status = await claimStatus(project.id, polled, project.projectSecret);
    expect(status.status).toBe(200);
    const statusBody = (await status.json()) as Record<string, unknown>;
    expect(statusBody.status).toBe("completed");
    expect(typeof statusBody.team_id).toBe("string");
  });
});

/**
 * The identity provider connection and variable endpoints the CLI's SSO journey
 * needs. The Go service does not exist yet (#1003), so this mock is the only
 * place `connection add` / `plan` / `apply` can be driven end to end.
 */
describe("api-mock idp connections and variables", () => {
  const connection = (over: Record<string, unknown> = {}) => ({
    slug: "google",
    protocol: "oidc",
    template: "google",
    display_name: "Google",
    subject_claim: "sub",
    provisioning: { creation: "auto" },
    oidc: {
      issuer: "https://accounts.google.com",
      scopes: ["openid", "profile", "email"],
      client_id: "${{ GOOGLE_CLIENT_ID }}",
      client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
    },
    ...over,
  });

  async function newProject(name: string): Promise<string> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    return ((await res.json()) as { id: string }).id;
  }

  async function putIdp(projectId: string, idp: object): Promise<Response> {
    return fetch(`${API}/projects/${projectId}/connections`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ connection: idp }),
    });
  }

  test("creates a connection and answers the generated response shape", async () => {
    const projectId = await newProject("idp-create");

    const res = await putIdp(projectId, connection());

    expect(res.status).toBe(201);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.slug).toBe("google");
    expect(String(body.id)).toMatch(/^conn_/);
    expect(String(body.revision_id)).toMatch(/^connrev_/);
  });

  test("a second write of the same slug revises it under one id", async () => {
    // This is what keeps `apply` idempotent: the schema and every flow step
    // reference the slug, so a second connection for it would orphan them.
    const projectId = await newProject("idp-revise");
    const first = (await (await putIdp(projectId, connection())).json()) as Record<string, unknown>;

    const second = await putIdp(projectId, connection({ display_name: "Google Workspace" }));

    expect(second.status).toBe(200);
    const body = (await second.json()) as Record<string, unknown>;
    expect(body.id).toBe(first.id);
    expect(body.revision_id).not.toBe(first.revision_id);
    expect((body.definition as Record<string, unknown>).display_name).toBe("Google Workspace");
  });

  describe("an oidc block that names only some endpoints", () => {
    // The server's rule: none (discovery), or authorization_endpoint, jwks_uri,
    // token_endpoint, and userinfo_endpoint unless id_token_mapping is true.
    const endpoints = {
      authorization_endpoint: "https://idp.test/authorize",
      jwks_uri: "https://idp.test/jwks",
      token_endpoint: "https://idp.test/token",
      userinfo_endpoint: "https://idp.test/userinfo",
    };
    const withOidc = (over: object) =>
      connection({
        oidc: {
          issuer: "https://idp.test",
          scopes: ["openid"],
          client_id: "${{ GOOGLE_CLIENT_ID }}",
          client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
          ...over,
        },
      });

    test.each<[string, object, string[]]>([
      [
        "one endpoint",
        { token_endpoint: endpoints.token_endpoint },
        ["authorization_endpoint", "jwks_uri", "userinfo_endpoint"],
      ],
      ["all but jwks_uri", { ...endpoints, jwks_uri: undefined }, ["jwks_uri"]],
      [
        "userinfo_endpoint alone under id_token_mapping",
        { userinfo_endpoint: endpoints.userinfo_endpoint, id_token_mapping: true },
        ["authorization_endpoint", "jwks_uri", "token_endpoint"],
      ],
    ])(
      "refuses %s with conn.endpoints_partial, listing what is missing",
      async (_case, over, missing) => {
        const projectId = await newProject("idp-endpoints-partial");

        const res = await putIdp(projectId, withOidc(over));

        expect(res.status).toBe(400);
        expect(await res.json()).toEqual({
          code: "conn.endpoints_partial",
          message: "identity provider connection: the endpoints are partially set",
          details: { details: { missing } },
        });
      },
    );

    test("refuses a revision too, before the slug is looked up", async () => {
      const projectId = await newProject("idp-endpoints-partial-revise");
      expect((await putIdp(projectId, connection())).status).toBe(201);

      const res = await putIdp(projectId, withOidc({ jwks_uri: endpoints.jwks_uri }));

      expect(res.status).toBe(400);
      expect(((await res.json()) as { code: string }).code).toBe("conn.endpoints_partial");
    });

    test.each<[string, object]>([
      ["every endpoint", endpoints],
      [
        "every endpoint but userinfo under id_token_mapping",
        { ...endpoints, userinfo_endpoint: undefined, id_token_mapping: true },
      ],
    ])("accepts %s", async (_case, over) => {
      const projectId = await newProject("idp-endpoints-full");

      expect((await putIdp(projectId, withOidc(over))).status).toBe(201);
    });
  });

  test("reads one back by id, and 404s an id the project does not own", async () => {
    const mine = await newProject("idp-read-mine");
    const other = await newProject("idp-read-other");
    const created = (await (await putIdp(mine, connection())).json()) as { id: string };

    const ok = await fetch(`${API}/projects/${mine}/connections/${created.id}`);
    expect(ok.status).toBe(200);

    const foreign = await fetch(`${API}/projects/${other}/connections/${created.id}`);
    expect(foreign.status).toBe(404);
    expect(((await foreign.json()) as { code: string }).code).toBe("conn.not_found");
  });

  test("lists only the project's own connections", async () => {
    const mine = await newProject("idp-list-mine");
    const other = await newProject("idp-list-other");
    await putIdp(mine, connection());
    await putIdp(other, connection({ slug: "github", template: "github" }));

    const res = await fetch(`${API}/projects/${mine}/connections/query`, { method: "POST" });

    expect(res.status).toBe(200);
    const body = (await res.json()) as { connections: { slug: string }[] };
    expect(body.connections.map((i) => i.slug)).toEqual(["google"]);
  });

  test("stores a variable and reads it back", async () => {
    const projectId = await newProject("vars-plain");

    const patch = await fetch(`${API}/projects/${projectId}/variables`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        GOOGLE_CLIENT_ID: { value: "824.apps.googleusercontent.com", secret: false },
      }),
    });
    // 200 with the addressed owner read back, not 204.
    expect(patch.status).toBe(200);
    expect(((await patch.json()) as Record<string, unknown>).GOOGLE_CLIENT_ID).toEqual({
      primary: "824.apps.googleusercontent.com",
      preview: "824.apps.googleusercontent.com",
    });

    const res = await fetch(`${API}/projects/${projectId}/variables`);
    const body = (await res.json()) as Record<string, unknown>;
    expect(body.GOOGLE_CLIENT_ID).toEqual({
      primary: "824.apps.googleusercontent.com",
      preview: "824.apps.googleusercontent.com",
    });
  });

  test("reads and deletes one variable by name", async () => {
    const projectId = await newProject("vars-by-name");
    await fetch(`${API}/projects/${projectId}/variables`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ SESSION_TTL: { value: 900, secret: false } }),
    });

    const read = await fetch(`${API}/projects/${projectId}/variables/SESSION_TTL`);
    expect(read.status).toBe(200);
    expect(await read.json()).toEqual({ primary: 900, preview: 900 });

    const removed = await fetch(`${API}/projects/${projectId}/variables/SESSION_TTL`, {
      method: "DELETE",
    });
    expect(removed.status).toBe(204);
    expect((await fetch(`${API}/projects/${projectId}/variables/SESSION_TTL`)).status).toBe(404);
  });

  test("answers var.not_found for a name the project does not hold", async () => {
    const projectId = await newProject("vars-missing");

    const res = await fetch(`${API}/projects/${projectId}/variables/ABSENT`);

    expect(res.status).toBe(404);
    expect(((await res.json()) as { code?: string }).code).toBe("var.not_found");
  });

  test.each([
    ["a name the schema rejects", "bad-name"],
    ["a name past the length cap", "N".repeat(256)],
  ])("refuses %s rather than reporting it missing", async (_label, name) => {
    // variable-name.yaml allows word characters up to 255, so an unusable name
    // is a bad request: answering `var.not_found` would tell a caller the name
    // is free when it could never be used.
    const projectId = await newProject("vars-invalid-name");

    for (const method of ["GET", "DELETE"]) {
      const res = await fetch(`${API}/projects/${projectId}/variables/${name}`, { method });
      expect(res.status, `${method} ${name}`).toBe(400);
    }
  });

  test("never reads a secret's value back", async () => {
    // ADR 062 §7: a secret can be replaced but not read. Returning the value
    // here would make the encryption it stands for pointless.
    const projectId = await newProject("vars-secret");
    await fetch(`${API}/projects/${projectId}/variables`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ GOOGLE_CLIENT_SECRET: { value: "GOCSPX-real", secret: true } }),
    });

    const body = (await (await fetch(`${API}/projects/${projectId}/variables`)).json()) as Record<
      string,
      unknown
    >;

    expect(body.GOOGLE_CLIENT_SECRET).toEqual({ primary: { secret: true } });
    expect(JSON.stringify(body)).not.toContain("GOCSPX-real");
  });

  test("patches rather than replaces, and null removes a name", async () => {
    const projectId = await newProject("vars-patch");
    const url = `${API}/projects/${projectId}/variables`;
    const patch = (payload: object) =>
      fetch(url, {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(payload),
      });
    await patch({ KEEP: { value: "a", secret: false }, DROP: { value: "b", secret: false } });

    await patch({ DROP: null });

    const body = (await (await fetch(url)).json()) as Record<string, unknown>;
    expect(body.KEEP).toEqual({ primary: "a", preview: "a" });
    expect(body).not.toHaveProperty("DROP");
  });

  test("keeps one project's variables out of another's", async () => {
    const mine = await newProject("vars-mine");
    const other = await newProject("vars-other");
    await fetch(`${API}/projects/${mine}/variables`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ MINE: { value: "x", secret: false } }),
    });

    const body = (await (await fetch(`${API}/projects/${other}/variables`)).json()) as object;

    expect(body).toEqual({});
  });
});

/** The contract details the first pass of these endpoints got wrong. */
describe("api-mock idp and variable contract details", () => {
  const base = {
    slug: "google",
    protocol: "oidc",
    template: "google",
    display_name: "Google",
    subject_claim: "sub",
    provisioning: { creation: "auto" },
    oidc: {
      issuer: "https://accounts.google.com",
      scopes: ["openid"],
      client_id: "${{ GOOGLE_CLIENT_ID }}",
      client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
    },
  };

  async function newProject(name: string): Promise<string> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    return ((await res.json()) as { id: string }).id;
  }

  const putIdp = (projectId: string, idp: object) =>
    fetch(`${API}/projects/${projectId}/connections`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ connection: idp }),
    });

  const queryConnections = (projectId: string, body: object) =>
    fetch(`${API}/projects/${projectId}/connections/query`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });

  test("refuses a revision that changes the connection's identity", async () => {
    // protocol, subject_claim and the authority decide which provider account a
    // stored subject belongs to, so changing one repoints existing identities
    // rather than reconfiguring them.
    const projectId = await newProject("idp-immutable");
    await putIdp(projectId, base);

    const repointed = await putIdp(projectId, {
      ...base,
      oidc: { ...base.oidc, issuer: "https://login.microsoftonline.com/common/v2.0" },
    });

    expect(repointed.status).toBe(400);
    expect(await repointed.json()).toMatchObject({
      code: "conn.field_immutable",
      details: { details: { fields: ["oidc.issuer"] } },
    });

    // An absent subject_claim reads as `sub`, so dropping an explicit one is no
    // change, while naming another claim is.
    const implicitSub = await putIdp(projectId, { ...base, subject_claim: undefined });

    expect(implicitSub.status).toBe(200);

    const otherClaim = await putIdp(projectId, { ...base, subject_claim: "oid" });

    expect(otherClaim.status).toBe(400);
    expect(await otherClaim.json()).toMatchObject({
      details: { details: { fields: ["subject_claim"] } },
    });
  });

  test("accepts a revision that changes something mutable", async () => {
    const projectId = await newProject("idp-mutable");
    await putIdp(projectId, base);

    const revised = await putIdp(projectId, {
      ...base,
      oidc: { ...base.oidc, scopes: ["openid", "profile"] },
    });

    expect(revised.status).toBe(200);
  });

  test("applies a slug filter instead of returning every connection", async () => {
    const projectId = await newProject("idp-filter");
    await putIdp(projectId, base);
    await putIdp(projectId, { ...base, slug: "acme", template: "oidc-generic" });

    const res = await queryConnections(projectId, {
      filter: [{ field: "slug", operation: "equals", value: "acme" }],
    });

    const body = (await res.json()) as { connections: { slug: string }[] };
    expect(body.connections.map((i) => i.slug)).toEqual(["acme"]);
  });

  test("honours limit and sort direction", async () => {
    const projectId = await newProject("idp-sort");
    await putIdp(projectId, base);
    await putIdp(projectId, { ...base, slug: "acme", template: "oidc-generic" });

    const res = await queryConnections(projectId, {
      limit: 1,
      sorting: { field: "slug", direction: "desc" },
    });

    const body = (await res.json()) as { connections: { slug: string }[] };
    expect(body.connections.map((i) => i.slug)).toEqual(["google"]);
  });

  test("rejects a malformed query body rather than ignoring it", async () => {
    const projectId = await newProject("idp-badquery");

    const res = await queryConnections(projectId, { limit: "lots" });

    expect(res.status).toBe(400);
  });

  test("keeps each kind's value separate", async () => {
    // Nothing falls back between kinds: a preview value is its own, and a
    // removal naming a kind leaves the other kind's value.
    const projectId = await newProject("vars-kinds");
    const url = (kind?: string) =>
      `${API}/projects/${projectId}/variables${kind === undefined ? "" : `?kind=${kind}`}`;
    const write = (kind: string | undefined, payload: object) =>
      fetch(url(kind), {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(payload),
      });
    await write(undefined, { SHARED: "prod" });
    await write("preview", { SHARED: "test" });

    expect(await (await fetch(url())).json()).toEqual({
      SHARED: { primary: "prod", preview: "test" },
    });
    expect(await (await fetch(url("primary"))).json()).toEqual({ SHARED: { primary: "prod" } });

    const removed = await fetch(`${API}/projects/${projectId}/variables/SHARED?kind=preview`, {
      method: "DELETE",
    });
    expect(removed.status).toBe(204);
    expect((await fetch(`${API}/projects/${projectId}/variables/SHARED?kind=preview`)).status).toBe(
      404,
    );
    expect(await (await fetch(url())).json()).toEqual({ SHARED: { primary: "prod" } });
  });

  test("writes a secret naming no kind for primary only, removing the preview value", async () => {
    const projectId = await newProject("vars-secret-kind");
    const url = `${API}/projects/${projectId}/variables`;
    await fetch(url, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ TOKEN: "plain", HOST: "example.com" }),
    });
    await fetch(url, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ TOKEN: { value: "s3cr3t", secret: true } }),
    });

    expect(await (await fetch(url)).json()).toEqual({
      TOKEN: { primary: { secret: true } },
      HOST: { primary: "example.com", preview: "example.com" },
    });
  });

  test("answers not found for the variables of a deployment the project does not hold", async () => {
    const projectId = await newProject("vars-deployment");

    const res = await fetch(
      `${API}/projects/${projectId}/deployments/dep_01KX5N7C9D2E7F0N9WD3P2E4YM6/variables`,
    );

    expect(res.status).toBe(404);
    expect(((await res.json()) as { code?: string }).code).toBe("dep.not_found");
  });

  test("reads back what the write did not touch", async () => {
    const projectId = await newProject("vars-readback");
    const url = `${API}/projects/${projectId}/variables`;
    const write = (payload: object) =>
      fetch(url, {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(payload),
      });
    await write({ FIRST: { value: "a", secret: false } });

    const second = await write({ SECOND: { value: "b", secret: false } });

    const body = (await second.json()) as Record<string, unknown>;
    expect(body).toEqual({
      FIRST: { primary: "a", preview: "a" },
      SECOND: { primary: "b", preview: "b" },
    });
  });
});
/** Publishes a schema of the project and answers the revision it wrote. */
async function publishedRevision(projectId: string, objectType: string): Promise<string> {
  const res = await fetch(`${API}/projects/${projectId}/schemas`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      kind: "user-schema",
      metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
      objectType,
      "x-auth-methods": { passkey: { enabled: true } },
    }),
  });
  expect(res.status).toBe(201);
  return ((await res.json()) as { revision_id: string }).revision_id;
}

describe("api-mock releases and deployments", () => {
  async function newProject(name: string): Promise<{ id: string; secret: string }> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    const body = (await res.json()) as { id: string; project_secret: string };
    return { id: body.id, secret: body.project_secret };
  }

  const addPrimary = (id: string, secret: string, pattern: string) =>
    fetch(`${API}/projects/${id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${secret}` },
      body: JSON.stringify({ pattern, kind: "primary" }),
    });

  const addPreview = (id: string, secret: string, pattern: string) =>
    fetch(`${API}/projects/${id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${secret}` },
      body: JSON.stringify({ pattern, kind: "preview" }),
    });

  /** What a release pins: the schema the project publishes under `objectType`. */
  type Pin = { objectType: string; message?: string };
  const rel1: Pin = { objectType: "rel-one" };
  const rel2: Pin = { objectType: "rel-two" };
  const pinned = new Map<string, string>();

  /** Creates a release pinning `objectType`, which the project publishes on first use. */
  const createRelease = async (id: string, secret: string, { objectType, ...body }: Pin) => {
    const key = `${id}/${objectType}`;
    const revisionId = pinned.get(key) ?? (await publishedRevision(id, objectType));
    pinned.set(key, revisionId);
    return fetch(`${API}/projects/${id}/releases`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${secret}` },
      body: JSON.stringify({ ...body, pointers: [{ kind: "schema", revision_id: revisionId }] }),
    });
  };

  const createDeployment = (id: string, secret: string, body: object) =>
    fetch(`${API}/projects/${id}/deployments`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${secret}` },
      body: JSON.stringify(body),
    });

  /**
   * The primary origin the projects of the revoke, guard and status tests list.
   */
  const PRIMARY_URL = "https://app.acme.com";

  /**
   * The preview pattern the projects of the revoke and status tests list.
   */
  const PREVIEW_PATTERN = "https://*-acmeinc.vercel.app";

  /**
   * Builds a release of the project as its operator.
   *
   * @param project - The project's id and secret.
   * @param pin - What the release pins.
   * @returns The release, as the platform answered the create.
   */
  async function released(project: { id: string; secret: string }, pin: Pin) {
    const created = await createRelease(project.id, project.secret, pin);

    return (await created.json()) as { id: string };
  }

  /**
   * Deploys a release of the project as its operator.
   *
   * @param project - The project's id and secret.
   * @param body - What to deploy and where, as the API takes it.
   * @returns The deployment, as the platform answered the create.
   */
  async function deployed(project: { id: string; secret: string }, body: object) {
    const created = await createDeployment(project.id, project.secret, body);

    return (await created.json()) as { id: string };
  }

  /**
   * Removes a live preview as the project's operator.
   *
   * @param project - The project's id and secret.
   * @param origin - The preview URL to remove.
   * @returns The platform's answer.
   */
  function removeLivePreview(
    project: { id: string; secret: string },
    origin: string,
  ): Promise<Response> {
    return fetch(`${API}/projects/${project.id}/previews/remove`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ origin }),
    });
  }

  test("freezes the variables of the deployment's kind, untouched by later writes", async () => {
    const project = await newProject("deployment-frozen-variables");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const variables = `${API}/projects/${project.id}/variables`;
    const write = (kind: string, payload: object) =>
      fetch(`${variables}?kind=${kind}`, {
        method: "PATCH",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(payload),
      });
    await write("primary", { HOST: "app.acme.com", TOKEN: { value: "s3cr3t", secret: true } });
    await write("preview", { HOST: "preview.acme.com" });
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const deployment = (await (
      await createDeployment(project.id, project.secret, {
        release_id: release.id,
        targets: "primary",
      })
    ).json()) as { id: string };
    await write("primary", { HOST: "changed.acme.com" });

    const res = await fetch(
      `${API}/projects/${project.id}/deployments/${deployment.id}/variables`,
      { headers: { authorization: `Bearer ${project.secret}` } },
    );

    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ HOST: "app.acme.com", TOKEN: { secret: true } });
  });

  test("reuses the restored deployment's frozen variables on rollback", async () => {
    const project = await newProject("rollback-frozen-variables");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const write = (payload: object) =>
      fetch(`${API}/projects/${project.id}/variables`, {
        method: "PATCH",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(payload),
      });
    const deploy = async (body: Pin) => {
      const release = (await (await createRelease(project.id, project.secret, body)).json()) as {
        id: string;
      };
      return (await (
        await createDeployment(project.id, project.secret, {
          release_id: release.id,
          targets: "primary",
        })
      ).json()) as { id: string };
    };
    await write({ HOST: "first.acme.com" });
    const first = await deploy(rel1);
    await write({ HOST: "second.acme.com" });
    await deploy(rel2);
    const rolledBack = (await (
      await fetch(`${API}/projects/${project.id}/deployments/${first.id}/rollback`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({}),
      })
    ).json()) as { id: string };

    const res = await fetch(
      `${API}/projects/${project.id}/deployments/${rolledBack.id}/variables`,
      { headers: { authorization: `Bearer ${project.secret}` } },
    );

    expect(await res.json()).toEqual({ HOST: "first.acme.com" });
  });

  test("refuses a bundled flow definition with a key the definition does not have", async () => {
    const project = await newProject("release-build-flow-key");
    const res = await fetch(`${API}/projects/${project.id}/releases/build`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({
        bundle: { flow_definitions: [{ ...validFlowDefinitionBody(), status: "active" }] },
      }),
    });
    expect(res.status).toBe(400);
    expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
  });

  test("builds a release whose bundle carries a connection, resolving it by slug", async () => {
    const project = await newProject("release-build-idps");
    const connection = (secret: string) => ({
      slug: "google",
      protocol: "oidc",
      template: "google",
      display_name: "Google",
      oidc: {
        issuer: "https://accounts.google.com",
        client_id: "111.apps.googleusercontent.com",
        client_secret: secret,
        scopes: ["openid"],
      },
    });
    const build = (body: object) =>
      fetch(`${API}/projects/${project.id}/releases/build`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(body),
      });

    const first = await build({
      bundle: { schemas: [], flow_definitions: [], connections: [connection("${{ A }}")] },
    });

    expect(first.status).toBe(201);
    const pointers = ((await first.json()) as { pointers: { kind: string; handle: string }[] })
      .pointers;
    expect(pointers).toContainEqual(expect.objectContaining({ kind: "idp", handle: "google" }));

    // The connection is the project's now, created by the build rather than by
    // a separate write before it.
    const listed = (await (
      await fetch(`${API}/projects/${project.id}/connections/query`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({}),
      })
    ).json()) as { connections: { slug: string }[] };
    expect(listed.connections.map((idp) => idp.slug)).toEqual(["google"]);

    // A changed document revises the same connection, so the slug keeps
    // pointing at it rather than a second one appearing.
    await build({
      bundle: { schemas: [], flow_definitions: [], connections: [connection("${{ B }}")] },
    });
    const again = (await (
      await fetch(`${API}/projects/${project.id}/connections/query`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({}),
      })
    ).json()) as { connections: { slug: string }[] };
    expect(again.connections).toHaveLength(1);
  });

  test("pins a bundled application and serves the revision it pins", async () => {
    const project = await newProject("release-build-application");
    const application = (redirect: string) => ({
      slug: "shop",
      name: "Shop",
      clients: [
        {
          slug: "web",
          client_id: "shop-web",
          type: "confidential",
          secret: "${{ SHOP_WEB_SECRET }}",
          grant_types: ["authorization_code"],
          redirect_uris: [redirect],
        },
      ],
    });
    const build = async (redirect: string) => {
      const res = await fetch(`${API}/projects/${project.id}/releases/build`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ bundle: { applications: [application(redirect)] } }),
      });
      expect(res.status).toBe(201);
      const pointers = (
        (await res.json()) as {
          pointers: { kind: string; handle: string; revision_id: string }[];
        }
      ).pointers;
      const pointer = pointers.find((candidate) => candidate.kind === "application");
      expect(pointer).toMatchObject({ handle: "shop" });
      return pointer?.revision_id as string;
    };
    const read = async (revisionId: string) =>
      fetch(`${API}/projects/${project.id}/applications/revisions/${revisionId}`, {
        headers: { authorization: `Bearer ${project.secret}` },
      });

    // A bundle of only an application is a release, as on the server.
    const first = await build("https://shop.example.com/callback");
    const second = await build("https://shop.example.com/cb");

    expect(second).not.toBe(first);
    const pinned = await read(first);
    expect(pinned.status).toBe(200);
    expect(await pinned.json()).toMatchObject({
      revision_id: first,
      slug: "shop",
      declared: true,
      definition: { clients: [{ redirect_uris: ["https://shop.example.com/callback"] }] },
    });
    expect((await read("apprev_missing")).status).toBe(404);
  });

  test("refuses a build that would change a connection's fixed field", async () => {
    const project = await newProject("release-build-idp-immutable");
    const connection = (issuer: string) => ({
      slug: "google",
      protocol: "oidc",
      template: "google",
      display_name: "Google",
      oidc: {
        issuer,
        client_id: "111.apps.googleusercontent.com",
        client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
        scopes: ["openid"],
      },
    });
    const build = (body: object) =>
      fetch(`${API}/projects/${project.id}/releases/build`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(body),
      });
    await build({
      bundle: {
        schemas: [],
        flow_definitions: [],
        connections: [connection("https://accounts.google.com")],
      },
    });

    const res = await build({
      bundle: {
        schemas: [],
        flow_definitions: [],
        connections: [connection("https://login.microsoftonline.com")],
      },
    });

    expect(res.status).toBe(400);
    expect(await res.json()).toMatchObject({
      code: "rel.invalid",
      details: {
        resources: [
          {
            kind: "idp",
            handle: "google",
            code: "conn.field_immutable",
            details: { details: { fields: ["oidc.issuer"] } },
          },
        ],
      },
    });
  });

  test("evaluates a password policy as a password set would, storing nothing", async () => {
    const project = await newProject("policy-evaluate");
    const evaluate = (body: object) =>
      fetch(`${API}/projects/${project.id}/policies/evaluate`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ policy: "password", ...body }),
      });
    const decision = async (body: object) => {
      const res = await evaluate(body);
      expect(res.status).toBe(200);
      return res.json();
    };

    expect(
      await decision({ config: { min_length: 12 }, input: { password: "a-long-enough-one" } }),
    ).toEqual({
      allowed: true,
    });
    expect(await decision({ config: { min_length: 12 }, input: { password: "short1" } })).toEqual({
      allowed: false,
      code: "user.password_policy_violation",
      violations: { min_length: 12 },
    });
    // 13 code points, 14 bytes.
    expect(
      await decision({ config: { min_length: 14 }, input: { password: "Passwört12345" } }),
    ).toMatchObject({
      violations: { min_length: 14 },
    });
    expect(await decision({ config: {}, input: { password: "" } })).toEqual({
      allowed: false,
      code: "user.password_empty",
    });
    expect(await decision({ config: {}, input: { password: "a".repeat(65) } })).toMatchObject({
      violations: { max_length: 64 },
    });
    expect(
      await decision({
        config: { history_depth: 2 },
        input: { password: "reused" },
        facts: { history_matches: [false, true] },
      }),
    ).toMatchObject({ violations: { history_depth: 2 } });
    expect(
      await decision({
        config: { history_depth: 2 },
        input: { password: "reused" },
        facts: { self_service: false, history_matches: [true] },
      }),
    ).toEqual({ allowed: true });

    const contradicting = await evaluate({
      config: { min_length: 20, max_length: 10 },
      input: { password: "x" },
    });
    expect(contradicting.status).toBe(400);
    expect(((await contradicting.json()) as { code: string }).code).toBe("pol.invalid");
    for (const malformed of [
      { config: { min_lenght: 12 }, input: { password: "x" } },
      { config: {}, input: { password: "x", passwd: "x" } },
      { config: { history_depth: 2 }, input: { password: "x" }, facts: { history_match: [true] } },
      { config: {}, input: { password: "a".repeat(4097) } },
      {
        config: {},
        input: { password: "x" },
        facts: { history_matches: [false, false, false, false, true] },
      },
    ]) {
      const res = await evaluate(malformed);
      expect(res.status, JSON.stringify(malformed)).toBe(400);
      expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
    }

    const listed = (await (
      await fetch(`${API}/projects/${project.id}/policies`, {
        headers: { authorization: `Bearer ${project.secret}` },
      })
    ).json()) as { policies: unknown[] };
    expect(listed.policies).toEqual([]);
  });

  test("evaluates an authentication policy on the stated checks, as the server counts them", async () => {
    const project = await newProject("policy-evaluate-authentication");
    const evaluate = (body: object): Promise<Response> =>
      fetch(`${BASE}/projects/${project.id}/policies/evaluate`, {
        method: "POST",
        headers: { authorization: `Bearer ${project.secret}`, "content-type": "application/json" },
        body: JSON.stringify({
          policy: "authentication",
          config: { mfa_enforced: true },
          operation: "auth.attempt.hand_off",
          ...body,
        }),
      });
    const verified_at = "2026-04-28T15:32:00Z";
    const password = { method: "password", verified_at };
    const passkey = (user_verified: boolean): object => ({
      method: "passkey",
      verified_at,
      payload: { method: "passkey", credential_id: "Y3JlZGVudGlhbDE", user_verified },
    });
    const decision = async (...completed_factors: object[]): Promise<unknown> =>
      (await evaluate({ facts: { completed_factors } })).json();
    const denied = {
      allowed: false,
      code: "att.unmet_authentication_requirements",
      violations: { mfa: true },
    };

    // No credential: the handoff would return att.not_completed, so no code.
    expect(await decision()).toEqual({ allowed: false, violations: { mfa: true } });
    expect(await decision({ method: "identifier", verified_at })).toEqual({
      allowed: false,
      violations: { mfa: true },
    });
    expect(await decision(password)).toEqual(denied);
    expect(await decision(passkey(false))).toEqual(denied);
    expect(await decision({ method: "sso", verified_at })).toEqual(denied);
    expect(await decision({ method: "sso", verified_at }, passkey(false))).toEqual(denied);
    // A token refresh and a session read are not refused yet: no code.
    expect(
      await (
        await evaluate({ operation: "session.read", facts: { completed_factors: [password] } })
      ).json(),
    ).toEqual({ allowed: false, violations: { mfa: true } });
    expect(await decision(passkey(true))).toEqual({ allowed: true });
    expect(await decision(password, passkey(false))).toEqual({ allowed: true });
    expect(
      await (await evaluate({ config: {}, facts: { completed_factors: [password] } })).json(),
    ).toEqual({ allowed: true });

    for (const malformed of [
      { operation: undefined },
      { operation: "user.create" },
      { completed_factors: [] },
      { facts: { completed_factors: [{ method: "passkey", verified_at }] } },
      {
        facts: {
          completed_factors: [
            { ...password, payload: (passkey(true) as { payload: object }).payload },
          ],
        },
      },
    ]) {
      const res = await evaluate(malformed);
      expect(res.status, JSON.stringify(malformed)).toBe(400);
      expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
    }
  });

  test("evaluates a client admission policy as the OAuth server would, fetching nothing", async () => {
    const project = await newProject("policy-evaluate-client");
    const evaluate = (body: object): Promise<Response> =>
      fetch(`${API}/projects/${project.id}/policies/evaluate`, {
        method: "POST",
        headers: { authorization: `Bearer ${project.secret}`, "content-type": "application/json" },
        body: JSON.stringify({ policy: "client_admission", ...body }),
      });
    const decision = async (hosts: string[] | undefined, client_id: string): Promise<unknown> => {
      const config = hosts === undefined ? {} : { document_hosts: hosts };
      return (await evaluate({ config, input: { client_id } })).json();
    };
    const named = ["client.example.com", "agent.example.org:8443"];
    const client = "https://client.example.com/oauth/client-metadata.json";

    expect(await decision(named, client)).toEqual({ allowed: true });
    expect(await decision(named, "https://agent.example.org:8443/client.json")).toEqual({
      allowed: true,
    });
    expect(await decision(undefined, "https://other.example.com/client.json")).toEqual({
      allowed: true,
    });
    for (const refused of [
      "https://other.example.com/client.json",
      // A host is matched whole, with the port its client IDs name.
      "https://sub.client.example.com/client.json",
      "https://agent.example.org/client.json",
    ]) {
      expect(await decision(named, refused), refused).toEqual({
        allowed: false,
        code: "clientdoc.not_admitted",
      });
    }
    // No host named admits none.
    expect(await decision([], client)).toEqual({ allowed: false, code: "clientdoc.not_admitted" });
    // A default port a client ID spells out is part of its host, as on the
    // server, which compares the host as written.
    const spelled = ["client.example.com:443"];
    expect(await decision(spelled, "https://client.example.com:443/client.json")).toEqual({
      allowed: true,
    });
    expect(await decision(spelled, client)).toEqual({
      allowed: false,
      code: "clientdoc.not_admitted",
    });
    expect(await decision(named, "https://client.example.com:443/client.json")).toEqual({
      allowed: false,
      code: "clientdoc.not_admitted",
    });
    for (const noDocumentUrl of [
      "http://client.example.com/client.json",
      "https://client.example.com",
      "https://Client.example.com/client.json",
      "https://client.example.com/client.json#fragment",
      "client_1",
    ]) {
      expect(await decision(named, noDocumentUrl), noDocumentUrl).toEqual({
        allowed: false,
        code: "clientdoc.invalid",
      });
    }

    for (const malformed of [
      { config: { hosts: named }, input: { client_id: client } },
      { config: { document_hosts: ["https://client.example.com"] }, input: { client_id: client } },
      { config: { document_hosts: ["Client.example.com"] }, input: { client_id: client } },
      { config: { document_hosts: [client, client] }, input: { client_id: client } },
      { config: { document_hosts: named }, input: { host: "client.example.com" } },
      { config: { document_hosts: named }, input: { client_id: client, facts: {} } },
    ]) {
      const res = await evaluate(malformed);
      expect(res.status, JSON.stringify(malformed)).toBe(400);
      expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
    }
  });

  test("builds a release whose bundle carries a policy, revising it only when it changes", async () => {
    const project = await newProject("release-build-policies");
    const policy = (min_length: number) => ({
      policy: "password",
      config: { min_length },
    });
    const build = (body: object) =>
      fetch(`${API}/projects/${project.id}/releases/build`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(body),
      });
    const listed = async () =>
      (
        (await (
          await fetch(`${API}/projects/${project.id}/policies`, {
            headers: { authorization: `Bearer ${project.secret}` },
          })
        ).json()) as { policies: { id: string; revision_id: string; config: object }[] }
      ).policies;

    const first = await build({ bundle: { policies: [policy(12)] } });
    expect(first.status).toBe(201);
    const pointers = ((await first.json()) as { pointers: { kind: string; handle: string }[] })
      .pointers;
    expect(pointers).toContainEqual(
      expect.objectContaining({ kind: "policy", handle: "password" }),
    );
    const [published] = await listed();
    expect(published?.config).toEqual({ min_length: 12 });

    await build({ bundle: { policies: [policy(14)] } });
    const [revised] = await listed();
    expect(revised?.id).toBe(published?.id);
    expect(revised?.revision_id).not.toBe(published?.revision_id);
    expect(revised?.config).toEqual({ min_length: 14 });

    // Going back adds a revision, as the service does, so the earlier config
    // applies again and the build is a new release rather than the first one.
    const back = await build({ bundle: { policies: [policy(12)] } });
    expect(back.status).toBe(201);
    const [again] = await listed();
    expect(again?.config).toEqual({ min_length: 12 });
    expect(again?.revision_id).not.toBe(published?.revision_id);
  });

  test("refuses a bundle whose policy breaks its template's rule, or carries one twice", async () => {
    const project = await newProject("release-build-policy-invalid");
    const build = (body: object) =>
      fetch(`${API}/projects/${project.id}/releases/build`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify(body),
      });

    const contradicting = await build({
      bundle: {
        policies: [{ policy: "password", config: { min_length: 20, max_length: 10 } }],
      },
    });
    expect(contradicting.status).toBe(400);
    const refused = (await contradicting.json()) as {
      code: string;
      details: { resources: { kind: string; code: string }[] };
    };
    expect(refused.code).toBe("rel.invalid");
    expect(refused.details.resources).toEqual([
      expect.objectContaining({ kind: "policy", code: "pol.invalid" }),
    ]);

    const once = { policy: "password", config: {} };
    const twice = await build({ bundle: { policies: [once, once] } });
    expect(twice.status).toBe(400);
    expect(
      ((await twice.json()) as { details: { resources: unknown[] } }).details.resources,
    ).toHaveLength(2);
  });

  test("creates a release and dedupes a resubmission on content", async () => {
    const project = await newProject("release-create");

    const first = await createRelease(project.id, project.secret, { ...rel1, message: "one" });
    expect(first.status).toBe(201);
    const created = (await first.json()) as { id: string; content_hash: string; revoked_at: null };
    expect(created.content_hash).toMatch(/^sha256:[0-9a-f]{64}$/);
    expect(created.revoked_at).toBeNull();

    const again = await createRelease(project.id, project.secret, { ...rel1, message: "two" });
    expect(again.status).toBe(200);
    expect(((await again.json()) as { id: string }).id).toBe(created.id);
  });

  test("filters the release list by content hash", async () => {
    const project = await newProject("release-filter");
    const created = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      content_hash: string;
    };

    const match = await fetch(
      `${API}/projects/${project.id}/releases?content_hash=${encodeURIComponent(created.content_hash)}`,
    );
    expect(((await match.json()) as { releases: unknown[] }).releases).toHaveLength(1);

    const miss = await fetch(
      `${API}/projects/${project.id}/releases?content_hash=sha256:${"0".repeat(64)}`,
    );
    expect(((await miss.json()) as { releases: unknown[] }).releases).toHaveLength(0);
  });

  test("deploys a release to every primary origin and is idempotent", async () => {
    const project = await newProject("deploy-primary");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    const first = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
    });
    expect(first.status).toBe(201);
    const deployment = (await first.json()) as {
      targets: { origin: string }[];
      release_id: string;
    };
    expect(deployment.targets).toEqual([{ origin: "https://app.acme.com" }]);

    const again = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
    });
    expect(again.status).toBe(200);
  });

  test("rejects primary with no primary origin, and an unknown origin", async () => {
    const project = await newProject("deploy-no-primary");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    const noPrimary = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
    });
    expect(noPrimary.status).toBe(400);
    expect(((await noPrimary.json()) as { code: string }).code).toBe("dep.invalid");

    const unknown = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: ["https://not-allowed.example.com"],
    });
    expect(unknown.status).toBe(403);
    expect(((await unknown.json()) as { code: string }).code).toBe("proj.origin_not_allowed");
  });

  test("carries the deployment kind, and turns a replaced one inactive", async () => {
    const project = await newProject("deploy-kind-status");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const first = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const second = (await (await createRelease(project.id, project.secret, rel2)).json()) as {
      id: string;
    };

    const live = await createDeployment(project.id, project.secret, {
      release_id: first.id,
      targets: "primary",
    });
    expect(await live.json()).toMatchObject({ kind: "primary", status: "live" });

    await createDeployment(project.id, project.secret, {
      release_id: second.id,
      targets: "primary",
    });

    const history = (await (
      await fetch(`${API}/projects/${project.id}/deployments`, {
        headers: { authorization: `Bearer ${project.secret}` },
      })
    ).json()) as { deployments: { release_id: string; status: string }[] };
    expect(history.deployments.find((entry) => entry.release_id === first.id)?.status).toBe(
      "inactive",
    );
  });

  test("refuses a primary origin named one by one", async () => {
    const project = await newProject("deploy-exact-primary");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    const res = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: ["https://app.acme.com"],
    });

    expect(res.status).toBe(400);
    expect(await res.json()).toMatchObject({
      code: "dep.invalid",
      message: "deployment: deploy to primary origins with the primary target",
    });
  });

  test("refuses a rollback whose expected deployment is no longer the newest", async () => {
    const project = await newProject("deploy-rollback-guard");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const first = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const firstDeploy = (await (
      await createDeployment(project.id, project.secret, {
        release_id: first.id,
        targets: "primary",
      })
    ).json()) as { id: string };
    const second = (await (await createRelease(project.id, project.secret, rel2)).json()) as {
      id: string;
    };
    await createDeployment(project.id, project.secret, {
      release_id: second.id,
      targets: "primary",
    });

    const rollback = await fetch(
      `${API}/projects/${project.id}/deployments/${firstDeploy.id}/rollback`,
      {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ expected_deployment_id: firstDeploy.id }),
      },
    );

    expect(rollback.status).toBe(409);
    expect(((await rollback.json()) as { code: string }).code).toBe("dep.conflict");
  });

  test("refuses a deploy that names an expected deployment where nothing is deployed", async () => {
    const project = await newProject("deploy-guard-nothing-deployed");
    await addPrimary(project.id, project.secret, PRIMARY_URL);
    const release = await released(project, rel1);

    const refused = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
      expected_deployment_id: "dep_none",
    });

    expect(refused.status).toBe(409);
    expect(await refused.json()).toMatchObject({
      code: "dep.conflict",
      details: { deployment: null },
    });
  });

  test("names a removed preview as the live deployment a new one to its URL replaces", async () => {
    const previewUrl = "https://x-acmeinc.vercel.app";
    const project = await newProject("deploy-guard-removed-preview");
    await addPrimary(project.id, project.secret, PRIMARY_URL);
    await addPreview(project.id, project.secret, PREVIEW_PATTERN);
    const release = await released(project, rel1);
    const primary = await deployed(project, { release_id: release.id, targets: "primary" });
    const preview = await deployed(project, {
      release_id: release.id,
      targets: [previewUrl],
      ttl: "PT1H",
    });
    await removeLivePreview(project, previewUrl);

    const refused = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [previewUrl],
      expected_deployment_id: primary.id,
    });

    expect(refused.status).toBe(409);
    expect(await refused.json()).toMatchObject({
      code: "dep.conflict",
      details: { deployment: { id: preview.id, status: "live" } },
    });
  });

  test("deploys by digest the release of this project, not another's with the same digest", async () => {
    const first = await newProject("deploy-digest-a");
    const second = await newProject("deploy-digest-b");
    await addPrimary(second.id, second.secret, "https://app.acme.com");
    // Built from one bundle, since a release that pins revisions digests their ids.
    const build = async (project: { id: string; secret: string }) =>
      (await (
        await fetch(`${API}/projects/${project.id}/releases/build`, {
          method: "POST",
          headers: {
            "content-type": "application/json",
            authorization: `Bearer ${project.secret}`,
          },
          body: JSON.stringify({ bundle: { schemas: [getDefaultHumanUserSchema()] } }),
        })
      ).json()) as { content_hash: string };
    const other = await build(first);
    const own = await build(second);
    expect(own.content_hash).toBe(other.content_hash);

    const deployed = await createDeployment(second.id, second.secret, {
      content_hash: own.content_hash,
      targets: "primary",
    });

    expect(deployed.status).toBe(201);
  });

  test("writes a new preview deployment for a release the URL already serves", async () => {
    const project = await newProject("deploy-preview-renewal");
    await fetch(`${API}/projects/${project.id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ pattern: "https://*-acme.vercel.app", kind: "preview" }),
    });
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const body = { release_id: release.id, targets: ["https://x-acme.vercel.app"], ttl: "PT1H" };
    await createDeployment(project.id, project.secret, body);

    const renewed = await createDeployment(project.id, project.secret, { ...body, ttl: "P30D" });

    expect(renewed.status).toBe(201);
  });

  test("gives a preview deployment without a ttl the project's default expiry", async () => {
    const project = await newProject("deploy-preview-default-ttl");
    await fetch(`${API}/projects/${project.id}/origins`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ pattern: "https://*-acme.vercel.app", kind: "preview" }),
    });
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: ["https://x-acme.vercel.app"],
    });

    const listed = (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
      previews: { expires_at: string }[];
    };
    expect(new Date(listed.previews[0]?.expires_at as string).getTime()).toBeGreaterThan(
      Date.now(),
    );
  });

  test("a rollback keeps the origins it froze when one is no longer primary", async () => {
    const project = await newProject("deploy-rollback-removed");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    await addPrimary(project.id, project.secret, "https://www.acme.com");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const deployment = (await (
      await createDeployment(project.id, project.secret, {
        release_id: release.id,
        targets: "primary",
      })
    ).json()) as { id: string };
    await fetch(`${API}/projects/${project.id}/origins/remove`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ pattern: "https://www.acme.com" }),
    });

    const rollback = await fetch(
      `${API}/projects/${project.id}/deployments/${deployment.id}/rollback`,
      {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ message: "revert" }),
      },
    );

    expect(rollback.status).toBe(200);
    const restored = (await rollback.json()) as { targets: { origin: string }[] };
    expect(restored.targets.map((target) => target.origin)).toEqual([
      "https://app.acme.com",
      "https://www.acme.com",
    ]);
  });

  test("a live read leaves out an origin the newest primary deployment does not name", async () => {
    const project = await newProject("deploy-rollback-narrower");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const narrow = (await (
      await createDeployment(project.id, project.secret, {
        release_id: release.id,
        targets: "primary",
      })
    ).json()) as { id: string };
    await addPrimary(project.id, project.secret, "https://www.acme.com");
    await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
    });
    await fetch(`${API}/projects/${project.id}/deployments/${narrow.id}/rollback`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ message: "revert" }),
    });

    const live = (await (
      await fetch(`${API}/projects/${project.id}/deployments?live=true`, {
        headers: { authorization: `Bearer ${project.secret}` },
      })
    ).json()) as { deployments: { targets: { origin: string }[] }[] };

    expect(
      live.deployments.flatMap((deployment) => deployment.targets.map((target) => target.origin)),
    ).toEqual(["https://app.acme.com"]);
  });

  test("rolls back to an earlier deployment, reversing the live release", async () => {
    const project = await newProject("deploy-rollback");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const first = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const firstDeploy = (await (
      await createDeployment(project.id, project.secret, {
        release_id: first.id,
        targets: "primary",
      })
    ).json()) as { id: string };

    const second = (await (await createRelease(project.id, project.secret, rel2)).json()) as {
      id: string;
    };
    await createDeployment(project.id, project.secret, {
      release_id: second.id,
      targets: "primary",
    });

    const rollback = await fetch(
      `${API}/projects/${project.id}/deployments/${firstDeploy.id}/rollback`,
      {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ message: "revert" }),
      },
    );
    expect(rollback.status).toBe(201);
    const rolled = (await rollback.json()) as {
      release_id: string;
      metadata: { reason: string; rollback_to: string };
    };
    expect(rolled.release_id).toBe(first.id);
    expect(rolled.metadata.reason).toBe("rollback");
    expect(rolled.metadata.rollback_to).toBe(firstDeploy.id);

    const live = (await (
      await fetch(`${API}/projects/${project.id}/deployments?live=true`)
    ).json()) as { deployments: { release_id: string }[] };
    expect(live.deployments).toHaveLength(1);
    expect(live.deployments[0]?.release_id).toBe(first.id);
  });

  test("a preview deployment defaults an omitted ttl and writes one preview per URL", async () => {
    const project = await newProject("deploy-preview");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const url = "https://acme-git-sso-acmeinc.vercel.app";

    // An omitted ttl is accepted: the project's default applies, so the preview
    // is written with a future expiry rather than being refused.
    const deployed = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [url],
    });
    expect(deployed.status).toBe(201);
    const body = (await deployed.json()) as { targets: { origin: string }[] };
    expect(body.targets).toEqual([{ origin: url }]);

    const listed = (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
      previews: { origin: string; expires_at: string }[];
    };
    expect(listed.previews.map((preview) => preview.origin)).toEqual([url]);
    expect(new Date(listed.previews[0]?.expires_at as string).getTime()).toBeGreaterThan(
      Date.now(),
    );
  });

  test("refuses a deployment that mixes preview URLs with primary origins", async () => {
    const project = await newProject("deploy-mixed");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    const mixed = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: ["https://app.acme.com", "https://acme-git-sso-acmeinc.vercel.app"],
      ttl: "PT168H",
    });
    expect(mixed.status).toBe(400);
    expect(((await mixed.json()) as { code: string }).code).toBe("dep.invalid");
  });

  test("refuses a ttl on a primary-origin deployment", async () => {
    const project = await newProject("deploy-primary-ttl");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };

    // ttl is only meaningful for previews: a primary-origin deployment that
    // carries one is refused, even though an omitted ttl on a preview defaults.
    const withTtl = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: "primary",
      ttl: "PT168H",
    });
    expect(withTtl.status).toBe(400);
    expect(((await withTtl.json()) as { code: string }).code).toBe("dep.invalid");
  });

  test("removes a preview idempotently and stops listing it", async () => {
    const project = await newProject("preview-remove");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const url = "https://acme-git-sso-acmeinc.vercel.app";
    await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [url],
      ttl: "PT168H",
    });

    const removeProjectPreview = () =>
      fetch(`${API}/projects/${project.id}/previews/remove`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ origin: url }),
      });

    expect((await removeProjectPreview()).status).toBe(204);
    const afterFirst = (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
      previews: unknown[];
    };
    expect(afterFirst.previews).toHaveLength(0);

    // Idempotent: removing an already-gone preview still answers 204.
    expect((await removeProjectPreview()).status).toBe(204);
  });

  test("lets a release whose only preview was removed be revoked", async () => {
    const project = await newProject("preview-remove-revoke");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const url = "https://acme-git-sso-acmeinc.vercel.app";
    await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [url],
      ttl: "PT168H",
    });
    await fetch(`${API}/projects/${project.id}/previews/remove`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ origin: url }),
    });

    const revoked = await fetch(`${API}/projects/${project.id}/releases/${release.id}/revoke`, {
      method: "POST",
      headers: { authorization: `Bearer ${project.secret}` },
    });

    expect(revoked.status).toBe(200);
  });

  test("renews a preview's expiry on a re-deploy of unchanged content", async () => {
    const project = await newProject("preview-renew");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const url = "https://acme-git-sso-acmeinc.vercel.app";

    const first = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [url],
      ttl: "PT60M",
    });
    expect(first.status).toBe(201);
    const expiresFirst = (
      (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
        previews: { expires_at: string }[];
      }
    ).previews[0]?.expires_at as string;

    // Re-deploying the same release and variables writes a new deployment
    // (201), the renewal, whose ttl pushes the preview's expiry later.
    const again = await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: [url],
      ttl: "PT168H",
    });
    expect(again.status).toBe(201);
    const expiresAgain = (
      (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
        previews: { expires_at: string }[];
      }
    ).previews[0]?.expires_at as string;
    expect(new Date(expiresAgain).getTime()).toBeGreaterThan(new Date(expiresFirst).getTime());
  });

  test("pages the previews list with limit and next_page_token", async () => {
    const project = await newProject("preview-paging");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const urls = [
      "https://a-acmeinc.vercel.app",
      "https://b-acmeinc.vercel.app",
      "https://c-acmeinc.vercel.app",
    ];
    await createDeployment(project.id, project.secret, {
      release_id: release.id,
      targets: urls,
      ttl: "PT168H",
    });

    const first = (await (
      await fetch(`${API}/projects/${project.id}/previews?limit=2`)
    ).json()) as { previews: { origin: string }[]; next_page_token?: string | null };
    expect(first.previews).toHaveLength(2);
    const token = first.next_page_token;
    expect(typeof token).toBe("string");

    const second = (await (
      await fetch(`${API}/projects/${project.id}/previews?limit=2&page_token=${token}`)
    ).json()) as { previews: { origin: string }[]; next_page_token?: string | null };
    expect(second.previews).toHaveLength(1);
    expect(second.next_page_token ?? null).toBeNull();

    // Every URL appears exactly once across the two pages.
    const seen = [...first.previews, ...second.previews].map((preview) => preview.origin).sort();
    expect(seen).toEqual([...urls].sort());

    // A token the mock never minted is rejected, like the real server.
    const bad = await fetch(`${API}/projects/${project.id}/previews?page_token=not-a-cursor`);
    expect(bad.status).toBe(400);
  });

  test("a preview removal leaves deployment history untouched", async () => {
    const project = await newProject("preview-remove-history");
    await addPreview(project.id, project.secret, "https://*-acmeinc.vercel.app");
    const release = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    const url = "https://acme-git-sso-acmeinc.vercel.app";
    const deployed = (await (
      await createDeployment(project.id, project.secret, {
        release_id: release.id,
        targets: [url],
        ttl: "PT168H",
      })
    ).json()) as { id: string };
    const historyBefore = (await (
      await fetch(`${API}/projects/${project.id}/deployments/${deployed.id}`)
    ).json()) as { deployed_at: string; targets: { origin: string }[] };

    const removed = await fetch(`${API}/projects/${project.id}/previews/remove`, {
      method: "POST",
      headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
      body: JSON.stringify({ origin: url }),
    });
    expect(removed.status).toBe(204);

    // The live preview list no longer admits the URL — its preview is gone.
    const listed = (await (await fetch(`${API}/projects/${project.id}/previews`)).json()) as {
      previews: unknown[];
    };
    expect(listed.previews).toHaveLength(0);
    // Nor does the live deployments view.
    const liveDeployments = (await (
      await fetch(`${API}/projects/${project.id}/deployments?live=true`)
    ).json()) as { deployments: unknown[] };
    expect(liveDeployments.deployments).toHaveLength(0);

    // But the deployment that served it keeps its real timestamps — removal
    // ends the preview, it does not rewrite history.
    const historyAfter = (await (
      await fetch(`${API}/projects/${project.id}/deployments/${deployed.id}`)
    ).json()) as { deployed_at: string; targets: { origin: string }[] };
    expect(historyAfter.deployed_at).toBe(historyBefore.deployed_at);
    expect(historyAfter.targets).toEqual(historyBefore.targets);
  });

  test("refuses to revoke a release an origin still serves, then allows it", async () => {
    const project = await newProject("release-revoke");
    await addPrimary(project.id, project.secret, "https://app.acme.com");
    const served = (await (await createRelease(project.id, project.secret, rel1)).json()) as {
      id: string;
    };
    await createDeployment(project.id, project.secret, {
      release_id: served.id,
      targets: "primary",
    });

    const inUse = await fetch(`${API}/projects/${project.id}/releases/${served.id}/revoke`, {
      method: "POST",
      headers: { authorization: `Bearer ${project.secret}` },
    });
    expect(inUse.status).toBe(409);
    expect(((await inUse.json()) as { code: string }).code).toBe("rel.in_use");

    const next = (await (await createRelease(project.id, project.secret, rel2)).json()) as {
      id: string;
    };
    await createDeployment(project.id, project.secret, {
      release_id: next.id,
      targets: "primary",
    });

    const ok = await fetch(`${API}/projects/${project.id}/releases/${served.id}/revoke`, {
      method: "POST",
      headers: { authorization: `Bearer ${project.secret}` },
    });
    expect(ok.status).toBe(200);
    expect(((await ok.json()) as { revoked_at: string }).revoked_at).not.toBeNull();
  });

  describe("a release a primary origin and a preview serve", () => {
    /**
     * A preview URL that {@link PREVIEW_PATTERN} admits.
     */
    const PREVIEW_URL = "https://acme-git-sso-acmeinc.vercel.app";

    /**
     * A project serving one release on its primary origin and on a preview URL.
     *
     * @param name - The project's name.
     * @returns The project, the release, and the deployments that serve it on
     * the primary origin and on the preview.
     */
    async function aReleaseServedTwice(name: string) {
      const project = await newProject(name);
      await addPrimary(project.id, project.secret, PRIMARY_URL);
      await addPreview(project.id, project.secret, PREVIEW_PATTERN);
      const release = await released(project, rel1);
      const primary = await deployed(project, { release_id: release.id, targets: "primary" });
      const preview = await deployed(project, {
        release_id: release.id,
        targets: [PREVIEW_URL],
        ttl: "PT168H",
      });

      return { project, release, primary, preview };
    }

    /**
     * Puts a second release live on the project's primary origins, as a deploy
     * would.
     *
     * @param project - The project's id and secret.
     * @returns The second release and the deployment that made it live.
     */
    async function aReplacementLive(project: { id: string; secret: string }) {
      const release = await released(project, rel2);
      const deployment = await deployed(project, { release_id: release.id, targets: "primary" });

      return { release, deployment };
    }

    /**
     * Revokes a release as the project's operator.
     *
     * @param project - The project's id and secret.
     * @param releaseId - The release to revoke.
     * @returns The platform's answer.
     */
    function revoke(project: { id: string; secret: string }, releaseId: string): Promise<Response> {
      return fetch(`${API}/projects/${project.id}/releases/${releaseId}/revoke`, {
        method: "POST",
        headers: { authorization: `Bearer ${project.secret}` },
      });
    }

    /**
     * Drops an origin from the project's origins as its operator.
     *
     * @param project - The project's id and secret.
     * @param pattern - The origin to drop.
     * @returns The platform's answer.
     */
    function removeOrigin(
      project: { id: string; secret: string },
      pattern: string,
    ): Promise<Response> {
      return fetch(`${API}/projects/${project.id}/origins/remove`, {
        method: "POST",
        headers: { "content-type": "application/json", authorization: `Bearer ${project.secret}` },
        body: JSON.stringify({ pattern }),
      });
    }

    /**
     * What the live deployments view shows: each deployment with its release and
     * the origins it serves.
     *
     * @param projectId - The project.
     * @param origin - Ask only about this origin, as the API allows.
     * @returns One entry per live deployment: its id, its release and its origins.
     */
    async function liveView(projectId: string, origin?: string) {
      const filter = origin === undefined ? "" : `&origin=${encodeURIComponent(origin)}`;
      const live = (await (
        await fetch(`${API}/projects/${projectId}/deployments?live=true${filter}`)
      ).json()) as {
        deployments: { id: string; release_id: string; targets: { origin: string }[] }[];
      };

      return live.deployments.map((deployment) => {
        return [
          deployment.id,
          deployment.release_id,
          deployment.targets.map((target) => {
            return target.origin;
          }),
        ];
      });
    }

    /**
     * A project whose primary origin was dropped while its newest primary
     * deployment still names it, and whose live preview then reused that URL.
     *
     * @param name - The project's name.
     * @returns The project, its release, the URL and the deployments naming it.
     */
    async function aPrimaryUrlReusedByAPreview(name: string) {
      const project = await newProject(name);
      const reused = "https://app-acmeinc.vercel.app";
      await addPrimary(project.id, project.secret, reused);
      await addPreview(project.id, project.secret, PREVIEW_PATTERN);
      const release = await released(project, rel1);
      const primary = await deployed(project, { release_id: release.id, targets: "primary" });
      await removeOrigin(project, reused);
      const preview = await deployed(project, {
        release_id: release.id,
        targets: [reused],
        ttl: "PT168H",
      });

      return { project, release, reused, primary, preview };
    }

    /**
     * The status a deployment is read with by its ID.
     *
     * @param projectId - The project.
     * @param deploymentId - The deployment.
     * @returns Its status, `live` or `inactive`.
     */
    async function statusOf(projectId: string, deploymentId: string): Promise<string> {
      const response = await fetch(`${API}/projects/${projectId}/deployments/${deploymentId}`);
      const deployment = (await response.json()) as { status: string };

      return deployment.status;
    }

    /**
     * The status of every deployment the history lists.
     *
     * @param projectId - The project.
     * @returns Each deployment's id and status, newest first.
     */
    async function historyStatuses(projectId: string) {
      const response = await fetch(`${API}/projects/${projectId}/deployments`);
      const history = (await response.json()) as {
        deployments: { id: string; status: string }[];
      };

      return history.deployments.map((deployment) => {
        return [deployment.id, deployment.status];
      });
    }

    describe("revoking it", () => {
      test("names each origin with its kind and the deployment that pins the release there", async () => {
        const { project, release, primary, preview } = await aReleaseServedTwice("revoke-both");

        const refused = await revoke(project, release.id);

        expect(refused.status).toBe(409);
        expect(await refused.json()).toEqual({
          code: "rel.in_use",
          message: "release: still served by an origin",
          details: {
            origins: [
              { origin: PREVIEW_URL, deployment_id: preview.id, kind: "preview" },
              { origin: PRIMARY_URL, deployment_id: primary.id, kind: "primary" },
            ],
          },
        });
      });

      test("lists the origins in byte order, as the server does", async () => {
        const project = await newProject("revoke-byte-order");
        await addPrimary(project.id, project.secret, "https://app.test:3000");
        await addPrimary(project.id, project.secret, "https://app.test.dev");
        const release = await released(project, rel1);
        await deployed(project, { release_id: release.id, targets: "primary" });

        const refused = await revoke(project, release.id);

        const body = (await refused.json()) as { details: { origins: { origin: string }[] } };
        expect(
          body.details.origins.map((entry) => {
            return entry.origin;
          }),
        ).toEqual(["https://app.test.dev", "https://app.test:3000"]);
      });

      test("still names the primary origin once the preview is removed", async () => {
        const { project, release, primary } = await aReleaseServedTwice("revoke-preview-removed");
        await removeLivePreview(project, PREVIEW_URL);

        const refused = await revoke(project, release.id);

        expect(refused.status).toBe(409);
        expect(((await refused.json()) as { details: unknown }).details).toEqual({
          origins: [{ origin: PRIMARY_URL, deployment_id: primary.id, kind: "primary" }],
        });
      });

      test("still names the preview once another release is live on the primary origin", async () => {
        const { project, release, preview } = await aReleaseServedTwice("revoke-primary-replaced");
        await aReplacementLive(project);

        const refused = await revoke(project, release.id);

        expect(refused.status).toBe(409);
        expect(((await refused.json()) as { details: unknown }).details).toEqual({
          origins: [{ origin: PREVIEW_URL, deployment_id: preview.id, kind: "preview" }],
        });
      });

      test("allows the revoke once the preview is removed and another release is live", async () => {
        const { project, release } = await aReleaseServedTwice("revoke-freed");
        await removeLivePreview(project, PREVIEW_URL);
        await aReplacementLive(project);

        const revoked = await revoke(project, release.id);

        expect(revoked.status).toBe(200);
      });

      test("allows the revoke of a release only an older primary deployment named once a newer one names fewer origins", async () => {
        const project = await newProject("revoke-older-primary");
        await addPrimary(project.id, project.secret, PRIMARY_URL);
        await addPrimary(project.id, project.secret, "https://app2.acme.com");
        const older = await released(project, rel1);
        await deployed(project, { release_id: older.id, targets: "primary" });
        await removeOrigin(project, "https://app2.acme.com");
        await aReplacementLive(project);

        const revoked = await revoke(project, older.id);

        expect(revoked.status).toBe(200);
      });

      test("is not held by a preview that has expired", async () => {
        const { project, release } = await aReleaseServedTwice("revoke-preview-expired");
        await aReplacementLive(project);
        vi.useFakeTimers({ toFake: ["Date"] });
        try {
          vi.setSystemTime(Date.now() + 8 * 24 * 3_600_000);

          const revoked = await revoke(project, release.id);

          expect(revoked.status).toBe(200);
        } finally {
          vi.useRealTimers();
        }
      });

      test("still names a primary origin the project stopped listing once the preview that reused its URL ended", async () => {
        const { project, release, reused, primary } =
          await aPrimaryUrlReusedByAPreview("revoke-unlisted-primary");
        await removeLivePreview(project, reused);

        const refused = await revoke(project, release.id);

        expect(refused.status).toBe(409);
        expect(((await refused.json()) as { details: unknown }).details).toEqual({
          origins: [{ origin: reused, deployment_id: primary.id, kind: "primary" }],
        });
      });
    });

    describe("the live deployments view", () => {
      test("shows both deployments in the live view when a preview reused a primary URL the project stopped listing", async () => {
        const { project, release, reused, primary, preview } =
          await aPrimaryUrlReusedByAPreview("revoke-live-reused");

        const live = await liveView(project.id);

        expect(live).toEqual([
          [preview.id, release.id, [reused]],
          [primary.id, release.id, [reused]],
        ]);
      });

      test("shows only the preview for that URL in the live view when asked about the origin", async () => {
        const { project, release, reused, preview } =
          await aPrimaryUrlReusedByAPreview("revoke-live-origin");

        const live = await liveView(project.id, reused);

        expect(live).toEqual([[preview.id, release.id, [reused]]]);
      });

      test("shows nothing for that URL in the live view when asked about the origin once the preview ended", async () => {
        const { project, reused } = await aPrimaryUrlReusedByAPreview("revoke-live-origin-ended");
        await removeLivePreview(project, reused);

        const live = await liveView(project.id, reused);

        expect(live).toEqual([]);
      });

      test("reports every origin a deployment serves in the live view when asked about one of them", async () => {
        const project = await newProject("revoke-live-all-origins");
        await addPrimary(project.id, project.secret, PRIMARY_URL);
        await addPrimary(project.id, project.secret, "https://app2.acme.com");
        const release = await released(project, rel1);
        const deployment = await deployed(project, { release_id: release.id, targets: "primary" });

        const live = await liveView(project.id, PRIMARY_URL);

        expect(live).toEqual([[deployment.id, release.id, [PRIMARY_URL, "https://app2.acme.com"]]]);
      });

      test("shows the primary deployment for a listed primary origin in the live view when asked about the origin", async () => {
        const { project, release, primary } = await aReleaseServedTwice("revoke-live-listed");

        const live = await liveView(project.id, PRIMARY_URL);

        expect(live).toEqual([[primary.id, release.id, [PRIMARY_URL]]]);
      });

      test("shows the primary deployment and the preview that serve the release in the live view", async () => {
        const { project, release, primary, preview } =
          await aReleaseServedTwice("revoke-live-view");

        const live = await liveView(project.id);

        expect(live).toEqual([
          [preview.id, release.id, [PREVIEW_URL]],
          [primary.id, release.id, [PRIMARY_URL]],
        ]);
      });

      test("stops showing a primary deployment another release replaced in the live view", async () => {
        const { project, release, preview } = await aReleaseServedTwice("revoke-live-replaced");
        const replacement = await aReplacementLive(project);

        const live = await liveView(project.id);

        expect(live).toEqual([
          [replacement.deployment.id, replacement.release.id, [PRIMARY_URL]],
          [preview.id, release.id, [PREVIEW_URL]],
        ]);
      });
    });

    describe("the deployments of one release", () => {
      /**
       * The ids of the deployments a list narrowed to one release answers.
       *
       * @param projectId - The project.
       * @param releaseId - The release to narrow the list to.
       * @param live - List the live view instead of the history.
       * @returns The deployment ids, newest first.
       */
      async function ofRelease(projectId: string, releaseId: string, live = false) {
        const view = live ? "&live=true" : "";
        const response = await fetch(
          `${API}/projects/${projectId}/deployments?release_id=${releaseId}${view}`,
        );
        const listed = (await response.json()) as { deployments: { id: string }[] };

        return listed.deployments.map((deployment) => {
          return deployment.id;
        });
      }

      test("lists every deployment of the release in the history, superseded ones included", async () => {
        const { project, release, primary, preview } = await aReleaseServedTwice("release-history");
        const replacement = await aReplacementLive(project);

        expect(await ofRelease(project.id, release.id)).toEqual([preview.id, primary.id]);
        expect(await ofRelease(project.id, replacement.release.id)).toEqual([
          replacement.deployment.id,
        ]);
      });

      test("lists only the live deployments that serve the release in the live view", async () => {
        const { project, release, preview } = await aReleaseServedTwice("release-live");
        await aReplacementLive(project);

        expect(await ofRelease(project.id, release.id, true)).toEqual([preview.id]);
      });
    });

    describe("a deployment's status", () => {
      test("is live for a preview deployment while its preview serves", async () => {
        const { project, preview } = await aReleaseServedTwice("status-preview-live");

        const status = await statusOf(project.id, preview.id);

        expect(status).toBe("live");
      });

      test("turns inactive for a preview deployment once its preview is removed", async () => {
        const { project, preview } = await aReleaseServedTwice("status-preview-removed");
        await removeLivePreview(project, PREVIEW_URL);

        const status = await statusOf(project.id, preview.id);

        expect(status).toBe("inactive");
      });

      test("turns inactive for a preview deployment once its preview has expired", async () => {
        const { project, preview } = await aReleaseServedTwice("status-preview-expired");
        vi.useFakeTimers({ toFake: ["Date"] });
        try {
          vi.setSystemTime(Date.now() + 8 * 24 * 3_600_000);

          const status = await statusOf(project.id, preview.id);

          expect(status).toBe("inactive");
        } finally {
          vi.useRealTimers();
        }
      });

      test("lists a removed preview's deployment inactive beside the live primary one", async () => {
        const { project, primary, preview } = await aReleaseServedTwice("status-history");
        await removeLivePreview(project, PREVIEW_URL);

        const history = await historyStatuses(project.id);

        expect(history).toEqual([
          [preview.id, "inactive"],
          [primary.id, "live"],
        ]);
      });

      test("stays live for the newest primary deployment once the project stops listing its origin", async () => {
        const { project, primary } = await aPrimaryUrlReusedByAPreview("status-unlisted");

        const status = await statusOf(project.id, primary.id);

        expect(status).toBe("live");
      });
    });
  });
});

/**
 * The answers no other test here needs, so the route coverage below can prove
 * every handler's success and error paths were checked against the contract.
 */
describe("api-mock error paths — each refusal a handler names", () => {
  async function newProject(name: string): Promise<{ id: string; secret: string }> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    expect(res.status).toBe(201);
    const body = (await res.json()) as { id: string; project_secret: string };
    return { id: body.id, secret: body.project_secret };
  }

  const send = (method: string, path: string, body?: unknown, headers?: Record<string, string>) =>
    fetch(`${API}${path}`, {
      method,
      headers: { "content-type": "application/json", ...headers },
      ...(body === undefined
        ? {}
        : { body: typeof body === "string" ? body : JSON.stringify(body) }),
    });

  async function expectRefusal(res: Response, status: number, code: string): Promise<void> {
    expect({ status: res.status, code: ((await res.json()) as { code: string }).code }).toEqual({
      status,
      code,
    });
  }

  const UNKNOWN_PROJECT = "proj_does_not_exist";

  test("a body that is not JSON is req.invalid", async () => {
    const { id } = await newProject("error-paths-json");
    for (const path of [
      "/projects",
      `/projects/${id}/origins`,
      `/projects/${id}/origins/remove`,
      `/projects/${id}/previews/remove`,
      `/projects/${id}/releases`,
      `/projects/${id}/policies`,
    ]) {
      await expectRefusal(await send("POST", path, "{not json"), 400, "req.invalid");
    }
    await expectRefusal(
      await send("PATCH", `/projects/${id}/variables`, "{not json"),
      400,
      "req.invalid",
    );
  });

  test("an origin of a project the mock does not hold is origin.not_found", async () => {
    const pattern = { pattern: "https://app.acme.com", kind: "primary" };
    await expectRefusal(
      await send("POST", `/projects/${UNKNOWN_PROJECT}/origins`, pattern),
      404,
      "origin.not_found",
    );
    await expectRefusal(
      await send("POST", `/projects/${UNKNOWN_PROJECT}/origins/remove`, {
        pattern: pattern.pattern,
      }),
      404,
      "origin.not_found",
    );
  });

  test("a release of a project the mock does not hold is rel.project_not_found", async () => {
    await expectRefusal(
      await send("POST", `/projects/${UNKNOWN_PROJECT}/releases`, {
        pointers: [{ kind: "schema", revision_id: "sch_a" }],
      }),
      404,
      "rel.project_not_found",
    );
    await expectRefusal(
      await send("POST", `/projects/${UNKNOWN_PROJECT}/releases/build`, {
        bundle: { schemas: [] },
      }),
      404,
      "rel.project_not_found",
    );
  });

  test("a release pins revisions, and a resource's own id is rel.revision_not_found", async () => {
    const { id } = await newProject("error-paths-release-pins");
    await publishedRevision(id, "pinned");
    const schemas = (await (
      await send("GET", `/projects/${id}/schemas?object_type=pinned`)
    ).json()) as {
      schemas: { id: string }[];
    };
    const flows = (await (await send("GET", `/projects/${id}/flow_definitions`)).json()) as {
      flow_definitions: { id: string; revision_id: string }[];
    };
    const flow = flows.flow_definitions[0];
    for (const pointer of [
      { kind: "schema", revision_id: schemas.schemas[0]?.id },
      { kind: "flow_definition", revision_id: flow?.id },
    ]) {
      await expectRefusal(
        await send("POST", `/projects/${id}/releases`, { pointers: [pointer] }),
        400,
        "rel.revision_not_found",
      );
    }
    const accepted = await send("POST", `/projects/${id}/releases`, {
      pointers: [{ kind: "flow_definition", revision_id: flow?.revision_id }],
    });
    expect(accepted.status).toBe(201);
  });

  test("a release reads back by id, and an unknown one is rel.not_found", async () => {
    const { id } = await newProject("error-paths-release");
    const created = await send("POST", `/projects/${id}/releases`, {
      pointers: [{ kind: "schema", revision_id: await publishedRevision(id, "pinned") }],
    });
    const release = (await created.json()) as { id: string };
    expect((await send("GET", `/projects/${id}/releases/${release.id}`)).status).toBe(200);
    await expectRefusal(
      await send("GET", `/projects/${id}/releases/rel_missing`),
      404,
      "rel.not_found",
    );
    await expectRefusal(
      await send("POST", `/projects/${id}/releases/rel_missing/revoke`),
      404,
      "rel.not_found",
    );
  });

  test("a deployment names a project, release and targets the mock holds", async () => {
    const { id } = await newProject("error-paths-deploy");
    await send("POST", `/projects/${id}/origins`, {
      pattern: "https://app.acme.com",
      kind: "primary",
    });
    await send("POST", `/projects/${id}/origins`, {
      pattern: "https://*.preview.acme.com",
      kind: "preview",
    });
    const release = async (objectType: string) =>
      (
        (await (
          await send("POST", `/projects/${id}/releases`, {
            pointers: [{ kind: "schema", revision_id: await publishedRevision(id, objectType) }],
          })
        ).json()) as { id: string }
      ).id;
    const first = await release("first");
    const second = await release("second");

    await expectRefusal(
      await send("POST", `/projects/${UNKNOWN_PROJECT}/deployments`, {
        release_id: first,
        targets: "primary",
      }),
      404,
      "env.project_not_found",
    );
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments`, {
        release_id: "rel_missing",
        targets: "primary",
      }),
      404,
      "rel.not_found",
    );
    const preview = "https://one.preview.acme.com";
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments`, {
        release_id: first,
        targets: [preview, preview],
      }),
      400,
      "req.invalid",
    );

    const deployFirst = await send("POST", `/projects/${id}/deployments`, {
      release_id: first,
      targets: "primary",
    });
    const firstDeployment = (await deployFirst.json()) as { id: string };
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments`, {
        release_id: second,
        targets: "primary",
        expected_deployment_id: "dep_not_the_newest",
      }),
      409,
      "dep.conflict",
    );
    expect(
      (
        await send("POST", `/projects/${id}/deployments`, {
          release_id: second,
          targets: "primary",
        })
      ).status,
    ).toBe(201);
    const previewDeployment = (await (
      await send("POST", `/projects/${id}/deployments`, {
        release_id: second,
        targets: [preview],
      })
    ).json()) as { id: string };

    // The first release is served nowhere now, so it can be revoked: neither
    // a deploy nor a rollback may serve it again.
    expect((await send("POST", `/projects/${id}/releases/${first}/revoke`)).status).toBe(200);
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments`, {
        release_id: first,
        targets: "primary",
      }),
      409,
      "rel.revoked",
    );
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments/${firstDeployment.id}/rollback`, {}),
      409,
      "rel.revoked",
    );
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments/${previewDeployment.id}/rollback`, {}),
      400,
      "dep.invalid",
    );
    await expectRefusal(
      await send("POST", `/projects/${id}/deployments/dep_missing/rollback`, {}),
      404,
      "dep.not_found",
    );
    await expectRefusal(
      await send(
        "POST",
        `/projects/${UNKNOWN_PROJECT}/deployments/${firstDeployment.id}/rollback`,
        {},
      ),
      404,
      "env.project_not_found",
    );
    await expectRefusal(
      await send("GET", `/projects/${id}/deployments/dep_missing`),
      404,
      "dep.not_found",
    );
    await expectRefusal(
      await send("GET", `/projects/${id}/deployments?page_token=not-a-cursor`),
      400,
      "req.invalid",
    );
  });

  test("a claim needs the project secret, and an unknown challenge is claim_challenge.not_found", async () => {
    const { id, secret } = await newProject("error-paths-claim");
    await expectRefusal(await send("POST", `/projects/${id}/claim/init`), 401, "auth.unauthorized");
    const init = await send("POST", `/projects/${id}/claim/init`, undefined, {
      authorization: `Bearer ${secret}`,
    });
    const { challenge_id } = (await init.json()) as { challenge_id: string };
    expect(
      (await send("GET", `/projects/${id}/claim/window?challenge_id=${challenge_id}`)).status,
    ).toBe(200);
    await expectRefusal(
      await send("GET", `/projects/${id}/claim/window?challenge_id=ch_missing`),
      404,
      "claim_challenge.not_found",
    );
    await expectRefusal(
      await send("GET", `/projects/${id}/claim/status?challenge_id=ch_missing`, undefined, {
        authorization: `Bearer ${secret}`,
      }),
      404,
      "claim_challenge.not_found",
    );
  });

  test("POST /users/query answers the project secret's users, and refuses without it", async () => {
    const { id, secret } = await newProject("error-paths-users");
    const ok = await send(
      "POST",
      `/projects/${id}/users/query`,
      {},
      {
        authorization: `Bearer ${secret}`,
      },
    );
    expect(ok.status).toBe(200);
    await expectRefusal(
      await send("POST", `/projects/${id}/users/query`, {}),
      401,
      "auth.unauthorized",
    );
  });

  test("an unknown flow definition is flowdef.not_found", async () => {
    await expectRefusal(
      await send("GET", "/projects/proj_error_paths/flow_definitions/flowdef_missing"),
      404,
      "flowdef.not_found",
    );
  });

  test("a policy publishes, reads back by id and revision, and refuses what it does not hold", async () => {
    const { id } = await newProject("error-paths-policy");
    const name = "password";
    await expectRefusal(
      await send("POST", `/projects/${id}/policies`, {
        policy: name,
        config: { min_length: 20, max_length: 10 },
      }),
      400,
      "pol.invalid",
    );
    const published = await send("POST", `/projects/${id}/policies`, {
      policy: name,
      config: { min_length: 12 },
    });
    expect(published.status).toBe(201);
    const policy = (await published.json()) as { id: string; revision_id: string };
    for (const path of [
      `/projects/${id}/policies/${policy.id}`,
      `/projects/${id}/policies/${policy.id}/revisions`,
      `/projects/${id}/policies/revisions/${policy.revision_id}`,
    ]) {
      expect((await send("GET", path)).status, path).toBe(200);
      const missing = path
        .replace(policy.id, "pol_missing")
        .replace(policy.revision_id, "polrev_missing");
      await expectRefusal(await send("GET", missing), 404, "pol.not_found");
    }
    for (const body of [
      { policy: "authentication", config: { mfa_enforced: true } },
      {
        policy: "factor_enrollment",
        config: { first_enrollment: "none", factor_enrollment_link_seconds: 86400 },
      },
    ]) {
      const accepted = await send("POST", `/projects/${id}/policies`, body);
      expect(accepted.status, body.policy).toBe(201);
    }
  });

  test("deleting a variable the project does not hold is var.not_found", async () => {
    const { id } = await newProject("error-paths-variables");
    await expectRefusal(
      await send("DELETE", `/projects/${id}/variables/MISSING`),
      404,
      "var.not_found",
    );
  });

  describe("the login flow", () => {
    const start = async (purpose: "login" | "register") => {
      const res = await send("POST", "/projects/proj_error_paths/flows", { purpose });
      expect(res.status).toBe(201);
      return (await res.json()) as { id: string; session_token: string };
    };

    test("starts, reads back and advances a sign-in", async () => {
      const flow = await start("login");
      expect((await send("GET", `/projects/proj_error_paths/flows/${flow.id}`)).status).toBe(200);
      const next = await send("POST", `/projects/proj_error_paths/flows/${flow.id}/submit`, {
        session_token: flow.session_token,
        action: "submit",
        fields: { email: "error-paths@example.com" },
      });
      expect(next.status).toBe(200);
    });

    test("refuses an sso submission without return_target, and any submit on sso-redirect", async () => {
      const flow = await start("login");
      const sso = {
        session_token: flow.session_token,
        action: "sso",
        fields: {},
        sso_provider_id: "google",
      };
      await expectRefusal(
        await send("POST", `/projects/proj_error_paths/flows/${flow.id}/submit`, sso),
        400,
        "req.invalid",
      );
      const redirect = await send("POST", `/projects/proj_error_paths/flows/${flow.id}/submit`, {
        ...sso,
        return_target: `${BASE}/login`,
      });
      expect(redirect.status).toBe(200);
      await expectRefusal(
        await send("POST", `/projects/proj_error_paths/flows/${flow.id}/submit`, {
          action: "submit",
          fields: {},
        }),
        400,
        "flow.invalid_action",
      );
    });

    test.each([
      ["a path", "/dashboard"],
      ["an absolute URL on the request origin", `${BASE}/dashboard?tab=1`],
    ])("starts a flow whose redirect_uri is %s", async (_title, redirectUri) => {
      const res = await send(
        "POST",
        "/projects/proj_error_paths/flows",
        { purpose: "login", redirect_uri: redirectUri },
        { origin: BASE },
      );
      expect(res.status).toBe(201);
    });

    test.each([
      ["on another site", { redirect_uri: "https://evil.example/login" }, { origin: BASE }],
      ["naming another host with //", { redirect_uri: "//evil.example/login" }, { origin: BASE }],
      ["without a request origin", { redirect_uri: `${BASE}/dashboard` }, {}],
      [
        "whose host leaves out the origin's explicit default port",
        { redirect_uri: "https://app.test/dashboard" },
        { origin: "https://app.test:443" },
      ],
      [
        "sent with auth_request_id",
        { redirect_uri: `${BASE}/dashboard`, auth_request_id: "authreq_1" },
        { origin: BASE },
      ],
    ])("refuses a redirect_uri %s", async (_title, fields, headers) => {
      await expectRefusal(
        await send(
          "POST",
          "/projects/proj_error_paths/flows",
          { purpose: "login", ...fields },
          headers,
        ),
        400,
        "req.invalid",
      );
    });

    test("refuses a sign-up without its proof of work", async () => {
      const flow = await start("register");
      const password = (await (
        await send("POST", `/projects/proj_error_paths/flows/${flow.id}/submit`, {
          session_token: flow.session_token,
          action: "submit",
          fields: { email: "error-paths-signup@example.com", given_name: "E", family_name: "P" },
        })
      ).json()) as { id: string; session_token: string; step: { name: string } };
      expect(password.step.name).toBe("register-password");
      await expectRefusal(
        await send("POST", `/projects/proj_error_paths/flows/${password.id}/submit`, {
          session_token: password.session_token,
          action: "submit",
          fields: { [PASSWORD_FIELD]: "hunter2-hunter2" },
        }),
        403,
        "flow.proof_invalid",
      );
    });
  });

  /**
   * The session handlers the Express routes shadow on the server, as the
   * component, SDK and CLI tests reach them with `setupServer(...)`.
   */
  describe("in process", () => {
    const mock = setupMockHandlers();
    const inProcess = setupServer(...mock.handlers);
    beforeAll(() => inProcess.listen({ onUnhandledRequest: "error" }));
    afterAll(() => inProcess.close());

    const call = (method: string, path: string, body?: unknown) =>
      fetch(`${IN_PROCESS_ORIGIN}${API_PREFIX}${path}`, {
        method,
        headers: { "content-type": "application/json" },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      });

    test("exchanges a handoff token, and answers 503 when told to fail", async () => {
      expect(
        (
          await call("POST", "/projects/proj_in_process/sessions/exchange", {
            handoff_token: "t",
          })
        ).status,
      ).toBe(200);
      mock.failNextExchange();
      await expectRefusal(
        await call("POST", "/projects/proj_in_process/sessions/exchange", { handoff_token: "t" }),
        503,
        "unavailable",
      );
    });

    // submitFlowStep's 400 is either shape: this is the step with its error,
    // the server-transport tests above send the error envelope.
    test("refuses a submit as the same step with an error when told to", async () => {
      const start = await call("POST", "/projects/proj_in_process/flows", {
        purpose: "login",
      });
      const flow = (await start.json()) as { id: string; session_token: string };
      mock.rejectNextSubmit("error.invalid_credentials");
      const res = await call("POST", `/projects/proj_in_process/flows/${flow.id}/submit`, {
        session_token: flow.session_token,
        action: "submit",
        fields: { email: "in-process@example.com" },
      });
      expect(res.status).toBe(400);
      expect(((await res.json()) as { step: { error: string } }).step.error).toBe(
        "error.invalid_credentials",
      );
    });

    test("answers an authorization request through the consent step, and refuses a handle nobody opened", async () => {
      mock.openAuthRequest({
        id: "authreq_in_process",
        client: { client_id: "client_reports", name: "Acme Reports" },
        redirect_uri: "https://reports.acme.example/callback",
        state: "state-1",
        resource: "https://zitadel.example/api/v1/mcp",
        scopes: ["user.read"],
      });
      const start = await call("POST", "/projects/proj_in_process/flows", {
        purpose: "login",
        auth_request_id: "authreq_in_process",
      });
      expect(start.status).toBe(201);
      let flow = (await start.json()) as {
        id: string;
        session_token: string;
        redirect_uri?: string;
        step: { name: string };
      };
      for (const fields of [
        { email: "in-process@example.com" },
        { [PASSWORD_FIELD]: "hunter2-hunter2" },
      ]) {
        const res = await call("POST", `/projects/proj_in_process/flows/${flow.id}/submit`, {
          session_token: flow.session_token,
          action: "submit",
          fields,
        });
        expect(res.status).toBe(200);
        flow = (await res.json()) as typeof flow;
      }
      expect(flow.step.name).toBe("consent");
      expect((await call("GET", `/projects/proj_in_process/flows/${flow.id}`)).status).toBe(200);

      // An allow that grants what the request did not ask for is refused,
      // and the step stays.
      await expectRefusal(
        await call("POST", `/projects/proj_in_process/flows/${flow.id}/submit`, {
          session_token: flow.session_token,
          action: "accept",
          fields: { scopes: ["user.read", "user.delete"] },
        }),
        400,
        "flow.consent_scopes_invalid",
      );

      // An allow must name what it grants when the request asks for an API
      // scope.
      await expectRefusal(
        await call("POST", `/projects/proj_in_process/flows/${flow.id}/submit`, {
          session_token: flow.session_token,
          action: "accept",
          fields: {},
        }),
        400,
        "flow.consent_scopes_invalid",
      );

      const answered = await call("POST", `/projects/proj_in_process/flows/${flow.id}/submit`, {
        session_token: flow.session_token,
        action: "accept",
        fields: { scopes: ["user.read"] },
      });
      expect(answered.status).toBe(200);
      flow = (await answered.json()) as typeof flow;
      expect(flow.step.name).toBe("done");
      expect(flow.redirect_uri).toContain("https://reports.acme.example/callback?code=");

      await expectRefusal(
        await call("POST", "/projects/proj_in_process/flows", {
          purpose: "login",

          auth_request_id: "authreq_of_nobody",
        }),
        400,
        "flow.auth_request_invalid",
      );

      await expectRefusal(
        await call("POST", "/projects/proj_in_process/flows", { purpose: "enroll" }),
        400,
        "req.invalid",
      );
      await expectRefusal(
        await call("POST", "/projects/proj_in_process/flows", { purpose: "reauth" }),
        404,
        "flowdef.not_found",
      );
    });

    test("answers the session reads and sign-out of a signed-out browser with 401", async () => {
      await expectRefusal(
        await call("GET", "/projects/proj_in_process/sessions/me"),
        401,
        "auth.unauthorized",
      );
      await expectRefusal(
        await call("GET", "/projects/proj_in_process/sessions/me/csrf"),
        401,
        "auth.unauthorized",
      );
      await expectRefusal(
        await call("DELETE", "/projects/proj_in_process/sessions/me"),
        401,
        "auth.unauthorized",
      );
    });
  });
});

describe("api-mock invitations", () => {
  async function newProject(name: string): Promise<string> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    return ((await res.json()) as { id: string }).id;
  }

  type Created = { id: string; journey_id: string; link?: string; metadata?: unknown };

  const invite = (projectId: string, body: Record<string, unknown> = {}) =>
    fetch(`${API}/projects/${projectId}/invitations`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        type: "project_member",
        project_member: { role: "viewer" },
        ...body,
      }),
    });

  async function invited(projectId: string, body: Record<string, unknown> = {}): Promise<Created> {
    const res = await invite(projectId, body);
    expect(res.status).toBe(201);
    return (await res.json()) as Created;
  }

  async function code(res: Response): Promise<{ status: number; code: string }> {
    return { status: res.status, code: ((await res.json()) as { code: string }).code };
  }

  test("creates a pending invitation with its one-shot link", async () => {
    const projectId = await newProject("invitations-create");

    const created = await invited(projectId, { metadata: { name: "Ada" } });

    expect(created).toMatchObject({
      id: expect.stringMatching(/^inv_/),
      status: "pending",
      link: expect.stringMatching(/\/invitations\/accept#token=\S+$/),
      metadata: { name: "Ada" },
    });
  });

  test("never returns the link on a read", async () => {
    const projectId = await newProject("invitations-read");
    const created = await invited(projectId);

    const one = (await (
      await fetch(`${API}/projects/${projectId}/invitations/${created.id}`)
    ).json()) as Record<string, unknown>;
    const listed = (await (await fetch(`${API}/projects/${projectId}/invitations`)).json()) as {
      invitations: Record<string, unknown>[];
    };

    expect([one, ...listed.invitations].some((invitation) => "link" in invitation)).toBe(false);
  });

  test("lists newest first, filtered and paged", async () => {
    const projectId = await newProject("invitations-list");
    const first = await invited(projectId);
    const second = await invited(projectId);
    acceptInvitation(first.id);

    const page = (await (
      await fetch(`${API}/projects/${projectId}/invitations?limit=1`)
    ).json()) as { invitations: { id: string }[]; next_page_token?: string | null };
    const pending = (await (
      await fetch(`${API}/projects/${projectId}/invitations?status=pending`)
    ).json()) as { invitations: { id: string }[] };
    const teams = (await (
      await fetch(`${API}/projects/${projectId}/invitations?type=team_member`)
    ).json()) as { invitations: unknown[] };

    expect({
      page: page.invitations.map((invitation) => invitation.id),
      next: page.next_page_token,
      pending: pending.invitations.map((invitation) => invitation.id),
      teams: teams.invitations,
    }).toEqual({ page: [second.id], next: "1", pending: [second.id], teams: [] });
  });

  test("a replace keeps the journey and name and deletes the original", async () => {
    const projectId = await newProject("invitations-replace");
    const original = await invited(projectId, { metadata: { name: "Ada" } });

    const replacement = await invited(projectId, { replaces_invitation_id: original.id });

    expect({
      journey: replacement.journey_id,
      metadata: replacement.metadata,
      original: (await fetch(`${API}/projects/${projectId}/invitations/${original.id}`)).status,
    }).toEqual({ journey: original.journey_id, metadata: { name: "Ada" }, original: 404 });
  });

  test("cancels a pending invitation", async () => {
    const projectId = await newProject("invitations-cancel");
    const created = await invited(projectId);

    const res = await fetch(`${API}/projects/${projectId}/invitations/${created.id}`, {
      method: "DELETE",
    });

    expect(res.status).toBe(204);
  });

  test("cancels an expired invitation", async () => {
    const projectId = await newProject("invitations-cancel-expired");
    const created = await invited(projectId);
    expireInvitation(created.id);

    const res = await fetch(`${API}/projects/${projectId}/invitations/${created.id}`, {
      method: "DELETE",
    });

    expect(res.status).toBe(204);
  });

  test("refuses a team invitation as not implemented", async () => {
    const projectId = await newProject("invitations-team");

    const res = await fetch(`${API}/projects/${projectId}/invitations`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        type: "team_member",
        team_member: { team_id: "team_1", role: "member" },
      }),
    });

    expect(await code(res)).toEqual({ status: 501, code: "not_implemented" });
  });

  test("answers inv.not_found for an invitation the project does not hold", async () => {
    const projectId = await newProject("invitations-missing");

    const res = await fetch(`${API}/projects/${projectId}/invitations/inv_missing`);

    expect(await code(res)).toEqual({ status: 404, code: "inv.not_found" });
  });

  test("refuses to replace or cancel an accepted invitation", async () => {
    const projectId = await newProject("invitations-accepted");
    const created = await invited(projectId);
    acceptInvitation(created.id);

    const replaced = await invite(projectId, { replaces_invitation_id: created.id });
    const cancelled = await fetch(`${API}/projects/${projectId}/invitations/${created.id}`, {
      method: "DELETE",
    });

    expect([await code(replaced), await code(cancelled)]).toEqual([
      { status: 404, code: "inv.not_found" },
      { status: 404, code: "inv.not_found" },
    ]);
  });
});

describe("api-mock teams, users and role assignments", () => {
  type Project = {
    id: string;
    schemaId: string;
    schemaRevisionId: string;
    auth: Record<string, string>;
  };

  /**
   * Create a project with a published user schema.
   *
   * @param name - The project's name, also its schema's object type.
   * @returns The project's id, schema and revision ids and the bearer header its secret makes.
   */
  async function newProject(name: string): Promise<Project> {
    const res = await fetch(`${API}/projects`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name }),
    });
    const body = (await res.json()) as { id: string; project_secret: string };
    const schema = await fetch(`${API}/projects/${body.id}/schemas`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        kind: "user-schema",
        metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
        objectType: name,
        "x-auth-methods": { password: { enabled: true } },
      }),
    });
    const { id: schemaId, revision_id: schemaRevisionId } = (await schema.json()) as {
      id: string;
      revision_id: string;
    };
    return {
      id: body.id,
      schemaId,
      schemaRevisionId,
      auth: { authorization: `Bearer ${body.project_secret}` },
    };
  }

  /**
   * Create a resource on `project` and expect a 201.
   *
   * @param project - The project whose secret authenticates the create.
   * @param path - The create's path and query.
   * @param body - The create's body.
   * @returns The created resource's id.
   */
  async function created(
    project: Project,
    path: string,
    body: Record<string, unknown>,
  ): Promise<string> {
    const res = await fetch(`${API}${path}`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify(body),
    });
    expect(res.status).toBe(201);
    return ((await res.json()) as { id: string }).id;
  }

  test("keeps a deactivated team readable, as deactivated", async () => {
    const project = await newProject("teams-deactivate");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });

    const deactivated = await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });
    const read = (await (
      await fetch(`${API}/projects/${project.id}/teams/${teamId}`, { headers: project.auth })
    ).json()) as { status: string };

    expect({ deactivated: deactivated.status, status: read.status }).toEqual({
      deactivated: 204,
      status: "deactivated",
    });
  });

  test("removes a deleted user", async () => {
    const project = await newProject("users-delete");
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    const read = await fetch(`${API}/projects/${project.id}/users/${userId}`, {
      headers: project.auth,
    });

    const deleted = await fetch(`${API}/projects/${project.id}/users/${userId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect({
      read: read.status,
      deleted: deleted.status,
      after: (
        await fetch(`${API}/projects/${project.id}/users/${userId}`, { headers: project.auth })
      ).status,
    }).toEqual({ read: 200, deleted: 204, after: 404 });
  });

  test("lists the users the project created", async () => {
    const project = await newProject("users-query");
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const res = await fetch(`${API}/projects/${project.id}/users/query`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({}),
    });

    expect(
      ((await res.json()) as { users: { id: string }[] }).users.map((user) => user.id),
    ).toEqual([userId]);
  });

  test("refuses another project's secret on a team and a user, as the server does", async () => {
    const owner = await newProject("scoped-owner");
    const other = await newProject("scoped-other");
    const teamId = await created(owner, `/projects/${owner.id}/teams`, { name: "Support" });
    const userId = await created(owner, `/projects/${owner.id}/users`, {
      schema: owner.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const answers = await Promise.all([
      fetch(`${API}/projects/${owner.id}/teams/${teamId}`, { headers: other.auth }),
      fetch(`${API}/projects/${owner.id}/users/${userId}`, { headers: other.auth }),
    ]);

    expect(answers.map((answer) => answer.status)).toEqual([403, 403]);
  });

  test("leaves another project's team and user as they were on a delete", async () => {
    const owner = await newProject("idempotent-owner");
    const other = await newProject("idempotent-other");
    const teamId = await created(owner, `/projects/${owner.id}/teams`, { name: "Support" });
    const userId = await created(owner, `/projects/${owner.id}/users`, {
      schema: owner.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const deletes = await Promise.all([
      fetch(`${API}/projects/${owner.id}/teams/${teamId}`, {
        method: "DELETE",
        headers: other.auth,
      }),
      fetch(`${API}/projects/${owner.id}/users/${userId}`, {
        method: "DELETE",
        headers: other.auth,
      }),
    ]);
    const team = (await (
      await fetch(`${API}/projects/${owner.id}/teams/${teamId}`, { headers: owner.auth })
    ).json()) as { status: string };
    const user = await fetch(`${API}/projects/${owner.id}/users/${userId}`, {
      headers: owner.auth,
    });

    expect({
      deletes: deletes.map((answer) => answer.status),
      team: team.status,
      user: user.status,
    }).toEqual({ deletes: [204, 204], team: "active", user: 200 });
  });

  test("refuses a second active team with the same name", async () => {
    const project = await newProject("teams-duplicate");
    await created(project, `/projects/${project.id}/teams`, { name: "Support" });

    const res = await fetch(`${API}/projects/${project.id}/teams`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ name: "support" }),
    });

    expect(res.status).toBe(409);
  });

  test("refuses a user with an invalid body", async () => {
    const project = await newProject("users-invalid");

    const res = await fetch(`${API}/projects/${project.id}/users`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({}),
    });

    expect(res.status).toBe(400);
  });

  test("keeps a deactivated team's name taken", async () => {
    const project = await newProject("teams-deactivated-name");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    const res = await fetch(`${API}/projects/${project.id}/teams`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ name: "Support" }),
    });

    expect(res.status).toBe(409);
  });

  test("refuses a second user with the same email", async () => {
    const project = await newProject("users-duplicate");
    await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const res = await fetch(`${API}/projects/${project.id}/users`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({
        schema: project.schemaRevisionId,
        attributes: { email: "ADA@example.com" },
      }),
    });

    expect(res.status).toBe(409);
  });

  test("refuses a user on a schema the project does not hold", async () => {
    const project = await newProject("users-unknown-schema");

    const res = await fetch(`${API}/projects/${project.id}/users`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ schema: "sch_missing", attributes: { email: "ada@example.com" } }),
    });

    expect(res.status).toBe(400);
    expect(await res.json()).toMatchObject({
      code: "user.invalid",
      details: { details: { schema: "sch_missing" } },
    });
  });

  test("creates a user on a schema's revision, and refuses the schema's own id", async () => {
    const project = await newProject("users-schema-id");
    const create = (schema: string) =>
      fetch(`${API}/projects/${project.id}/users`, {
        method: "POST",
        headers: { "content-type": "application/json", ...project.auth },
        body: JSON.stringify({ schema, attributes: { email: "ada@example.com" } }),
      });

    const refused = await create(project.schemaId);

    expect(refused.status).toBe(400);
    expect(await refused.json()).toMatchObject({ code: "user.invalid" });
    expect((await create(project.schemaRevisionId)).status).toBe(201);
  });

  test("says which revisions of a schema are in use", async () => {
    const project = await newProject("users-schema-in-use");
    await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    const newest = await publishedRevision(project.id, "users-schema-in-use");
    const inUse = async (query: string) => {
      const res = await fetch(
        `${API}/projects/${project.id}/schemas/${project.schemaId}/revisions${query}`,
        { headers: project.auth },
      );
      const body = (await res.json()) as {
        revisions: { revision_id: string; metadata: { in_use?: boolean } }[];
      };
      return body.revisions.map((entry) => [entry.revision_id, entry.metadata.in_use]);
    };

    expect(await inUse("?expand=in_use")).toEqual([
      [newest, false],
      [project.schemaRevisionId, true],
    ]);
    expect(await inUse("")).toEqual([
      [newest, undefined],
      [project.schemaRevisionId, undefined],
    ]);
  });

  test("keeps the id of a project's first schema as its oldest revision's", async () => {
    const project = await newProject("schemas-carried");
    const base = `${API}/projects/${project.id}/schemas`;
    const { schemas } = (await (await fetch(`${base}?object_type=human-user`)).json()) as {
      schemas: { id: string; revision_id: string }[];
    };
    const carried = schemas[0]?.id as string;
    expect(schemas[0]?.revision_id).toBe(carried);

    const newest = await publishedRevision(project.id, "human-user");

    const revisionAt = async (path: string) =>
      ((await (await fetch(`${base}/${path}`)).json()) as { revision_id: string }).revision_id;
    expect(await revisionAt(carried)).toBe(newest);
    expect(await revisionAt(`revisions/${carried}`)).toBe(carried);
  });

  test.each(["teams", "users", "role_assignments"])(
    "refuses a %s create without the project's secret",
    async (path) => {
      const project = await newProject(`unauthenticated-${path}`);

      const prefix = path === "role_assignments" ? "/platform" : "";
      const res = await fetch(`${API}${prefix}/projects/${project.id}/${path}`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ name: "Support" }),
      });

      expect(res.status).toBe(401);
    },
  );

  test.each([
    // Another project's secret on the path is refused before anything is
    // looked up, as the server does.
    ["teams", "/projects/proj_missing/teams", 403],
    ["users", "/projects/proj_missing/users", 403],
    ["role_assignments", "/projects/proj_missing/role_assignments", 403],
  ])("refuses a %s create for a project that does not exist", async (name, path, status) => {
    const project = await newProject(`missing-${name}`);

    const res = await fetch(`${API}${path}`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ name: "Support" }),
    });

    expect(res.status).toBe(status);
  });

  test("refuses a user list without a project secret", async () => {
    const res = await fetch(`${API}/projects/proj_test/users/query`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({}),
    });

    expect(res.status).toBe(401);
  });

  test("pages the user list", async () => {
    const project = await newProject("users-paging");
    const first = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    const second = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "bob@example.com" },
    });
    const page = async (token: string | null) => {
      const res = await listed<{ users: { id: string }[]; next_page_token: string | null }>(
        project,
        `/projects/${project.id}/users/query`,
        { limit: 1, page_token: token },
      );
      return res.body;
    };

    const one = await page(null);
    const two = await page(one.next_page_token);

    expect(
      [...one.users, ...two.users]
        .map((user) => {
          return user.id;
        })
        .sort(),
    ).toEqual([first, second].sort());
  });

  test("assigns a role to a user named by an identifier, answering 202", async () => {
    const project = await newProject("role-assignments-identifier");
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const res = await fetch(`${API}/projects/${project.id}/role_assignments`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ role: "viewer", user: { identifier: "ADA@example.com" } }),
    });
    const listed = (await (
      await fetch(`${API}/projects/${project.id}/role_assignments/query`, {
        method: "POST",
        headers: { "content-type": "application/json", ...project.auth },
        body: JSON.stringify({}),
      })
    ).json()) as { role_assignments: { user?: { user_id: string } }[] };

    expect({
      status: res.status,
      users: listed.role_assignments.map((assignment) => assignment.user),
    }).toEqual({
      status: 202,
      users: [{ user_id: userId }],
    });
  });

  test("answers 404 for a role assignment on another project's team", async () => {
    const owner = await newProject("role-assignments-owner");
    const other = await newProject("role-assignments-other");
    const teamId = await created(owner, `/projects/${owner.id}/teams`, { name: "Support" });

    const res = await fetch(`${API}/projects/${other.id}/role_assignments`, {
      method: "POST",
      headers: { "content-type": "application/json", ...other.auth },
      body: JSON.stringify({ role: "viewer", team: { team_id: teamId } }),
    });

    expect(res.status).toBe(404);
  });

  test("refuses a role assignment the principal already holds", async () => {
    const project = await newProject("role-assignments-duplicate");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: teamId },
    });

    const res = await fetch(`${API}/projects/${project.id}/role_assignments`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ role: "viewer", team: { team_id: teamId } }),
    });

    expect(res.status).toBe(409);
  });

  test("answers 404 for a role assignment delete it does not hold", async () => {
    const project = await newProject("role-assignments-unknown");

    const res = await fetch(`${API}/projects/${project.id}/role_assignments/asgn_missing`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect(res.status).toBe(404);
  });

  test("revokes a deleted user's role assignments", async () => {
    const project = await newProject("role-assignments-user-deleted");
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      user: { user_id: userId },
    });

    await fetch(`${API}/projects/${project.id}/users/${userId}`, {
      method: "DELETE",
      headers: project.auth,
    });
    const listed = (await (
      await fetch(`${API}/projects/${project.id}/role_assignments/query`, {
        method: "POST",
        headers: { "content-type": "application/json", ...project.auth },
        body: JSON.stringify({}),
      })
    ).json()) as { role_assignments: unknown[] };

    expect(listed.role_assignments).toEqual([]);
  });

  test("lists a team's role assignment until it is deleted", async () => {
    const project = await newProject("role-assignments-delete");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const assignmentId = await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: teamId },
    });
    const query = async () => {
      const res = await listed<{ role_assignments: { id: string }[] }>(
        project,
        `/projects/${project.id}/role_assignments/query`,
        {},
      );
      return res.body.role_assignments.map((assignment) => {
        return assignment.id;
      });
    };
    const before = await query();

    const deleted = await fetch(`${API}/projects/${project.id}/role_assignments/${assignmentId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect({ before, deleted: deleted.status, after: await query() }).toEqual({
      before: [assignmentId],
      deleted: 204,
      after: [],
    });
  });

  /**
   * Query a list on `project`.
   *
   * @param project - The project whose secret authenticates the query.
   * @param path - The query's path and query string.
   * @param body - The query's body.
   * @returns The status and the parsed body.
   */
  async function listed<T>(
    project: Project,
    path: string,
    body: Record<string, unknown>,
  ): Promise<{ status: number; body: T }> {
    const res = await fetch(`${API}${path}`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify(body),
    });
    return { status: res.status, body: (await res.json()) as T };
  }

  /**
   * Create a project holding ada@example.com and then bob@example.com.
   *
   * @param name - The project's name.
   * @returns The project and both users' ids.
   */
  async function twoUsers(name: string): Promise<{ project: Project; ada: string; bob: string }> {
    const project = await newProject(name);
    const ada = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    const bob = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "bob@example.com" },
    });
    return { project, ada, bob };
  }

  test("filters the user list by identifier", async () => {
    const { project, bob } = await twoUsers("users-filter-identifier");

    const res = await listed<{ users: { id: string }[] }>(
      project,
      `/projects/${project.id}/users/query`,
      {
        filter: [{ field: "identifier", operation: "starts_with", value: "BO" }],
      },
    );

    expect(res.body.users.map((user) => user.id)).toEqual([bob]);
  });

  test("sorts the user list by the field asked for", async () => {
    const { project, ada, bob } = await twoUsers("users-sort");

    const res = await listed<{ users: { id: string }[] }>(
      project,
      `/projects/${project.id}/users/query`,
      {
        sorting: { field: "id", direction: "asc" },
      },
    );

    expect(res.body.users.map((user) => user.id)).toEqual([ada, bob].sort());
  });

  test("refuses an identifier filter combined with sorting", async () => {
    const { project } = await twoUsers("users-identifier-sorted");

    const res = await listed<unknown>(project, `/projects/${project.id}/users/query`, {
      filter: [{ field: "identifier", operation: "starts_with", value: "a" }],
      sorting: { field: "id", direction: "asc" },
    });

    expect(res.status).toBe(400);
  });

  test("refuses a user filter whose value is not text", async () => {
    const { project } = await twoUsers("users-filter-value");

    const res = await listed<unknown>(project, `/projects/${project.id}/users/query`, {
      filter: [{ field: "status", operation: "equals", value: 1 }],
    });

    expect(res.status).toBe(400);
  });

  test("embeds the expansions a user list asks for", async () => {
    const project = await newProject("users-expand");
    await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const res = await listed<{
      users: { teams?: unknown[]; metadata: { lifecycle_owner_team?: unknown } }[];
    }>(project, `/projects/${project.id}/users/query`, {
      expand: ["teams", "lifecycle_owner_team"],
    });

    expect(
      res.body.users.map((user) => {
        return { teams: user.teams, owner: user.metadata.lifecycle_owner_team };
      }),
    ).toEqual([{ teams: [], owner: null }]);
  });

  test("filters the role assignment list by role", async () => {
    const project = await newProject("role-assignments-filter");
    const support = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const ops = await created(project, `/projects/${project.id}/teams`, { name: "Ops" });
    await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: support },
    });
    const admin = await created(project, `/projects/${project.id}/role_assignments`, {
      role: "admin",
      team: { team_id: ops },
    });

    const res = await listed<{ role_assignments: { id: string }[] }>(
      project,
      `/projects/${project.id}/role_assignments/query`,
      { filter: [{ field: "role", operation: "equals", value: "admin" }] },
    );

    expect(res.body.role_assignments.map((assignment) => assignment.id)).toEqual([admin]);
  });

  test("sorts the role assignment list in the direction asked for", async () => {
    const project = await newProject("role-assignments-sort");
    const support = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const ops = await created(project, `/projects/${project.id}/teams`, { name: "Ops" });
    const first = await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: support },
    });
    const second = await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: ops },
    });

    const res = await listed<{ role_assignments: { id: string }[] }>(
      project,
      `/projects/${project.id}/role_assignments/query`,
      { sorting: { field: "created_at", direction: "desc" } },
    );

    expect(res.body.role_assignments.map((assignment) => assignment.id)).toEqual([second, first]);
  });

  test("expands a role assignment's principal when asked", async () => {
    const project = await newProject("role-assignments-expand");
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });
    await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      user: { user_id: userId },
    });

    const res = await listed<{ role_assignments: { user?: Record<string, unknown> }[] }>(
      project,
      `/projects/${project.id}/role_assignments/query`,
      { expand: ["principal"] },
    );

    expect(res.body.role_assignments.map((assignment) => assignment.user)).toEqual([
      {
        user_id: userId,
        schema: project.schemaRevisionId,
        attributes: { email: "ada@example.com" },
        metadata: expect.objectContaining({ status: "active" }),
      },
    ]);
  });

  test("refuses a role assignment list and delete without the project's secret", async () => {
    const project = await newProject("role-assignments-unauthenticated");

    const listedWithout = await fetch(`${API}/projects/${project.id}/role_assignments/query`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({}),
    });
    const deletedWithout = await fetch(`${API}/projects/${project.id}/role_assignments/asgn_1`, {
      method: "DELETE",
    });

    expect([listedWithout.status, deletedWithout.status]).toEqual([401, 401]);
  });

  test("refuses a team or user read and delete without a bearer", async () => {
    const project = await newProject("by-id-unauthenticated");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const statuses = await Promise.all(
      [
        ["GET", `/projects/${project.id}/teams/${teamId}`],
        ["DELETE", `/projects/${project.id}/teams/${teamId}`],
        ["GET", `/projects/${project.id}/users/${userId}`],
        ["DELETE", `/projects/${project.id}/users/${userId}`],
      ].map(async ([method, path]) => {
        return (await fetch(`${API}${path}`, { method })).status;
      }),
    );

    expect(statuses).toEqual([401, 401, 401, 401]);
  });

  test("leaves a deactivated team as it was on a second deactivate", async () => {
    const project = await newProject("teams-deactivate-twice");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const read = async () => {
      return (
        await fetch(`${API}/projects/${project.id}/teams/${teamId}`, { headers: project.auth })
      ).json();
    };
    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });
    const first = await read();

    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect(await read()).toEqual(first);
  });

  test("answers 404 for a user read through a team it is not a member of", async () => {
    const project = await newProject("users-team-scoped");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const userId = await created(project, `/projects/${project.id}/users`, {
      schema: project.schemaRevisionId,
      attributes: { email: "ada@example.com" },
    });

    const res = await fetch(`${API}/projects/${project.id}/users/${userId}?team_id=${teamId}`, {
      headers: project.auth,
    });

    expect(res.status).toBe(404);
  });

  test.each([
    ["no principal", {}],
    ["two principals", { user: { user_id: "user_1" }, team: { team_id: "team_1" } }],
    ["a user by id and identifier", { user: { user_id: "user_1", identifier: "a@b.c" } }],
    ["an expiry in the past", { team: { team_id: "team_1" }, expires_at: "2000-01-01T00:00:00Z" }],
  ])("refuses a role assignment with %s as role_assignment.invalid", async (_label, locator) => {
    const project = await newProject("role-assignments-invalid");

    const res = await fetch(`${API}/projects/${project.id}/role_assignments`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ role: "viewer", ...locator }),
    });

    expect({ status: res.status, code: ((await res.json()) as { code: string }).code }).toEqual({
      status: 400,
      code: "role_assignment.invalid",
    });
  });

  test.each([
    ["role not_equals", { field: "role", operation: "not_equals", value: "admin" }, 501],
    ["role starts_with", { field: "role", operation: "starts_with", value: "ad" }, 400],
    ["an unknown role", { field: "role", operation: "equals", value: "owner" }, 400],
    ["team_id less_than", { field: "team_id", operation: "less_than", value: "team_1" }, 400],
    [
      "expires_at null not_equals",
      { field: "expires_at", operation: "not_equals", value: null },
      400,
    ],
  ])("refuses a role assignment filter on %s", async (_label, filter, status) => {
    const project = await newProject("role-assignments-filter-refused");

    const res = await listed<unknown>(project, `/projects/${project.id}/role_assignments/query`, {
      filter: [filter],
    });

    expect(res.status).toBe(status);
  });

  test("reads a session until it is revoked, and revokes it again as a no-op", async () => {
    const project = await newProject("sessions-revoke");
    const createdRes = await fetch(`${API}/projects/${project.id}/sessions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({}),
    });
    const { session } = (await createdRes.json()) as { session: { session_id: string } };
    const read = async () => {
      return (
        await fetch(`${API}/projects/${project.id}/sessions/${session.session_id}`, {
          headers: project.auth,
        })
      ).status;
    };
    const revoke = async () => {
      return (
        await fetch(`${API}/projects/${project.id}/sessions/${session.session_id}`, {
          method: "DELETE",
          headers: project.auth,
        })
      ).status;
    };
    const before = await read();

    const revoked = await revoke();

    expect({
      created: createdRes.status,
      before,
      revoked,
      after: await read(),
      again: await revoke(),
    }).toEqual({ created: 201, before: 200, revoked: 204, after: 404, again: 204 });
  });

  test("refuses a session read or revoke without a bearer", async () => {
    const statuses = await Promise.all(
      ["GET", "DELETE"].map(async (method) => {
        return (await fetch(`${API}/projects/proj_test/sessions/sess_1`, { method })).status;
      }),
    );

    expect(statuses).toEqual([401, 401]);
  });

  test("lists the role assignments that never expire, and names their teams", async () => {
    const project = await newProject("role-assignments-never-expire");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await created(project, `/projects/${project.id}/role_assignments`, {
      role: "viewer",
      team: { team_id: teamId },
    });

    const res = await listed<{ role_assignments: { team?: unknown }[] }>(
      project,
      `/projects/${project.id}/role_assignments/query`,
      { filter: [{ field: "expires_at", operation: "equals", value: null }] },
    );

    expect(
      res.body.role_assignments.map((assignment) => {
        return assignment.team;
      }),
    ).toEqual([{ team_id: teamId, name: "Support" }]);
  });

  /**
   * Add a user to a team.
   *
   * @param project - The project whose secret authenticates the add.
   * @param teamId - The team.
   * @param userId - The user.
   * @returns The answer's status.
   */
  async function added(project: Project, teamId: string, userId: string): Promise<number> {
    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}/memberships`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ user_id: userId }),
    });
    return res.status;
  }

  /**
   * Remove a user from a team.
   *
   * @param project - The project whose secret authenticates the removal.
   * @param teamId - The team.
   * @param userId - The user.
   * @returns The answer's status.
   */
  async function removed(project: Project, teamId: string, userId: string): Promise<number> {
    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}/memberships/${userId}`, {
      method: "DELETE",
      headers: project.auth,
    });
    return res.status;
  }

  /**
   * The ids of the users who are active members of a team.
   *
   * @param project - The project whose secret authenticates the query.
   * @param teamId - The team.
   * @returns The members' ids.
   */
  async function membersOf(project: Project, teamId: string): Promise<string[]> {
    const res = await listed<{ users: { id: string }[] }>(
      project,
      `/projects/${project.id}/users/query`,
      {
        filter: [{ field: "team_id", operation: "equals", value: teamId }],
      },
    );
    return res.body.users.map((user) => {
      return user.id;
    });
  }

  test("finds a team by its name, whatever its case", async () => {
    const project = await newProject("teams-by-name");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await created(project, `/projects/${project.id}/teams`, { name: "Billing" });

    const res = await listed<{ teams: { id: string }[] }>(
      project,
      `/projects/${project.id}/teams/query`,
      { filter: [{ field: "name", operation: "equals", value: "support" }] },
    );

    expect(
      res.body.teams.map((team) => {
        return team.id;
      }),
    ).toEqual([teamId]);
  });

  test("finds the teams of one status", async () => {
    const project = await newProject("teams-by-status");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await created(project, `/projects/${project.id}/teams`, { name: "Billing" });
    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    const res = await listed<{ teams: { id: string }[] }>(
      project,
      `/projects/${project.id}/teams/query`,
      { filter: [{ field: "status", operation: "equals", value: "deactivated" }] },
    );

    expect(
      res.body.teams.map((team) => {
        return team.id;
      }),
    ).toEqual([teamId]);
  });

  test("finds the teams created since a time", async () => {
    const project = await newProject("teams-by-created-at");
    const support = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const billing = await created(project, `/projects/${project.id}/teams`, { name: "Billing" });

    const res = await listed<{ teams: { id: string }[] }>(
      project,
      `/projects/${project.id}/teams/query`,
      {
        filter: [
          {
            field: "created_at",
            operation: "greater_than_or_equal",
            value: "2000-01-01T00:00:00Z",
          },
        ],
      },
    );

    expect(
      res.body.teams.map((team) => {
        return team.id;
      }),
    ).toEqual([support, billing]);
  });

  test("pages teams in the order a sort asks for", async () => {
    const project = await newProject("teams-sorted");
    const accounts = await created(project, `/projects/${project.id}/teams`, {
      name: "Accounts",
    });
    const billing = await created(project, `/projects/${project.id}/teams`, { name: "Billing" });
    const support = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const query = { limit: 2, sorting: { field: "name", direction: "desc" } };
    const first = await listed<{ teams: { id: string }[]; next_page_token: string }>(
      project,
      `/projects/${project.id}/teams/query`,
      query,
    );

    const second = await listed<{ teams: { id: string }[]; next_page_token: string | null }>(
      project,
      `/projects/${project.id}/teams/query`,
      { ...query, page_token: first.body.next_page_token },
    );

    expect(
      [...first.body.teams, ...second.body.teams].map((team) => {
        return team.id;
      }),
    ).toEqual([support, billing, accounts]);
  });

  test("refuses to deactivate a team that owns a project, keeping its members", async () => {
    const { project, ada } = await twoUsers("teams-deactivate-owner");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    ownProject(teamId);

    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    const read = await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      headers: project.auth,
    });

    expect({
      status: res.status,
      code: ((await res.json()) as { code: string }).code,
      teamStatus: ((await read.json()) as { status: string }).status,
      members: await membersOf(project, teamId),
    }).toEqual({
      status: 409,
      code: "team.owns_project",
      teamStatus: "active",
      members: [ada],
    });
  });

  test("refuses a membership body without a user before looking for the team", async () => {
    const project = await newProject("memberships-body-first");

    const res = await fetch(`${API}/projects/${project.id}/teams/team_unknown/memberships`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({}),
    });

    expect(res.status).toBe(400);
  });

  test("refuses to add a user who is not active", async () => {
    const { project, ada } = await twoUsers("memberships-inactive-user");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    deactivateUser(ada);

    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}/memberships`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ user_id: ada }),
    });

    expect({
      status: res.status,
      code: ((await res.json()) as { code: string }).code,
      members: await membersOf(project, teamId),
    }).toEqual({
      status: 409,
      code: "team.user_not_active",
      members: [],
    });
  });

  test("lists no members of a team once it is deactivated", async () => {
    const { project, ada } = await twoUsers("memberships-deactivated-team");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);

    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect(await membersOf(project, teamId)).toEqual([]);
  });

  test("embeds the teams a user was added to when a query expands them", async () => {
    const { project, ada } = await twoUsers("memberships-expanded");
    const support = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const billing = await created(project, `/projects/${project.id}/teams`, { name: "Billing" });
    await added(project, support, ada);
    await added(project, billing, ada);

    const res = await listed<{
      users: {
        teams: { id: string; name: string; membership_status: string }[];
        teams_truncated: boolean;
      }[];
    }>(project, `/projects/${project.id}/users/query`, {
      filter: [{ field: "team_id", operation: "equals", value: support }],
      expand: ["teams"],
    });

    expect(res.body.users).toMatchObject([
      {
        teams: [
          { id: billing, name: "Billing", membership_status: "active" },
          { id: support, name: "Support", membership_status: "active" },
        ],
        teams_truncated: false,
      },
    ]);
  });

  test("lists a user added to a team among its members", async () => {
    const { project, ada } = await twoUsers("memberships-add");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });

    const status = await added(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 201,
      members: [ada],
    });
  });

  test("leaves a removed member out of the team", async () => {
    const { project, ada } = await twoUsers("memberships-remove");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);

    const status = await removed(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 204,
      members: [],
    });
  });

  test("keeps one membership for a user added twice", async () => {
    const { project, ada } = await twoUsers("memberships-add-twice");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);

    const status = await added(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 201,
      members: [ada],
    });
  });

  test("makes a removed member a member again", async () => {
    const { project, ada } = await twoUsers("memberships-re-add");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    await removed(project, teamId, ada);

    const status = await added(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 201,
      members: [ada],
    });
  });

  test("answers 204 for a user who is not a member, changing nothing", async () => {
    const { project, ada, bob } = await twoUsers("memberships-remove-non-member");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, bob);

    const status = await removed(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 204,
      members: [bob],
    });
  });

  test("refuses to remove the last member of a team that owns a project", async () => {
    const { project, ada } = await twoUsers("memberships-last-owner");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    ownProject(teamId);

    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}/memberships/${ada}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect({ status: res.status, code: ((await res.json()) as { code: string }).code }).toEqual({
      status: 409,
      code: "proj.last_owner",
    });
  });

  test("removes a member of an owning team that keeps another", async () => {
    const { project, ada, bob } = await twoUsers("memberships-owner-keeps-one");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    await added(project, teamId, bob);
    ownProject(teamId);

    const status = await removed(project, teamId, ada);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 204,
      members: [bob],
    });
  });

  test("keeps the owner a deleted member's team had left", async () => {
    const { project, ada, bob } = await twoUsers("memberships-owner-deleted");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    await added(project, teamId, bob);
    ownProject(teamId);
    await fetch(`${API}/projects/${project.id}/users/${ada}`, {
      method: "DELETE",
      headers: project.auth,
    });

    const status = await removed(project, teamId, bob);

    expect({ status, members: await membersOf(project, teamId) }).toEqual({
      status: 409,
      members: [bob],
    });
  });

  test("refuses to delete the last member of an owning team", async () => {
    const { project, ada } = await twoUsers("memberships-owner-user-deleted");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await added(project, teamId, ada);
    ownProject(teamId);

    const res = await fetch(`${API}/projects/${project.id}/users/${ada}`, {
      method: "DELETE",
      headers: project.auth,
    });

    expect({ status: res.status, members: await membersOf(project, teamId) }).toEqual({
      status: 409,
      members: [ada],
    });
  });

  test("answers 404 for a user another project holds", async () => {
    const owner = await newProject("memberships-scoped-owner");
    const { ada } = await twoUsers("memberships-scoped-other");
    const teamId = await created(owner, `/projects/${owner.id}/teams`, { name: "Support" });

    const status = await added(owner, teamId, ada);

    expect(status).toBe(404);
  });

  test.each([
    ["name less_than", { field: "name", operation: "less_than", value: "S" }, 400],
    ["name not_equals", { field: "name", operation: "not_equals", value: "Support" }, 501],
    ["name not_contains", { field: "name", operation: "not_contains", value: "Sup" }, 501],
    [
      "created_at less_than_or_equal",
      { field: "created_at", operation: "less_than_or_equal", value: "2026-01-01T00:00:00Z" },
      501,
    ],
    ["created_at contains", { field: "created_at", operation: "contains", value: "2026" }, 400],
    ["status not_equals", { field: "status", operation: "not_equals", value: "active" }, 501],
    ["an unknown status", { field: "status", operation: "equals", value: "archived" }, 400],
    ["name starts_with", { field: "name", operation: "starts_with", value: "Sup" }, 400],
    ["status less_than", { field: "status", operation: "less_than", value: "active" }, 400],
  ])("refuses a team filter on %s", async (_label, filter, status) => {
    const project = await newProject("teams-filter-refused");

    const res = await listed<unknown>(project, `/projects/${project.id}/teams/query`, {
      filter: [filter],
    });

    expect(res.status).toBe(status);
  });

  test.each([
    [
      "a team query whose filter is not a list",
      "POST",
      "/projects/{project}/teams/query",
      { filter: "name" },
      true,
      400,
    ],
    [
      "a team query with a page token no query gave",
      "POST",
      "/projects/{project}/teams/query",
      { page_token: "not-a-token" },
      true,
      400,
    ],
    [
      "a team query for a malformed project id",
      "POST",
      "/projects/proj.1/teams/query",
      {},
      true,
      400,
    ],
    [
      "an add to a malformed team id",
      "POST",
      "/projects/{project}/teams/team.1/memberships",
      { user_id: "{user}" },
      true,
      400,
    ],
    [
      "a removal of a malformed user id",
      "DELETE",
      "/projects/{project}/teams/{team}/memberships/ada",
      undefined,
      true,
      400,
    ],
    [
      "a team query without a credential",
      "POST",
      "/projects/{project}/teams/query",
      {},
      false,
      401,
    ],
    [
      "an add without a credential",
      "POST",
      "/projects/{project}/teams/{team}/memberships",
      { user_id: "{user}" },
      false,
      401,
    ],
    [
      "a removal without a credential",
      "DELETE",
      "/projects/{project}/teams/{team}/memberships/{user}",
      undefined,
      false,
      401,
    ],
    [
      "an add to an unknown team",
      "POST",
      "/projects/{project}/teams/team_unknown/memberships",
      { user_id: "{user}" },
      true,
      404,
    ],
    [
      "a removal from an unknown team",
      "DELETE",
      "/projects/{project}/teams/team_unknown/memberships/{user}",
      undefined,
      true,
      404,
    ],
    [
      "a removal of an unknown user",
      "DELETE",
      "/projects/{project}/teams/{team}/memberships/user_unknown",
      undefined,
      true,
      404,
    ],
  ])("refuses %s", async (_label, method, path, body, authenticated, status) => {
    const { project, ada } = await twoUsers("memberships-refused");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    const resolve = (text: string) => {
      return text.replace("{project}", project.id).replace("{team}", teamId).replace("{user}", ada);
    };

    const res = await fetch(`${API}${resolve(path)}`, {
      method,
      headers: { "content-type": "application/json", ...(authenticated ? project.auth : {}) },
      body: body === undefined ? undefined : resolve(JSON.stringify(body)),
    });

    expect(res.status).toBe(status);
  });

  test("refuses a team query for another project", async () => {
    const project = await newProject("memberships-refused");
    const other = await newProject("memberships-refused-other");

    const res = await listed<unknown>(project, `/projects/${other.id}/teams/query`, {});

    expect(res.status).toBe(403);
  });

  test("refuses an add to a deactivated team", async () => {
    const { project, ada } = await twoUsers("memberships-refused-deactivated");
    const teamId = await created(project, `/projects/${project.id}/teams`, { name: "Support" });
    await fetch(`${API}/projects/${project.id}/teams/${teamId}`, {
      method: "DELETE",
      headers: project.auth,
    });

    const res = await fetch(`${API}/projects/${project.id}/teams/${teamId}/memberships`, {
      method: "POST",
      headers: { "content-type": "application/json", ...project.auth },
      body: JSON.stringify({ user_id: ada }),
    });

    expect(res.status).toBe(404);
  });
});

describe("api-mock personal access tokens", () => {
  const PATS = `${API}/platform/users/me/personal_access_tokens`;

  /** A request with `bearer` as the person's credential. */
  const as = (bearer: string, init: RequestInit = {}): RequestInit => ({
    ...init,
    headers: {
      authorization: `Bearer ${bearer}`,
      "content-type": "application/json",
      ...init.headers,
    },
  });

  const inDays = (days: number) => new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();

  const create = (bearer: string, body: Record<string, unknown> = {}) =>
    fetch(
      PATS,
      as(bearer, {
        method: "POST",
        body: JSON.stringify({
          name: "Deploy from CI",
          scopes: ["project.read"],
          expires_at: inDays(30),
          ...body,
        }),
      }),
    );

  test("creates one with its token, shown once, and lists it without", async () => {
    const created = (await (await create("person_a")).json()) as { id: string; token: string };

    const listed = (await (await fetch(PATS, as("person_a"))).json()) as {
      personal_access_tokens: Record<string, unknown>[];
    };

    expect({
      token: created.token,
      listed: listed.personal_access_tokens.map((token) => [token.id, "token" in token]),
    }).toEqual({ token: expect.stringMatching(/^zpat_/), listed: [[created.id, false]] });
  });

  test("lists and revokes only the caller's own", async () => {
    const theirs = (await (await create("person_b")).json()) as { id: string };

    const revoked = await fetch(`${PATS}/${theirs.id}`, as("person_c", { method: "DELETE" }));
    const listed = (await (await fetch(PATS, as("person_c"))).json()) as {
      personal_access_tokens: unknown[];
    };

    expect([revoked.status, listed.personal_access_tokens]).toEqual([404, []]);
  });

  test("revokes one, after which it is not listed", async () => {
    const created = (await (await create("person_d")).json()) as { id: string };

    const revoked = await fetch(`${PATS}/${created.id}`, as("person_d", { method: "DELETE" }));
    const listed = (await (await fetch(PATS, as("person_d"))).json()) as {
      personal_access_tokens: unknown[];
    };

    expect([revoked.status, listed.personal_access_tokens]).toEqual([204, []]);
  });

  test.each([
    ["an expiry past 90 days", { expires_at: inDays(91) }],
    ["the create scope", { scopes: ["personal_access_token.create"] }],
  ])("refuses %s", async (_, body) => {
    const res = await create("person_e", body);

    expect(res.status).toBe(400);
  });

  test("refuses a PAT creating a PAT", async () => {
    const res = await create("zpat_abc_def");

    expect(res.status).toBe(401);
  });

  test("refuses a request without a credential", async () => {
    const res = await fetch(PATS);

    expect(res.status).toBe(401);
  });
});

describe("api-mock self-scoped user endpoints", () => {
  const PROJECT = "proj_self";
  const ME = `${API}/projects/${PROJECT}/users/me`;
  const PATS = `${API}/platform/users/me/personal_access_tokens`;

  afterEach(() => {
    clearSession();
  });

  /**
   * Signs the person in on the project the endpoints are called for. Each seed starts a fresh
   * record.
   */
  function signIn(): void {
    applySession({ project_id: PROJECT, user_id: "user_self" });
  }

  /** The `X-Zitadel-CSRF` header the seeded session's cookie writes carry. */
  function csrf(): Record<string, string> {
    const session = currentSession();
    if (session === null) {
      throw new Error("no session is seeded");
    }
    return { "x-zitadel-csrf": csrfTokenOf(session) };
  }

  /** A JSON body with the request's content type and the CSRF header of the seeded session. */
  function write(method: string, body?: unknown): RequestInit {
    return {
      method,
      headers: { "content-type": "application/json", ...csrf() },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    };
  }

  /** The reads of the person's own records, each with a key its answer carries. */
  const READS: [string, string][] = [
    ["schema", "schema"],
    ["password", "enabled"],
    ["teams", "teams"],
    ["identity_links", "identity_links"],
    ["consents", "consents"],
    ["passkeys", "passkeys"],
    ["sessions", "sessions"],
  ];

  test("GET users/me answers the signed-in person with the identifier the schema designates", async () => {
    signIn();
    const res = await fetch(ME);
    const user = (await res.json()) as Record<string, unknown>;
    expect({
      status: res.status,
      cache: res.headers.get("cache-control"),
      id: user.id,
      identifier: user.identifier,
      identifier_property: user.identifier_property,
    }).toEqual({
      status: 200,
      cache: "private, no-store",
      id: "user_self",
      identifier: "ada@example.com",
      identifier_property: "email",
    });
  });

  test("the person's reads refuse a session of another project and a malformed project", async () => {
    signIn();
    const other = await fetch(`${API}/projects/proj_other/users/me`);
    expect(other.status).toBe(403);
    expect(await other.json()).toMatchObject({ code: "sess.project_mismatch" });
    const malformed = await fetch(`${API}/projects/proj%20self/users/me`);
    expect(malformed.status).toBe(400);
    expect(await malformed.json()).toMatchObject({ code: "req.invalid" });
  });

  test.each(READS)("GET users/me/%s answers 401 for a signed-out browser", async (path) => {
    const res = await fetch(`${ME}/${path}`);
    expect(res.status).toBe(401);
    expect(await res.json()).toMatchObject({ code: "auth.unauthorized" });
  });

  test.each(READS)("GET users/me/%s answers the person's record", async (path, key) => {
    signIn();
    const res = await fetch(`${ME}/${path}`);
    expect(res.status).toBe(200);
    expect(Object.keys((await res.json()) as object)).toContain(key);
  });

  test("the schema the mock serves agrees with the default human schema on the fields it reads", async () => {
    signIn();
    const served = (await (await fetch(`${ME}/schema`)).json()) as {
      schema: Record<string, unknown>;
    };
    const pick = (document: object) => {
      const fields = document as Record<string, unknown>;
      return {
        kind: fields.kind,
        objectType: fields.objectType,
        "x-identifier": fields["x-identifier"],
        "x-auth-methods": fields["x-auth-methods"],
        required: fields.required,
      };
    };
    expect(pick(served.schema)).toEqual(pick(getDefaultHumanUserSchema()));
  });

  test("PATCH users/me merges the attributes, deletes on null, and the next read shows it", async () => {
    signIn();
    const refused = await fetch(ME, {
      method: "PATCH",
      body: JSON.stringify({ attributes: { nickname: "A" } }),
    });
    expect(refused.status).toBe(403);
    expect(await refused.json()).toMatchObject({ code: "auth.csrf_invalid" });

    const patched = await fetch(
      ME,
      write("PATCH", { attributes: { given_name: "Ada", nickname: "A" } }),
    );
    expect(patched.status).toBe(200);
    const deleted = await fetch(ME, write("PATCH", { attributes: { nickname: null } }));
    expect(deleted.status).toBe(200);
    const read = (await (await fetch(ME)).json()) as { attributes: Record<string, unknown> };
    expect(read.attributes).toEqual({ email: "ada@example.com", given_name: "Ada" });
  });

  test("PATCH users/me refuses an empty patch and the removal of the identifier", async () => {
    signIn();
    const empty = await fetch(ME, write("PATCH", { attributes: {} }));
    expect(empty.status).toBe(400);
    expect(await empty.json()).toMatchObject({ code: "req.invalid" });
    const nulled = await fetch(ME, write("PATCH", { attributes: { email: null } }));
    expect(nulled.status).toBe(400);
    expect(await nulled.json()).toMatchObject({ code: "user.invalid" });
  });

  test("PATCH users/me/passkeys/{id} renames the passkey, and the next read shows the name", async () => {
    signIn();
    const renamed = await fetch(
      `${ME}/passkeys/upk_mock_phone`,
      write("PATCH", { name: " Old phone " }),
    );
    expect(renamed.status).toBe(200);
    expect(await renamed.json()).toMatchObject({ id: "upk_mock_phone", name: "Old phone" });
    const listed = (await (await fetch(`${ME}/passkeys`)).json()) as {
      passkeys: { name: string }[];
    };
    expect(listed.passkeys.map((passkey) => passkey.name)).toContain("Old phone");
  });

  test("PATCH users/me/passkeys/{id} refuses a blank name, an unknown passkey and a missing CSRF token", async () => {
    signIn();
    const blank = await fetch(`${ME}/passkeys/upk_mock_phone`, write("PATCH", { name: "   " }));
    expect(blank.status).toBe(400);
    expect(await blank.json()).toMatchObject({ code: "req.invalid" });
    const unknown = await fetch(`${ME}/passkeys/upk_missing`, write("PATCH", { name: "Phone" }));
    expect(unknown.status).toBe(404);
    expect(await unknown.json()).toMatchObject({ code: "user.passkey_not_found" });
    const unsigned = await fetch(`${ME}/passkeys/upk_mock_phone`, {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ name: "Phone" }),
    });
    expect(unsigned.status).toBe(403);
    expect(await unsigned.json()).toMatchObject({ code: "auth.csrf_invalid" });
  });

  test("DELETE users/me/passkeys/{id} removes a passkey, ends the other sessions, and keeps the last one", async () => {
    signIn();
    const attempt = await fetch(
      `${ME}/passkeys/upk_mock_phone?auth_attempt_id=att_mock`,
      write("DELETE"),
    );
    expect(attempt.status).toBe(409);
    expect(await attempt.json()).toMatchObject({ code: "att.unmet_authentication_requirements" });

    const removed = await fetch(`${ME}/passkeys/upk_mock_phone`, write("DELETE"));
    expect(removed.status).toBe(204);
    const passkeys = (await (await fetch(`${ME}/passkeys`)).json()) as {
      passkeys: { id: string }[];
    };
    expect(passkeys.passkeys.map((passkey) => passkey.id)).toEqual(["upk_mock_laptop"]);
    const sessions = (await (await fetch(`${ME}/sessions`)).json()) as { sessions: unknown[] };
    expect(sessions.sessions).toHaveLength(1);

    const last = await fetch(`${ME}/passkeys/upk_mock_laptop`, write("DELETE"));
    expect(last.status).toBe(409);
    expect(await last.json()).toMatchObject({ code: "att.unmet_authentication_requirements" });
  });

  test("DELETE users/me/passkeys/{id} answers an unknown passkey 404 and a missing CSRF token 403", async () => {
    signIn();
    const unknown = await fetch(`${ME}/passkeys/upk_missing`, write("DELETE"));
    expect(unknown.status).toBe(404);
    expect(await unknown.json()).toMatchObject({ code: "user.passkey_not_found" });
    const unsigned = await fetch(`${ME}/passkeys/upk_mock_phone`, { method: "DELETE" });
    expect(unsigned.status).toBe(403);
    expect(await unsigned.json()).toMatchObject({ code: "auth.csrf_invalid" });
  });

  test("DELETE users/me/consents/{id} revokes the consent, and the next read drops it", async () => {
    signIn();
    const revoked = await fetch(`${ME}/consents/consent_mock_support`, write("DELETE"));
    expect(revoked.status).toBe(204);
    const listed = (await (await fetch(`${ME}/consents`)).json()) as { consents: unknown[] };
    expect(listed.consents).toEqual([]);
  });

  test("DELETE users/me/consents/{id} answers an unknown consent 404 and a missing CSRF token 403", async () => {
    signIn();
    const unknown = await fetch(`${ME}/consents/consent_missing`, write("DELETE"));
    expect(unknown.status).toBe(404);
    expect(await unknown.json()).toMatchObject({ code: "consent.not_found" });
    const unsigned = await fetch(`${ME}/consents/consent_mock_support`, { method: "DELETE" });
    expect(unsigned.status).toBe(403);
    expect(await unsigned.json()).toMatchObject({ code: "auth.csrf_invalid" });
  });

  test("DELETE sessions/{id} revokes another session of the person, and the next read drops it", async () => {
    signIn();
    const before = (await (await fetch(`${ME}/sessions`)).json()) as {
      sessions: { session_id: string }[];
    };
    const own = currentSession()?.session_id;
    const other = before.sessions.find((session) => session.session_id !== own);
    expect(other).toBeDefined();
    const revoked = await fetch(
      `${API}/projects/${PROJECT}/sessions/${other?.session_id}`,
      write("DELETE"),
    );
    expect(revoked.status).toBe(204);
    const after = (await (await fetch(`${ME}/sessions`)).json()) as { sessions: unknown[] };
    expect(after.sessions).toHaveLength(1);
  });

  test("DELETE sessions/{id} refuses a bearer next to the session cookie with 403 sess.permission_denied", async () => {
    signIn();
    const session = currentSession();
    const res = await fetch(`${API}/projects/${PROJECT}/sessions/${session?.session_id}`, {
      method: "DELETE",
      headers: { ...csrf(), authorization: "Bearer pk_probe" },
    });
    expect({ status: res.status, code: ((await res.json()) as { code: string }).code }).toEqual({
      status: 403,
      code: "sess.permission_denied",
    });
  });

  test("DELETE sessions/{id} answers an unknown session 404 and a missing CSRF token 403", async () => {
    signIn();
    const unknown = await fetch(
      `${API}/projects/${PROJECT}/sessions/sess_missing`,
      write("DELETE"),
    );
    expect(unknown.status).toBe(404);
    expect(await unknown.json()).toMatchObject({ code: "sess.not_found" });
    const unsigned = await fetch(`${API}/projects/${PROJECT}/sessions/sess_missing`, {
      method: "DELETE",
    });
    expect(unsigned.status).toBe(403);
    expect(await unsigned.json()).toMatchObject({ code: "auth.csrf_invalid" });
  });

  test("DELETE sessions/{id} of the session the request holds ends it, and the next read is 401", async () => {
    signIn();
    const own = currentSession()?.session_id;
    const ended = await fetch(`${API}/projects/${PROJECT}/sessions/${own}`, write("DELETE"));
    expect(ended.status).toBe(204);
    expect((await fetch(ME)).status).toBe(401);
  });

  test("a personal access token written with the session cookie needs its CSRF token", async () => {
    signIn();
    const expiresAt = new Date(Date.now() + 30 * 24 * 60 * 60 * 1000).toISOString();
    const body = { name: "Deploy from CI", scopes: ["project.read"], expires_at: expiresAt };
    const unsigned = await fetch(PATS, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });
    expect(unsigned.status).toBe(403);
    expect(await unsigned.json()).toMatchObject({ code: "auth.csrf_invalid" });

    const created = await fetch(PATS, write("POST", body));
    expect(created.status).toBe(201);
    const token = (await created.json()) as { id: string };
    const listed = (await (await fetch(PATS, { headers: csrf() })).json()) as {
      personal_access_tokens: { id: string }[];
    };
    expect(listed.personal_access_tokens.map((record) => record.id)).toContain(token.id);

    const revoked = await fetch(`${PATS}/${token.id}`, write("DELETE"));
    expect(revoked.status).toBe(204);
  });
});

describe("api-mock route coverage — every handler answers by the contract", () => {
  const app = createMockApp({ issuer: BASE });
  const routes = mockRoutes(app);
  const inSpec = new Set(specOperations.map((op) => routeKey(op.method, op.path)));

  test("every route is a spec operation or listed as out of spec, with its reason", () => {
    const listed = new Set(Object.keys(OUT_OF_SPEC_ROUTES).map((k) => routeKey(...splitKey(k))));
    const unknown = routes
      .map((r) => routeKey(r.method, r.path))
      .filter((key) => !inSpec.has(key) && !listed.has(key));
    expect(unknown, "add these to the spec or to OUT_OF_SPEC_ROUTES").toEqual([]);
    const served = new Set(routes.map((r) => routeKey(r.method, r.path)));
    const stale = [...listed].filter((key) => inSpec.has(key) || !served.has(key));
    expect(stale, "OUT_OF_SPEC_ROUTES entries the spec now has or no route serves").toEqual([]);
  });

  test("every server route answered its success path, and every in-process one answered", () => {
    const missing: string[] = [];
    for (const route of routes) {
      const key = routeKey(route.method, route.path);
      if (!inSpec.has(key)) continue;
      const seen = observations.filter((o) => o.transport === route.transport && o.key === key);
      // The in-process session handlers only answer a signed-out browser.
      const answered =
        route.transport === "in-process" ? seen.length > 0 : seen.some((o) => o.status < 400);
      if (!answered) {
        missing.push(
          `${key} (${route.transport}): no ${route.transport === "server" ? "success " : ""}answer`,
        );
      }
    }
    expect(
      missing,
      "only answers to requests made through this file's conformantFetch count: test these routes here",
    ).toEqual([]);
  });
});

function splitKey(key: string): [string, string] {
  const [method, path] = key.split(" ");
  return [method ?? "", path ?? ""];
}
