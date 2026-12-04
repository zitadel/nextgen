import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import {
  exchangeSession,
  startFlow,
  submitStep,
  getCurrentStep,
  getSession,
  revokeSession,
} from "./api-client.js";
import { resolveApi } from "./resolve-api.js";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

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

describe("a request whose signal aborted", () => {
  it.each([
    [
      "startFlow",
      (client: ZitadelClient, signal: AbortSignal) =>
        startFlow(client, { project_id: PROJECT_ID, purpose: "login" }, signal),
    ],
    [
      "submitStep",
      (client: ZitadelClient, signal: AbortSignal) =>
        submitStep(
          client,
          "flow_test",
          { session_token: "tok", action: "submit", fields: {} },
          signal,
        ),
    ],
    [
      "getCurrentStep",
      (client: ZitadelClient, signal: AbortSignal) => getCurrentStep(client, "flow_test", signal),
    ],
    [
      "exchangeSession",
      (client: ZitadelClient, signal: AbortSignal) =>
        exchangeSession(client, { handoff_token: "handoff" }, { project_id: PROJECT_ID }, signal),
    ],
    [
      "getSession",
      (client: ZitadelClient, signal: AbortSignal) => getSession(client, PROJECT_ID, signal),
    ],
    [
      "revokeSession",
      (client: ZitadelClient, signal: AbortSignal) => revokeSession(client, PROJECT_ID, signal),
    ],
  ])("%s rejects with the abort and sends nothing", async (_name, request) => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );
    const aborted = new AbortController();
    aborted.abort();

    await expect(request(client, aborted.signal)).rejects.toMatchObject({ name: "AbortError" });
    expect(sessionRequests).toStrictEqual([]);
  });
});
