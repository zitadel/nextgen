import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import {
  exchangeSession,
  startFlow,
  submitStep,
  getCurrentStep,
  revokeSession,
  revokeOtherSession,
} from "./api-client.js";
import { resolveApi } from "./resolve-api.js";

const API_BASE = "https://api-client.test.invalid";
const PROJECT_ID = "proj_demo";

/**
 * What one request to the session endpoints carried: the method, the credentials mode the
 * client set, and the project it named. A cookie session is only sent with credentials, so a
 * client that drops them is the regression this file pins.
 */
type SessionRequest = { method: string; credentials: RequestCredentials; projectId: string | null };

const sessionRequests: SessionRequest[] = [];

/**
 * Records one request to the session endpoints for the assertions below.
 *
 * @param request - The intercepted request.
 * @returns What the request carried.
 */
function recordSessionRequest(request: Request): SessionRequest {
  return {
    method: request.method,
    credentials: request.credentials,
    projectId: new URL(request.url).searchParams.get("project_id"),
  };
}

const server = setupServer(
  http.get(`${API_BASE}/api/v1/sessions/me/csrf`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return HttpResponse.json({ csrf_token: "csrf_test" });
  }),
  http.delete(`${API_BASE}/api/v1/sessions/me`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return new HttpResponse(null, { status: 204 });
  }),
);

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

afterEach(() => {
  server.resetHandlers();
  sessionRequests.splice(0);
  _resetConfigForTesting();
});

afterAll(() => {
  server.close();
});

describe("api-client exports", () => {
  it("exports the four expected wrapper functions", () => {
    expect(typeof startFlow).toBe("function");
    expect(typeof submitStep).toBe("function");
    expect(typeof getCurrentStep).toBe("function");
    expect(typeof exchangeSession).toBe("function");
  });
});

describe("revokeSession", () => {
  it.each([
    ["the session was revoked", 204, undefined, true],
    ["the session was already gone", 401, "auth.unauthorized", false],
    ["the session belongs to another project", 403, "sess.project_mismatch", false],
  ])("resolves whether it revoked a session when %s", async (_label, status, code, ended) => {
    server.use(
      http.delete(`${API_BASE}/api/v1/sessions/me`, () => {
        if (code === undefined) {
          return new HttpResponse(null, { status });
        }
        return HttpResponse.json({ code, message: code }, { status });
      }),
    );
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    await expect(revokeSession(client, PROJECT_ID)).resolves.toBe(ended);
  });

  it("reads the CSRF token and revokes with credentials, naming its project", async () => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    await revokeSession(client, PROJECT_ID);

    expect(sessionRequests).toStrictEqual([
      { method: "GET", credentials: "include", projectId: PROJECT_ID },
      { method: "DELETE", credentials: "include", projectId: PROJECT_ID },
    ]);
  });
});

describe("revokeOtherSession", () => {
  it("ends a session with the cookie when the project has a publishable key", async () => {
    server.use(
      http.delete(`${API_BASE}/api/v1/sessions/sess_other`, ({ request }) => {
        if (request.headers.has("authorization")) {
          return HttpResponse.json({ code: "sess.permission_denied" }, { status: 403 });
        }
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { client } = resolveApi(
      configureZitadel({
        proxyPath: API_BASE,
        projectId: PROJECT_ID,
        publishableKey: "pk_test",
      }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    await expect(revokeOtherSession(client, "sess_other", {})).resolves.toBeUndefined();
  });
});
