import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import {
  browserSessionCookieName,
  connectZitadel,
  SESSION_COOKIE_NAME,
  sessionCookieName,
} from "../../src/index";
import type { InstanceHandle } from "../../src/types";

const BASE = "http://zitadel-testing.invalid";

const handle: InstanceHandle = {
  baseUrl: BASE,
  projectId: "proj_1",
  projectSecret: "secret_1",
  schemaId: "sch_1",
  schemaRevisionId: "schrev_1",
  appOrigin: "http://app.invalid:3002",
};

interface Captured {
  flowStart?: Record<string, unknown>;
  flowStartOrigin?: string | null;
  submits: Array<Record<string, unknown>>;
  submitCookies: Array<string | null>;
  exchangeBody?: Record<string, unknown>;
  exchangeProject?: string;
}

const captured: Captured = { submits: [], submitCookies: [] };

const identifierStep = {
  id: "flow_1",
  session_token: "flow-token-1",
  step: { name: "identifier", fields: [{ name: "email" }] },
};
const passwordStep = {
  id: "flow_1",
  session_token: "flow-token-2",
  step: { name: "password", fields: [{ name: "x-auth-methods#password" }] },
};
const terminalStep = {
  id: "flow_1",
  session_token: "flow-token-3",
  step: { name: "done", complete: "show" },
  handoff_token: "handoff_1",
};

const userHandlers = [
  http.post(`${BASE}/api/v1/projects/:projectId/users`, () =>
    HttpResponse.json({ id: "user_1" }, { status: 201 }),
  ),
  http.put(
    `${BASE}/api/v1/projects/:projectId/users/:userId/password`,
    () => new HttpResponse(null, { status: 204 }),
  ),
];

const server = setupServer(
  ...userHandlers,
  http.post(`${BASE}/api/v1/projects/:projectId/flows`, async ({ request }) => {
    captured.flowStart = (await request.json()) as Record<string, unknown>;
    captured.flowStartOrigin = request.headers.get("origin");
    return HttpResponse.json(identifierStep, {
      status: 201,
      headers: { "set-cookie": "_zflow_flow_1=state-1; HttpOnly; Path=/" },
    });
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/flows/:id/submit`, async ({ request }) => {
    const body = (await request.json()) as Record<string, unknown>;
    captured.submits.push(body);
    captured.submitCookies.push(request.headers.get("cookie"));
    return HttpResponse.json(captured.submits.length === 1 ? passwordStep : terminalStep, {
      headers: {
        "set-cookie": `_zflow_flow_1=state-${captured.submits.length + 1}; HttpOnly; Path=/`,
      },
    });
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/sessions/exchange`, async ({ request, params }) => {
    captured.exchangeBody = (await request.json()) as Record<string, unknown>;
    captured.exchangeProject = String(params.projectId);
    return HttpResponse.json({
      session: { id: "sess_1", user_id: "user_1", expires_at: "2027-01-01T00:00:00Z" },
      session_token: "session-token-1",
    });
  }),
);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  captured.submits = [];
  captured.submitCookies = [];
  delete captured.flowStart;
  delete captured.flowStartOrigin;
  delete captured.exchangeBody;
  delete captured.exchangeProject;
});
afterAll(() => server.close());

describe("seedSession", () => {
  it("drives the two-step flow like the orchestrator and exchanges the handoff", async () => {
    const zitadel = connectZitadel(handle);
    const session = await zitadel.seedSession();

    expect(captured.flowStart).toEqual({ purpose: "login" });
    // Step 1: only the declared email field, threading the flow session token.
    expect(captured.submits[0]).toEqual({
      session_token: "flow-token-1",
      action: "submit",
      fields: { email: session.user.email },
    });
    // Step 2: the schema-pointer field name is matched on its tail segment.
    expect(captured.submits[1]).toEqual({
      session_token: "flow-token-2",
      action: "submit",
      fields: { "x-auth-methods#password": session.user.password },
    });
    expect(captured.exchangeBody).toEqual({ handoff_token: "handoff_1" });
    expect(captured.exchangeProject).toBe("proj_1");
    // The sealed flow-state cookie must round-trip and advance each hop.
    // (msw's node interceptor appends its own virtual cookie store to the
    // header, so assert containment, not equality — the real path has no
    // auto-jar, which is why the kit carries its own.)
    expect(captured.submitCookies[0]).toContain("_zflow_flow_1=state-1");
    expect(captured.submitCookies[1]).toContain("_zflow_flow_1=state-2");
    expect(captured.submitCookies[1]).not.toContain("_zflow_flow_1=state-1");
    // The project's origin allowlist applies to flow calls; the handle's
    // registered app origin is the default.
    expect(captured.flowStartOrigin).toBe("http://app.invalid:3002");

    expect(session.sessionToken).toBe("session-token-1");
    expect(session.expiresAt).toBe("2027-01-01T00:00:00Z");
    expect(session.cookie).toEqual({
      name: "__Host-zitadel_session",
      value: "session-token-1",
      httpOnly: true,
      secure: true,
      sameSite: "Lax",
      path: "/",
    });
  });

  it("mints for an existing user without seeding and honors the flow name", async () => {
    const zitadel = connectZitadel(handle);
    const user = { id: "user_9", email: "kept@acme.com", password: "Fixed-pw-1" };
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/users`, () => {
        throw new Error("must not seed when a user is provided");
      }),
    );

    const session = await zitadel.seedSession({
      user,
      flowDefinitionName: "custom-login",
      origin: "http://other.invalid",
    });
    expect(captured.flowStart).toEqual({
      purpose: "login",
      flow_definition_name: "custom-login",
    });
    expect(captured.flowStartOrigin).toBe("http://other.invalid");
    expect(session.user).toBe(user);
    expect(captured.submits[0]).toMatchObject({ fields: { email: "kept@acme.com" } });
  });

  it("fails loudly on a step declaring fields it cannot fill", async () => {
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/flows`, () =>
        HttpResponse.json(
          {
            id: "flow_1",
            session_token: "t",
            step: { name: "mfa-otp", fields: [{ name: "one_time_code" }] },
          },
          { status: 201 },
        ),
      ),
    );
    const zitadel = connectZitadel(handle);
    await expect(zitadel.seedSession()).rejects.toThrow(
      /password flows only.*"mfa-otp".*"one_time_code"/s,
    );
  });

  it("explains a missing Origin when the allowlist rejects the call", async () => {
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/flows`, () =>
        HttpResponse.json(
          { code: "req.invalid", message: 'origin "x" is not allowed for this project' },
          { status: 400 },
        ),
      ),
    );
    const zitadel = connectZitadel({ ...handle, appOrigin: undefined });
    await expect(zitadel.seedSession()).rejects.toThrow(/No Origin header was sent.*appOrigins/s);
  });

  it("caps the number of flow steps instead of looping", async () => {
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/flows/:id/submit`, () =>
        HttpResponse.json(identifierStep),
      ),
    );
    const zitadel = connectZitadel(handle);
    await expect(zitadel.seedSession()).rejects.toThrow(/did not complete within 6 steps/);
  });
});

describe("session cookie names", () => {
  // A direct call to the server sends the canonical name over any transport.
  it("names the server's session cookie", () => {
    expect(SESSION_COOKIE_NAME).toBe("__Host-zitadel_session");
  });

  // The server leaves Secure, and with it the prefix, out over plain http to a
  // loopback host, for Safari (ADR 083).
  it.each([
    [undefined, "zitadel_session"],
    ["http://localhost:3000", "zitadel_session"],
    ["http://127.0.0.1:3000/", "zitadel_session"],
    ["http://[::1]:3000", "zitadel_session"],
    ["https://localhost:3000", "__Host-zitadel_session"],
    ["https://app.example.com", "__Host-zitadel_session"],
    ["http://app.example.com", "__Host-zitadel_session"],
  ])("names the server's session cookie as a browser at %s holds it", (url, name) => {
    expect(browserSessionCookieName(url)).toBe(name);
  });

  // A server SDK keeps the session under its project's name (ADR 073), as
  // `sessionCookieName` in @zitadel/sdk-core spells it.
  it.each([
    ["proj_01K7ZD3E", undefined, "zitadel_session_proj_01K7ZD3E"],
    ["proj_01K7ZD3E", "http://localhost:3000", "zitadel_session_proj_01K7ZD3E"],
    ["proj_01K7ZD3E", "https://app.example.com", "__Host-zitadel_session_proj_01K7ZD3E"],
    ["proj_3f2b6c1e-8a4d", "https://app.example.com", "__Host-zitadel_session_proj_3f2b6c1e-8a4d"],
    ["a b;c=ü", undefined, "zitadel_session_a%20b%3Bc%3D%C3%BC"],
  ])(
    "names a server-SDK app's session cookie after its project %s at %s",
    (projectId, url, name) => {
      expect(sessionCookieName(projectId, url)).toBe(name);
    },
  );
});
