import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import {
  exchangeSession,
  getSession,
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

/** The project the platform's session read answers with. */
let platformSessionProject = PROJECT_ID;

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
    projectId: /\/projects\/([^/?]+)/.exec(new URL(request.url).pathname)?.[1] ?? null,
  };
}

const server = setupServer(
  http.get(`${API_BASE}/api/v1/platform/sessions/me`, () => {
    return HttpResponse.json({ id: "sess_1", project_id: platformSessionProject });
  }),
  http.get(`${API_BASE}/api/v1/projects/:project_id/sessions/me/csrf`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return HttpResponse.json({ csrf_token: "csrf_test" });
  }),
  http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return new HttpResponse(null, { status: 204 });
  }),
  http.get(`${API_BASE}/api/v1/platform/sessions/me/csrf`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return HttpResponse.json({ csrf_token: "csrf_test" });
  }),
  http.delete(`${API_BASE}/api/v1/platform/sessions/me`, ({ request }) => {
    sessionRequests.push(recordSessionRequest(request));
    return new HttpResponse(null, { status: 204 });
  }),
  http.all(`${API_BASE}/api/v1/*`, ({ request }) => {
    flowRequests.push(`${request.method} ${new URL(request.url).pathname}`);
    return HttpResponse.json({ id: "flow_1", step: { id: "identify" } });
  }),
);

/** The method and path of each flow request, for the platform's flow paths. */
const flowRequests: string[] = [];

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

afterEach(() => {
  server.resetHandlers();
  sessionRequests.splice(0);
  flowRequests.splice(0);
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
      http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () => {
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

    await expect(revokeSession(client, { projectId: PROJECT_ID })).resolves.toBe(ended);
  });

  it("reads the CSRF token and revokes with credentials, naming its project", async () => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    await revokeSession(client, { projectId: PROJECT_ID });

    expect(sessionRequests).toStrictEqual([
      { method: "GET", credentials: "include", projectId: PROJECT_ID },
      { method: "DELETE", credentials: "include", projectId: PROJECT_ID },
    ]);
  });

  it("revokes a platform session at the platform's own session paths", async () => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    await revokeSession(client, { projectId: PROJECT_ID, platform: true });

    expect(sessionRequests).toStrictEqual([
      { method: "GET", credentials: "include", projectId: null },
      { method: "DELETE", credentials: "include", projectId: null },
    ]);
  });
});

describe("flows", () => {
  it("start, read and submit at the project's paths, or the platform's for a platform handle", async () => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );

    for (const project of [PROJECT_ID, { projectId: PROJECT_ID, platform: true }]) {
      await startFlow(client, project, { purpose: "login" });
      await getCurrentStep(client, project, "flow_1");
      await submitStep(client, project, "flow_1", { action: "submit" });
    }

    expect(flowRequests).toStrictEqual([
      `POST /api/v1/projects/${PROJECT_ID}/flows`,
      `GET /api/v1/projects/${PROJECT_ID}/flows/flow_1`,
      `POST /api/v1/projects/${PROJECT_ID}/flows/flow_1/submit`,
      "POST /api/v1/platform/flows",
      "GET /api/v1/platform/flows/flow_1",
      "POST /api/v1/platform/flows/flow_1/submit",
    ]);
  });
});

describe("getSession on the platform", () => {
  it("reads the platform's own session, and only one that names the handle's project", async () => {
    const { client } = resolveApi(
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID }),
      { projectId: "", proxyPath: "", url: "", publishableKey: "" },
      "test",
    );
    const handle = { projectId: PROJECT_ID, platform: true };

    platformSessionProject = PROJECT_ID;
    expect(await getSession(client, handle)).toMatchObject({ id: "sess_1" });

    platformSessionProject = "proj_other";
    expect(await getSession(client, handle)).toBeNull();
    platformSessionProject = PROJECT_ID;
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

    await expect(revokeOtherSession(client, PROJECT_ID, "sess_other", {})).resolves.toBeUndefined();
  });
});
