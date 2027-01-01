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
  appOrigin: "http://app.invalid:3002",
};

interface Captured {
  signIn?: Record<string, unknown>;
  signInAuth?: string | null;
  signInProject?: string;
}

const captured: Captured = {};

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
  http.post(`${BASE}/api/v1/projects/:projectId/sign_ins`, async ({ request, params }) => {
    captured.signIn = (await request.json()) as Record<string, unknown>;
    captured.signInAuth = request.headers.get("authorization");
    captured.signInProject = String(params.projectId);
    return HttpResponse.json({
      state: "done",
      actions: [],
      session: {
        session_id: "sess_1",
        project_id: "proj_1",
        user_id: "user_1",
        expires_at: "2027-01-01T00:00:00Z",
      },
      session_token: "session-token-1",
    });
  }),
);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  for (const key of Object.keys(captured) as (keyof Captured)[]) {
    delete captured[key];
  }
});
afterAll(() => server.close());

describe("seedSession", () => {
  it("signs a fresh user in like an app's server and returns the session", async () => {
    const zitadel = connectZitadel(handle);
    const session = await zitadel.seedSession();

    expect(captured.signIn).toEqual({
      // The project's origins apply to a sign-in; the handle's registered app
      // origin is the default.
      origin: "http://app.invalid:3002",
      identifier: session.user.email,
      password: session.user.password,
    });
    expect(captured.signInAuth).toBe("Bearer secret_1");
    expect(captured.signInProject).toBe("proj_1");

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

  it("mints for an existing user without seeding, on the origin it is given", async () => {
    const zitadel = connectZitadel(handle);
    const user = { id: "user_9", email: "kept@acme.com", password: "Fixed-pw-1" };
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/users`, () => {
        throw new Error("must not seed when a user is provided");
      }),
    );

    const session = await zitadel.seedSession({ user, origin: "http://other.invalid" });
    expect(captured.signIn).toEqual({
      origin: "http://other.invalid",
      identifier: "kept@acme.com",
      password: "Fixed-pw-1",
    });
    expect(session.user).toBe(user);
  });

  it("fails loudly when the project asks for more than a password", async () => {
    server.use(
      http.post(`${BASE}/api/v1/projects/:projectId/sign_ins`, () =>
        HttpResponse.json({
          attempt_id: "att_1",
          state: "in_progress",
          reason: "second_factor",
          actions: [{ type: "passkey" }],
        }),
      ),
    );
    const zitadel = connectZitadel(handle);
    await expect(zitadel.seedSession()).rejects.toThrow(/password only.*asks for: passkey/s);
  });

  it("explains a missing origin before it calls the server", async () => {
    const zitadel = connectZitadel({ ...handle, appOrigin: undefined });
    await expect(zitadel.seedSession()).rejects.toThrow(
      /one of the project's origins.*appOrigins/s,
    );
    expect(captured.signIn).toBeUndefined();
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
