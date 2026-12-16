import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { ZitadelClient } from "./client";
import { endSession, isHttpUrl, projectIdOf, revokeSession } from "./session-end";

const API_BASE = "https://session-end.test.invalid";
const PROJECT_ID = "proj_demo";

type SessionRequest = { method: string; credentials: RequestCredentials; projectId: string | null };

const sessionRequests: SessionRequest[] = [];

function recordSessionRequest(request: Request): SessionRequest {
  return {
    method: request.method,
    credentials: request.credentials,
    projectId: /\/projects\/([^/?]+)/.exec(new URL(request.url).pathname)?.[1] ?? null,
  };
}

function csrf({ request }: { request: Request }) {
  sessionRequests.push(recordSessionRequest(request));
  return HttpResponse.json({ csrf_token: "csrf_test" });
}

function revoked({ request }: { request: Request }) {
  sessionRequests.push(recordSessionRequest(request));
  return new HttpResponse(null, { status: 204 });
}

const server = setupServer(
  http.get(`${API_BASE}/api/v1/projects/:project_id/sessions/me/csrf`, csrf),
  http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, revoked),
  http.get(`${API_BASE}/api/v1/platform/sessions/me/csrf`, csrf),
  http.delete(`${API_BASE}/api/v1/platform/sessions/me`, revoked),
);

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

afterEach(() => {
  server.resetHandlers();
  sessionRequests.splice(0);
});

afterAll(() => {
  server.close();
});

describe("projectIdOf", () => {
  it.each([
    ["proj_a", "proj_a"],
    [{ projectId: "proj_a" }, "proj_a"],
    [{ projectId: "proj_a", platform: true }, undefined],
  ])("reads %j as %j", (project, id) => {
    expect(projectIdOf(project)).toBe(id);
  });
});

describe("isHttpUrl", () => {
  it.each(["/login", "home?x=1", "https://other.example/", "http://localhost:3000/"])(
    "accepts %s",
    (target) => {
      expect(isHttpUrl(target, "https://app.example/")).toBe(true);
    },
  );

  it.each(["javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "http://["])(
    "refuses %s",
    (target) => {
      expect(isHttpUrl(target, "https://app.example/")).toBe(false);
    },
  );
});

describe("endSession", () => {
  const options = (target: EventTarget, heard: string[]) => {
    target.addEventListener("zitadel-signout", () => {
      heard.push("event");
    });
    return {
      client: new ZitadelClient({ baseUrl: `${API_BASE}/api/v1` }),
      project: { projectId: PROJECT_ID },
      target,
      detail: { display: "", identifier: "" },
      onRevoked: () => {
        heard.push("revoked");
      },
    };
  };

  it("revokes, calls onRevoked, then fires zitadel-signout", async () => {
    const heard: string[] = [];

    await endSession(options(new EventTarget(), heard));

    expect(heard).toEqual(["revoked", "event"]);
  });

  it("tells nobody when the revoke fails", async () => {
    server.use(
      http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () => {
        return HttpResponse.error();
      }),
    );
    const heard: string[] = [];

    await expect(endSession(options(new EventTarget(), heard))).rejects.toThrow();

    expect(heard).toEqual([]);
  });
});

describe("revokeSession", () => {
  it.each([
    ["the session was revoked", 204, undefined, true],
    ["the session was already gone", 401, "auth.unauthorized", false],
    ["the session belongs to another project", 403, "sess.project_mismatch", false],
  ])("resolves whether it revoked a session when %s", async (_label, status, code, ended) => {
    server.use(
      http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () => {
        if (code === undefined) {
          return new HttpResponse(null, { status });
        }
        return HttpResponse.json({ code, message: code }, { status });
      }),
    );
    const client = new ZitadelClient({ baseUrl: `${API_BASE}/api/v1` });

    await expect(revokeSession(client, { projectId: PROJECT_ID })).resolves.toBe(ended);
  });

  it("reads the CSRF token and revokes with credentials, naming its project", async () => {
    const client = new ZitadelClient({ baseUrl: `${API_BASE}/api/v1` });

    await revokeSession(client, { projectId: PROJECT_ID });

    expect(sessionRequests).toStrictEqual([
      { method: "GET", credentials: "include", projectId: PROJECT_ID },
      { method: "DELETE", credentials: "include", projectId: PROJECT_ID },
    ]);
  });

  it("revokes a platform session at the platform's own session paths", async () => {
    const client = new ZitadelClient({ baseUrl: `${API_BASE}/api/v1` });

    await revokeSession(client, { projectId: PROJECT_ID, platform: true });

    expect(sessionRequests).toStrictEqual([
      { method: "GET", credentials: "include", projectId: null },
      { method: "DELETE", credentials: "include", projectId: null },
    ]);
  });
});
